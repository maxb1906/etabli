package items

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/maxb1906/etabli/baluchon/internal/model"
	"github.com/maxb1906/etabli/pkg/contract"
)

// folders : dossiers connus (par GUID) et dossiers choisis.
type folders struct{}

func (folders) ID() string           { return "folders" }
func (folders) Category() string     { return "dossiers" }
func (folders) Title() contract.Text { return t("Dossiers utilisateur", "User folders") }

type folderData struct {
	Known   []string          `json:"connus"`  // GUID capturés
	Custom  map[string]string `json:"choisis"` // index → chemin d'origine
	Skipped []string          `json:"ignores_onedrive,omitempty"`
}

// oneDriveRoots lit les racines OneDrive de l'utilisateur.
func oneDriveRoots(u model.User) []string {
	var out []string
	accounts, _ := u.Reg.Subkeys(`Software\Microsoft\OneDrive\Accounts`)
	for _, a := range accounts {
		if p := u.Reg.String(`Software\Microsoft\OneDrive\Accounts\`+a, "UserFolder"); p != "" {
			out = append(out, p)
		}
	}
	if u.Current {
		for _, v := range []string{"OneDrive", "OneDriveCommercial", "OneDriveConsumer"} {
			if p := os.Getenv(v); p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

func underAny(p string, roots []string) bool {
	lp := strings.ToLower(filepath.Clean(p))
	for _, r := range roots {
		lr := strings.ToLower(filepath.Clean(r))
		if lp == lr || strings.HasPrefix(lp, lr+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

type folderPlan struct {
	label, path, prefix string
	onedrive            bool
}

func plannedFolders(c *Ctx) []folderPlan {
	od := oneDriveRoots(c.User)
	var out []folderPlan
	for _, kf := range model.KnownFolders {
		p := c.User.Folders[kf.GUID]
		if p == "" || !exists(p) {
			continue
		}
		out = append(out, folderPlan{label: kf.Label, path: p, prefix: kf.GUID, onedrive: underAny(p, od)})
	}
	for i, p := range c.Opts.ExtraFolders {
		out = append(out, folderPlan{label: p, path: p, prefix: fmt.Sprintf("custom/%d", i), onedrive: underAny(p, od)})
	}
	return out
}

func (x folders) Detect(c *Ctx) Detection {
	d := Detection{ID: x.ID(), Category: x.Category(), Title: x.Title(), Default: true}
	for _, f := range plannedFolders(c) {
		if f.onedrive && !c.Opts.IncludeOneDrive {
			d.Notes = append(d.Notes, t(f.label+" est synchronisé par OneDrive : ignoré par défaut.", f.label+" is synchronised by OneDrive: skipped by default."))
			continue
		}
		n, size := treeSize(c, f.path)
		d.Count += n
		d.Size += size
		d.Details = append(d.Details, fmt.Sprintf("%s : %d fichiers, %.1f Go", f.label, n, float64(size)/(1<<30)))
		for _, big := range bigChildren(c, f.path, 1<<30) {
			d.Notes = append(d.Notes, t("Gros dossier : "+big, "Large folder: "+big))
		}
	}
	d.Available = d.Count > 0
	return d
}

// bigChildren liste les sous-dossiers directs plus gros que limit.
func bigChildren(c *Ctx, root string, limit int64) []string {
	entries, _ := os.ReadDir(root)
	var out []string
	for _, e := range entries {
		if !e.IsDir() || e.Type()&fs.ModeSymlink != 0 {
			continue
		}
		_, size := treeSize(c, filepath.Join(root, e.Name()))
		if size > limit {
			out = append(out, fmt.Sprintf("%s (%.1f Go)", filepath.Join(root, e.Name()), float64(size)/(1<<30)))
		}
	}
	sort.Strings(out)
	return out
}

func (x folders) Capture(c *Ctx, w *Writer) error {
	d := folderData{Custom: map[string]string{}}
	for i, f := range plannedFolders(c) {
		if f.onedrive && !c.Opts.IncludeOneDrive {
			d.Skipped = append(d.Skipped, f.label)
			continue
		}
		if c.Progress != nil {
			c.Progress(20+i*60/7, f.label)
		}
		if strings.HasPrefix(f.prefix, "custom/") {
			d.Custom[strings.TrimPrefix(f.prefix, "custom/")] = f.path
		} else {
			d.Known = append(d.Known, f.prefix)
		}
		if err := copyTreeItem(c, w, f.path, f.prefix); err != nil {
			return err
		}
	}
	return w.Data(d)
}

func (x folders) PlanRestore(r *RCtx) []*Op {
	var d folderData
	if !r.Data(x.ID(), &d) {
		return nil
	}
	var ops []*Op
	for _, guid := range d.Known {
		dst := r.User.Folders[guid]
		if dst == "" {
			ops = append(ops, Manual(x.ID(), t("Dossier connu "+guid+" introuvable sur le poste cible", "Known folder "+guid+" not found on the target")))
			continue
		}
		ops = append(ops, restoreTree(r, x.ID(), guid, dst)...)
	}
	for idx, orig := range d.Custom {
		dst, ok := r.Rewriter.Path(orig)
		if !ok {
			dst = orig
		}
		ops = append(ops, restoreTree(r, x.ID(), "custom/"+idx, dst)...)
	}
	for _, s := range d.Skipped {
		ops = append(ops, Manual(x.ID(), t(s+" n'a pas été copié (OneDrive) : se connecter à OneDrive sur le nouveau poste.", s+" was not copied (OneDrive): sign in to OneDrive on the new computer.")))
	}
	return ops
}

func (folders) Restore(r *RCtx, op *Op, src io.Reader) error { return WriteFile(op, src, time.Time{}) }
