// Package items contient les catégories capturées et restaurées par
// Baluchon (favoris, signatures Outlook, Wi-Fi, lecteurs réseau, imprimantes,
// SSH, VPN, dossiers, confort). Chaque catégorie implémente Item ; les
// greffons VPN et métier s'ajoutent à Registry sans toucher au cœur.
package items

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/maxb1906/etabli/baluchon/internal/archive"
	"github.com/maxb1906/etabli/baluchon/internal/model"
	"github.com/maxb1906/etabli/baluchon/internal/pathmap"
	"github.com/maxb1906/etabli/baluchon/internal/sys"
	"github.com/maxb1906/etabli/pkg/contract"
)

var t = contract.T

// Options de capture et de restauration.
type Options struct {
	ExtraFolders    []string // dossiers choisis en plus des dossiers connus
	MaxFileSize     int64    // fichiers plus gros exclus (défaut 4 Gio)
	IncludeOneDrive bool     // copier aussi les dossiers synchronisés par OneDrive
	Conflict        string   // keep | overwrite | rename (défaut rename)
	CloseApps       bool     // fermer navigateurs et Outlook si nécessaire
}

// Ctx est le contexte d'une capture (User = source) ou d'une restauration
// (User = cible).
type Ctx struct {
	context.Context
	Sys      sys.System
	User     model.User
	Admin    bool
	Host     string
	Opts     Options
	Logf     func(format string, a ...any)
	Progress func(pct int, label string)
	// Shadow convertit un chemin vers le cliché VSS (nil sans cliché).
	Shadow func(string) string
}

func (c *Ctx) logf(format string, a ...any) {
	if c.Logf != nil {
		c.Logf(format, a...)
	}
}

// Detection décrit ce qu'une catégorie trouverait.
type Detection struct {
	ID        string          `json:"id"`
	Category  string          `json:"categorie"`
	Title     contract.Text   `json:"titre"`
	Available bool            `json:"disponible"`
	Default   bool            `json:"par_defaut"`
	Count     int             `json:"elements"`
	Size      int64           `json:"taille"`
	Details   []string        `json:"details,omitempty"`
	Notes     []contract.Text `json:"notes,omitempty"`
	Running   []string        `json:"applis_ouvertes,omitempty"`
}

// Captured est le bilan de capture d'une catégorie.
type Captured struct {
	ID      string          `json:"id"`
	Count   int             `json:"elements"`
	Size    int64           `json:"taille"`
	Skipped []string        `json:"ignores,omitempty"`
	Notes   []contract.Text `json:"notes,omitempty"`
	Error   string          `json:"erreur,omitempty"`
}

// Item est une catégorie de capture et de restauration.
type Item interface {
	ID() string
	Category() string
	Title() contract.Text
	Detect(c *Ctx) Detection
	Capture(c *Ctx, w *Writer) error
	PlanRestore(r *RCtx) []*Op
	Restore(r *RCtx, op *Op, src io.Reader) error
}

// Registry renvoie toutes les catégories, dans l'ordre de capture.
func Registry() []Item {
	return []Item{
		chromium{}, firefox{}, outlook{}, wifi{}, netdrives{}, printers{}, ssh{},
		vpnWindows{}, openvpn{}, wireguard{}, forticlient{}, cisco{},
		folders{}, wallpaper{}, taskbar, dictionaries, templates, quickAccess,
	}
}

// Find renvoie une catégorie par identifiant.
func Find(id string) Item {
	for _, it := range Registry() {
		if it.ID() == id {
			return it
		}
	}
	return nil
}

// Writer enveloppe l'archive pour une catégorie (préfixe items/<id>/ et
// bilan).
type Writer struct {
	w   *archive.Writer
	c   *Ctx
	id  string
	res *Captured
}

func (w *Writer) name(rel string) string { return "items/" + w.id + "/" + rel }

// Data enregistre les données structurées de la catégorie (data.json).
func (w *Writer) Data(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return w.w.AddBytes(w.id, w.name("data.json"), b)
}

// Bytes ajoute un contenu en mémoire.
func (w *Writer) Bytes(rel string, b []byte) error {
	if err := w.w.AddBytes(w.id, w.name(rel), b); err != nil {
		return err
	}
	w.res.Count++
	w.res.Size += int64(len(b))
	return nil
}

