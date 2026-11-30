package items

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/maxb1906/etabli/baluchon/internal/archive"
	"github.com/maxb1906/etabli/baluchon/internal/model"
	"github.com/maxb1906/etabli/baluchon/internal/pathmap"
	"github.com/maxb1906/etabli/pkg/contract"
)

const sourceEntry = "items/meta/source.json"

// blobLimit : taille maximale des fichiers gardés en mémoire pendant la
// vérification (les dossiers sont toujours lus pendant l'extraction).
const blobLimit = 4 << 20

// DetectAll exécute la détection de chaque catégorie.
func DetectAll(c *Ctx) []Detection {
	var out []Detection
	for _, it := range Registry() {
		out = append(out, it.Detect(c))
	}
	return out
}

// DefaultSelection renvoie les catégories cochées par défaut et disponibles.
func DefaultSelection(ds []Detection) []string {
	var out []string
	for _, d := range ds {
		if d.Default && d.Available {
			out = append(out, d.ID)
		}
	}
	return out
}

// CaptureResult est le bilan d'une capture.
type CaptureResult struct {
	Archive string          `json:"archive"`
	Parts   []string        `json:"morceaux"`
	Summary archive.Summary `json:"resume"`
	Items   []Captured      `json:"elements"`
	Shadow  bool            `json:"cliche_vss"`
	Notes   []contract.Text `json:"notes"`
}

// ArchiveName construit « POSTE_utilisateur_2026-11-30.baluchon ».
func ArchiveName(host, user string, now time.Time) string {
	clean := func(s string) string {
		return strings.Map(func(r rune) rune {
			if strings.ContainsRune(`<>:"/\|?* `, r) {
				return '-'
			}
			return r
		}, s)
	}
	return fmt.Sprintf("%s_%s_%s.baluchon", clean(host), clean(user), now.Format("2006-01-02"))
}

