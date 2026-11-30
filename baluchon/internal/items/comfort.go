package items

import (
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/maxb1906/etabli/baluchon/internal/model"
	"github.com/maxb1906/etabli/pkg/contract"
	"github.com/maxb1906/etabli/pkg/winutil"
)

// --- Fond d'écran -------------------------------------------------------------

type wallpaper struct{}

func (wallpaper) ID() string           { return "comfort.wallpaper" }
func (wallpaper) Category() string     { return "confort" }
func (wallpaper) Title() contract.Text { return t("Fond d'écran", "Wallpaper") }

func wallpaperPath(u model.User) string { return u.Reg.String(`Control Panel\Desktop`, "WallPaper") }

func (x wallpaper) Detect(c *Ctx) Detection {
	d := Detection{ID: x.ID(), Category: x.Category(), Title: x.Title(), Default: true}
	if p := wallpaperPath(c.User); p != "" && exists(p) {
		d.Count, d.Available, d.Details = 1, true, []string{p}
		if st, err := os.Stat(p); err == nil {
			d.Size = st.Size()
		}
	}
	return d
}

func (x wallpaper) Capture(c *Ctx, w *Writer) error {
	p := wallpaperPath(c.User)
	if p == "" || !exists(p) {
		return w.Data(map[string]string{})
	}
	if err := w.File("files/"+filepath.Base(p), p); err != nil {
		return err
	}
	return w.Data(map[string]string{"nom": filepath.Base(p)})
}

func (x wallpaper) PlanRestore(r *RCtx) []*Op {
	var d map[string]string
	if !r.Data(x.ID(), &d) || d["nom"] == "" {
		return nil
	}
	target := filepath.Join(r.User.AppData, "Microsoft", "Windows", "Themes", "Baluchon", d["nom"])
	return []*Op{{ID: x.ID(), Item: x.ID(), Kind: "wallpaper", Status: OpPlanned, Policy: "overwrite", Source: "items/" + x.ID() + "/files/" + d["nom"], Target: target,
		Detail: t("fond d'écran appliqué", "wallpaper applied")}}
}

func (x wallpaper) Restore(r *RCtx, op *Op, src io.Reader) error {
	if err := WriteFile(op, src, time.Time{}); err != nil {
		return err
	}
	if err := r.User.Reg.Set(`Control Panel\Desktop`, winutil.SZ("WallPaper", op.Target)); err != nil {
		return err
	}
	if r.User.Current {
		return r.Sys.SetWallpaper(op.Target)
	}
	return nil
}

// --- Dossiers simples (épingles, dictionnaires, modèles, accès rapide) --------

type simpleDir struct {
	id       string
	title    contract.Text
	def      bool
	dirs     func(u model.User) []string
	manual   contract.Text
	maskFile string
}

func (s simpleDir) ID() string           { return s.id }
func (s simpleDir) Category() string     { return "confort" }
func (s simpleDir) Title() contract.Text { return s.title }

func (s simpleDir) Detect(c *Ctx) Detection {
	d := Detection{ID: s.id, Category: "confort", Title: s.title, Default: s.def}
	for _, dir := range s.dirs(c.User) {
		if s.maskFile != "" {
			if p := filepath.Join(dir, s.maskFile); exists(p) {
				d.Count++
			}
			continue
		}
		n, size := treeSize(c, dir)
		d.Count += n
		d.Size += size
	}
	d.Available = d.Count > 0
	return d
}

func (s simpleDir) Capture(c *Ctx, w *Writer) error {
	for i, dir := range s.dirs(c.User) {
		if s.maskFile != "" {
			if p := filepath.Join(dir, s.maskFile); exists(p) {
				if err := w.File("files/"+itoa(i)+"/"+s.maskFile, p); err != nil {
					return err
				}
			}
			continue
		}
		if err := copyTreeItem(c, w, dir, itoa(i)); err != nil {
			return err
		}
	}
	return w.Data(map[string]string{})
}

func (s simpleDir) PlanRestore(r *RCtx) []*Op {
	if !r.Data(s.id, &map[string]string{}) {
		return nil
	}
	var ops []*Op
	for i, dir := range s.dirs(r.User) {
		ops = append(ops, restoreTree(r, s.id, itoa(i), dir)...)
	}
	if len(ops) > 0 && !s.manual.IsZero() {
		ops = append(ops, Manual(s.id, s.manual))
	}
	return ops
}

func (s simpleDir) Restore(r *RCtx, op *Op, src io.Reader) error {
	return WriteFile(op, src, time.Time{})
}

func itoa(i int) string { return strconv.Itoa(i) }

var (
	taskbar = simpleDir{id: "comfort.taskbar", title: t("Épingles de la barre des tâches", "Taskbar pins"),
		dirs: func(u model.User) []string {
			return []string{filepath.Join(u.AppData, "Microsoft", "Internet Explorer", "Quick Launch", "User Pinned", "TaskBar")}
		},
		manual: t("Barre des tâches : les raccourcis sont copiés ; sous Windows 11, réépingler les applications à la main.", "Taskbar: shortcuts are copied; on Windows 11, pin the applications again by hand.")}
	dictionaries = simpleDir{id: "comfort.dictionaries", title: t("Dictionnaires Office", "Office dictionaries"), def: true,
		dirs: func(u model.User) []string {
			return []string{filepath.Join(u.AppData, "Microsoft", "UProof"), filepath.Join(u.AppData, "Microsoft", "Proof")}
		}}
	templates = simpleDir{id: "comfort.templates", title: t("Modèles Office (dont Normal.dotm)", "Office templates (including Normal.dotm)"), def: true,
		dirs: func(u model.User) []string { return []string{filepath.Join(u.AppData, "Microsoft", "Templates")} }}
	quickAccess = simpleDir{id: "comfort.quickaccess", title: t("Accès rapide de l'Explorateur", "Explorer Quick Access"),
		dirs: func(u model.User) []string {
			return []string{filepath.Join(u.AppData, "Microsoft", "Windows", "Recent", "AutomaticDestinations")}
		},
		maskFile: "f01b4d95cf55d32a.automaticDestinations-ms",
		manual:   t("Accès rapide : redémarrer l'Explorateur pour voir les dossiers épinglés.", "Quick Access: restart Explorer to see pinned folders.")}
)