// File ajoute un fichier du disque (cliché VSS en cas de verrou).
func (w *Writer) File(rel, p string) error {
	f, err := os.Open(p)
	if err != nil && w.c.Shadow != nil {
		f, err = os.Open(w.c.Shadow(p))
	}
	if err != nil {
		w.res.Skipped = append(w.res.Skipped, p+" : "+err.Error())
		return nil
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if err := w.w.Add(w.id, w.name(rel), f, st.Size(), st.ModTime()); err != nil {
		return fmt.Errorf("%s : %w", p, err)
	}
	w.res.Count++
	w.res.Size += st.Size()
	return nil
}

// Skip enregistre un élément ignoré.
func (w *Writer) Skip(s string) { w.res.Skipped = append(w.res.Skipped, s) }

// Note ajoute une remarque au bilan.
func (w *Writer) Note(n contract.Text) { w.res.Notes = append(w.res.Notes, n) }

// RelName convertit un chemin relatif du disque en nom d'archive.
func RelName(rel string) string { return path.Clean(filepath.ToSlash(rel)) }

// Op est une opération de restauration planifiée.
type Op struct {
	ID       string            `json:"id"`
	Item     string            `json:"element"`
	Kind     string            `json:"type"` // file | merge | wifi | drive | printer | registry | wallpaper | acl | manual
	Source   string            `json:"source,omitempty"`
	Target   string            `json:"cible,omitempty"`
	Size     int64             `json:"taille,omitempty"`
	Conflict bool              `json:"conflit"`
	Policy   string            `json:"politique,omitempty"` // keep | overwrite | rename
	Status   string            `json:"statut"`              // prevu | fait | ignore | echec | manuel
	Error    string            `json:"erreur,omitempty"`
	Detail   contract.Text     `json:"detail,omitzero"`
	Params   map[string]string `json:"params,omitempty"`
}

// Statuts d'opération.
const (
	OpPlanned = "prevu"
	OpDone    = "fait"
	OpSkipped = "ignore"
	OpFailed  = "echec"
	OpManual  = "manuel"
)

// RCtx est le contexte de restauration.
type RCtx struct {
	*Ctx
	Summary  archive.Summary
	Source   model.User // emplacements de l'utilisateur source
	Rewriter *pathmap.Rewriter
	Blobs    map[string][]byte // petits fichiers lus pendant la vérification
	Files    []archive.FileEntry
	// Selected filtre les catégories restaurées (vide = toutes).
	Selected map[string]bool
}

// Data décode items/<id>/data.json.
func (r *RCtx) Data(id string, v any) bool {
	b, ok := r.Blobs["items/"+id+"/data.json"]
	if !ok {
		return false
	}
	return json.Unmarshal(b, v) == nil
}

// FilesOf liste les fichiers d'une catégorie sous items/<id>/<prefix>.
func (r *RCtx) FilesOf(id, prefix string) []archive.FileEntry {
	p := "items/" + id + "/" + prefix
	var out []archive.FileEntry
	for _, f := range r.Files {
		if strings.HasPrefix(f.Name, p) {
			out = append(out, f)
		}
	}
	return out
}

// FileOp prépare la copie d'un fichier de l'archive vers target, avec
// détection de conflit.
func (r *RCtx) FileOp(item string, f archive.FileEntry, target string) *Op {
	op := &Op{ID: item + ":" + f.Name, Item: item, Kind: "file", Source: f.Name, Target: target, Size: f.Size, Status: OpPlanned, Policy: r.Opts.Conflict}
	if op.Policy == "" {
		op.Policy = "rename"
	}
	if _, err := os.Stat(target); err == nil {
		op.Conflict = true
	}
	return op
}

// Manual crée une action manuelle restante.
func Manual(item string, text contract.Text) *Op {
	return &Op{ID: item + ":manuel:" + text.FR, Item: item, Kind: "manual", Status: OpManual, Detail: text}
}

// renamed renvoie « nom (Baluchon).ext », puis (Baluchon 2)…
func renamed(p string) string {
	ext := filepath.Ext(p)
	base := strings.TrimSuffix(p, ext)
	for i := 1; ; i++ {
		suffix := " (Baluchon)"
		if i > 1 {
			suffix = fmt.Sprintf(" (Baluchon %d)", i)
		}
		cand := base + suffix + ext
		if _, err := os.Stat(cand); err != nil {
			return cand
		}
	}
}

// WriteFile écrit src vers op.Target selon la politique de conflit.
func WriteFile(op *Op, src io.Reader, mtime time.Time) error {
	target := op.Target
	if _, err := os.Stat(target); err == nil {
		switch op.Policy {
		case "keep":
			op.Status = OpSkipped
			op.Detail = t("fichier déjà présent, conservé", "file already present, kept")
			return nil
		case "overwrite":
		default:
			target = renamed(target)
			op.Detail = t("conflit : restauré sous "+filepath.Base(target), "conflict: restored as "+filepath.Base(target))
		}
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	tmp := target + ".baluchon-tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, src); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if op.Policy == "overwrite" {
		os.Remove(target)
	}
	if err := os.Rename(tmp, target); err != nil {
		os.Remove(tmp)
		return err
	}
	if !mtime.IsZero() {
		os.Chtimes(target, mtime, mtime)
	}
	op.Target = target
	return nil
}

// Exclusions par défaut des dossiers.
var (
	excludedFiles = []string{"*.ost", "*.tmp", "~$*", "Thumbs.db", "desktop.ini", "*.crdownload", "*.partial", "*.baluchon", "*.baluchon.0*"}
	excludedDirs  = []string{"node_modules", ".cache", "Cache", "__pycache__", "$RECYCLE.BIN", "System Volume Information"}
)

func globFold(pattern, s string) bool {
	re := "(?i)^" + strings.ReplaceAll(strings.ReplaceAll(regexp.QuoteMeta(pattern), `\*`, ".*"), `\?`, ".") + "$"
	ok, _ := regexp.MatchString(re, s)
	return ok
}

func matchAny(patterns []string, s string) bool {
	for _, p := range patterns {
		if globFold(p, s) {
			return true
		}
	}
	return false
}

// walk parcourt un dossier (sans suivre jonctions ni liens) et appelle fn
// pour chaque fichier retenu ; skip reçoit les exclusions.
func walk(c *Ctx, root string, fn func(p, rel string, info fs.FileInfo) error, skip func(string)) error {
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p != root {
				skip(p + " : " + err.Error())
				return nil
			}
			return err
		}
		if c.Err() != nil {
			return c.Err()
		}
		if d.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			return nil
		}
		if d.IsDir() {
			if p != root && matchAny(excludedDirs, d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if matchAny(excludedFiles, d.Name()) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			skip(p + " : " + err.Error())
			return nil
		}
		if c.Sys != nil && c.Sys.Placeholder(info) {
			skip(p + " (fichier en ligne uniquement)")
			return nil
		}
		max := c.Opts.MaxFileSize
		if max <= 0 {
			max = 4 << 30
		}
		if info.Size() > max {
			skip(fmt.Sprintf("%s (%.1f Go, au-delà du seuil)", p, float64(info.Size())/(1<<30)))
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		return fn(p, rel, info)
	})
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// copyTreeItem capture un dossier sous files/<prefix>/.
func copyTreeItem(c *Ctx, w *Writer, root, prefix string) error {
	if !exists(root) {
		return nil
	}
	return walk(c, root, func(p, rel string, _ fs.FileInfo) error {
		return w.File("files/"+prefix+"/"+RelName(rel), p)
	}, w.Skip)
}

// treeSize mesure un dossier comme le ferait la capture.
func treeSize(c *Ctx, root string) (int, int64) {
	var n int
	var size int64
	if !exists(root) {
		return 0, 0
	}
	walk(c, root, func(_, _ string, info fs.FileInfo) error {
		n++
		size += info.Size()
		return nil
	}, func(string) {})
	return n, size
}

// restoreTree planifie la copie des fichiers files/<prefix>/… vers dst.
func restoreTree(r *RCtx, id, prefix, dst string) []*Op {
	var ops []*Op
	p := "files/" + prefix + "/"
	for _, f := range r.FilesOf(id, p) {
		rel := strings.TrimPrefix(f.Name, "items/"+id+"/"+p)
		ops = append(ops, r.FileOp(id, f, filepath.Join(dst, filepath.FromSlash(rel))))
	}
	return ops
}