// Capture crée l'archive des catégories demandées dans dest.
func Capture(c *Ctx, dest string, ids []string, ao archive.Options, osName string) (*CaptureResult, error) {
	res := &CaptureResult{}
	if err := os.MkdirAll(dest, 0o700); err != nil {
		return nil, err
	}
	now := time.Now()
	p := filepath.Join(dest, ArchiveName(c.Host, c.User.Short(), now))
	if _, err := os.Stat(p); err == nil {
		p = strings.TrimSuffix(p, ".baluchon") + now.Format("_150405") + ".baluchon"
	}
	if c.Admin && c.Shadow == nil {
		vol := filepath.VolumeName(c.User.Profile) + `\`
		if mapper, release, err := c.Sys.Shadow(vol); err == nil {
			c.Shadow = mapper
			res.Shadow = true
			defer release()
		} else {
			res.Notes = append(res.Notes, contract.T("Cliché VSS impossible ("+err.Error()+") : les fichiers verrouillés seront ignorés.", "VSS snapshot impossible ("+err.Error()+"): locked files will be skipped."))
		}
	}
	w, err := archive.Create(p, archive.Summary{Tool: "baluchon", Host: c.Host, User: c.User.Name, SID: c.User.SID, Profile: c.User.Profile, OS: osName, Created: now}, ao)
	if err != nil {
		return nil, err
	}
	src, _ := json.Marshal(c.User)
	if err := w.AddBytes("meta", sourceEntry, src); err != nil {
		w.Abort()
		return nil, err
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	for i, it := range Registry() {
		if !want[it.ID()] {
			continue
		}
		if c.Err() != nil {
			w.Abort()
			return nil, c.Err()
		}
		if c.Progress != nil {
			c.Progress(5+i*90/len(Registry()), it.ID())
		}
		c.logf("capture : %s", it.Title().FR)
		cw := &Writer{w: w, c: c, id: it.ID(), res: &Captured{ID: it.ID()}}
		w.SetMethod(it.ID(), it.Category())
		if err := it.Capture(c, cw); err != nil {
			w.Abort()
			return nil, fmt.Errorf("%s : %w", it.ID(), err)
		}
		res.Items = append(res.Items, *cw.res)
	}
	sum, err := w.Close()
	if err != nil {
		w.Abort()
		return nil, err
	}
	res.Archive, res.Parts, res.Summary = p, w.Parts(), sum
	return res, nil
}

// Open vérifie l'archive (phrase de passe, SHA-256 de chaque fichier) et
// prépare la restauration vers c.User.
func Open(c *Ctx, path, passphrase string, selected []string) (*RCtx, error) {
	r := &RCtx{Ctx: c, Blobs: map[string][]byte{}, Selected: map[string]bool{}}
	for _, s := range selected {
		r.Selected[s] = true
	}
	idx, err := archive.Walk(path, passphrase, func(e archive.Entry) error {
		if e.Size <= blobLimit && !strings.HasPrefix(e.Name, "items/folders/files/") {
			b, err := io.ReadAll(e.R)
			if err != nil {
				return err
			}
			r.Blobs[e.Name] = b
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	r.Summary, r.Files = idx.Summary, idx.Files
	if err := json.Unmarshal(r.Blobs[sourceEntry], &r.Source); err != nil {
		return nil, fmt.Errorf("%w : description de la source absente", archive.ErrCorrupt)
	}
	r.Rewriter = pathmap.New(location(r.Source), location(c.User))
	return r, nil
}

func location(u model.User) pathmap.Location {
	return pathmap.Location{Profile: u.Profile, AppData: u.AppData, LocalAppData: u.LocalAppData, Folders: u.Folders}
}

// Plan construit les opérations de restauration (simulation, sans écriture).
func Plan(r *RCtx) []*Op {
	var ops []*Op
	for _, it := range Registry() {
		if len(r.Selected) > 0 && !r.Selected[it.ID()] {
			continue
		}
		ops = append(ops, it.PlanRestore(r)...)
	}
	return ops
}

// Apply exécute les opérations : celles sans contenu, puis celles dont le
// contenu est en mémoire, puis les fichiers lus en seconde passe.
func Apply(r *RCtx, path, passphrase string, ops []*Op) error {
	run := func(op *Op, src io.Reader) {
		if op.Status != OpPlanned {
			return
		}
		it := Find(op.Item)
		if it == nil {
			op.Status, op.Error = OpFailed, "catégorie inconnue"
			return
		}
		if err := it.Restore(r, op, src); err != nil {
			op.Status, op.Error = OpFailed, err.Error()
			return
		}
		if op.Status == OpPlanned {
			op.Status = OpDone
		}
	}
	pending := map[string][]*Op{}
	var last []*Op // droits (ACL) : posés après la copie des fichiers
	for _, op := range ops {
		switch {
		case op.Status != OpPlanned:
		case op.Kind == "acl":
			last = append(last, op)
		case op.Source == "" || op.Kind == "drive":
			run(op, nil)
		case r.Blobs[op.Source] != nil:
			run(op, bytes.NewReader(r.Blobs[op.Source]))
		default:
			pending[op.Source] = append(pending[op.Source], op)
		}
	}
	defer func() {
		for _, op := range last {
			run(op, nil)
		}
	}()
	if len(pending) == 0 {
		return nil
	}
	done := 0
	_, err := archive.Walk(path, passphrase, func(e archive.Entry) error {
		list := pending[e.Name]
		if len(list) == 0 {
			return nil
		}
		if r.Err() != nil {
			return r.Err()
		}
		if len(list) == 1 {
			run(list[0], e.R)
		} else {
			b, err := io.ReadAll(e.R)
			if err != nil {
				return err
			}
			for _, op := range list {
				run(op, bytes.NewReader(b))
			}
		}
		done++
		if r.Progress != nil {
			r.Progress(10+done*85/len(pending), filepath.Base(e.Name))
		}
		return nil
	})
	for _, list := range pending {
		for _, op := range list {
			if op.Status == OpPlanned {
				op.Status, op.Error = OpFailed, "contenu absent de l'archive"
			}
		}
	}
	return err
}

// Stats compte les opérations par statut.
func Stats(ops []*Op) map[string]int {
	m := map[string]int{}
	for _, op := range ops {
		m[op.Status]++
	}
	return m
}

// Conflicts renvoie le nombre d'opérations en conflit.
func Conflicts(ops []*Op) int {
	n := 0
	for _, op := range ops {
		if op.Conflict {
			n++
		}
	}
	return n
}

// SortOps trie pour l'affichage (catégorie, type, cible).
func SortOps(ops []*Op) {
	sort.SliceStable(ops, func(i, j int) bool {
		if ops[i].Item != ops[j].Item {
			return ops[i].Item < ops[j].Item
		}
		return ops[i].Target < ops[j].Target
	})
}
