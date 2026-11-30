package actions

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/maxb1906/etabli/pkg/contract"
	"github.com/maxb1906/etabli/pkg/safety"
	"github.com/maxb1906/etabli/pkg/winutil"
)

type genericFamily struct{}

func (genericFamily) ID() string { return "generic" }

func (g genericFamily) Plan(c *Ctx) []safety.Action {
	var out []safety.Action
	sel := selectedIn(c.Opts.Profile, ProfileStandard, ProfileRecycle)
	for _, e := range readUninstall(c) {
		if e.Name == "" || e.installed() {
			continue
		}
		out = append(out, safety.Action{
			ID: "generic.uninstall:" + e.Key.String(), Kind: "generic.uninstall", Category: "residus", Risk: contract.RiskLow, Reversible: true, Admin: e.Key.Root == winutil.HKLM,
			Title:    t("Entrée de désinstallation orpheline : "+e.Name, "Orphan uninstall entry: "+e.Name),
			Steps:    []safety.Step{{Kind: "reg-delete", Target: e.Key.String(), Detail: t("désinstalleur absent : "+e.Exe, "missing uninstaller: "+e.Exe)}},
			Selected: sel, Params: map[string]string{"key": e.Key.String()},
		})
	}
	if tasks, err := c.Sys.Tasks(); err == nil {
		for _, task := range tasks {
			exe := c.expandPath(strings.Trim(task.Command, `"`))
			if exe == "" || !filepath.IsAbs(exe) || exists(exe) {
				continue
			}
			out = append(out, safety.Action{
				ID: "generic.task:" + task.Path, Kind: "generic.task", Category: "residus", Risk: contract.RiskLow, Reversible: true, Admin: true,
				Title:    t("Tâche planifiée vers un exécutable absent : "+task.Path, "Scheduled task pointing to a missing executable: "+task.Path),
				Steps:    []safety.Step{{Kind: "task-delete", Target: task.Path, Detail: t("exécutable absent : "+exe, "missing executable: "+exe)}},
				Selected: sel, Params: map[string]string{"task": task.Path},
			})
		}
	} else {
		c.Gap("unavailable", t("Tâches planifiées non lues : "+err.Error(), "Scheduled tasks not read: "+err.Error()))
	}
	svcs, _ := c.Reg.Subkeys(winutil.HKLM, servicesKey)
	for _, s := range svcs {
		kp := servicesKey + `\` + s
		typ, _ := winutil.GetInt(c.Reg, winutil.HKLM, kp, "Type")
		if typ != 0x10 && typ != 0x20 {
			continue
		}
		img, _ := winutil.GetString(c.Reg, winutil.HKLM, kp, "ImagePath")
		exe := c.expandPath(exePath(img))
		if exe == "" || strings.Contains(strings.ToLower(img), "svchost") || !filepath.IsAbs(exe) || exists(exe) {
			continue
		}
		out = append(out, safety.Action{
			ID: "generic.service:" + s, Kind: "generic.service", Category: "residus", Risk: contract.RiskMedium, Reversible: true, Admin: true, Reboot: true,
			Title:    t("Service vers un binaire absent : "+s, "Service pointing to a missing binary: "+s),
			Steps:    []safety.Step{{Kind: "reg-export", Target: `HKLM\` + kp}, {Kind: "service-delete", Target: s, Detail: t("binaire absent : "+exe, "missing binary: "+exe)}},
			Selected: sel, Params: map[string]string{"service": s},
		})
	}
	var empty []string
	roots := append(append([]string{}, c.Paths.ProgramFiles...), c.Paths.ProgramData)
	for _, r := range roots {
		entries, _ := os.ReadDir(r)
		for _, e := range entries {
			p := filepath.Join(r, e.Name())
			if e.IsDir() && e.Type()&os.ModeSymlink == 0 && isEmptyTree(p) && !strings.EqualFold(p, c.Paths.DataDir) {
				empty = append(empty, p)
			}
		}
	}
	if len(empty) > 0 {
		var steps []safety.Step
		for _, p := range empty {
			steps = append(steps, safety.Step{Kind: "move", Target: p})
		}
		out = append(out, safety.Action{
			ID: "generic.emptydirs", Kind: "generic.emptydirs", Category: "residus", Risk: contract.RiskLow, Reversible: true, Admin: true,
			Title: t(fmt.Sprintf("%d dossier(s) d'éditeur vide(s)", len(empty)), fmt.Sprintf("%d empty vendor folder(s)", len(empty))),
			Steps: steps, Selected: sel, Params: map[string]string{"folders": strings.Join(empty, "|")},
		})
	}
	return out
}

// isEmptyTree indique un dossier qui ne contient que des dossiers vides.
func isEmptyTree(p string) bool {
	entries, err := os.ReadDir(p)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() || e.Type()&os.ModeSymlink != 0 || !isEmptyTree(filepath.Join(p, e.Name())) {
			return false
		}
	}
	return true
}

func (genericFamily) Apply(c *Ctx, a safety.Action) (Applied, error) {
	switch a.Kind {
	case "generic.uninstall":
		root, path, err := winutil.SplitKey(a.Params["key"])
		if err != nil {
			return Applied{}, err
		}
		return Applied{}, c.deleteKeys(a, "uninstall", safety.KeyRef{Root: root, Path: path})
	case "generic.task":
		return Applied{}, deleteTask(c, a, a.Params["task"])
	case "generic.service":
		s := a.Params["service"]
		file, err := c.exportKeys("service_"+s, safety.KeyRef{Root: winutil.HKLM, Path: servicesKey + `\` + s})
		if err != nil {
			return Applied{}, err
		}
		err = c.Sys.DeleteService(s)
		c.record(a, "service "+s, safety.EntryDone, "service supprimé (effectif au redémarrage)", &safety.UndoInfo{Kind: "reg", Data: map[string]string{"file": file}}, err)
		return Applied{Reboot: err == nil}, err
	case "generic.emptydirs":
		for _, f := range split(a.Params["folders"]) {
			if _, err := c.trashPath(a, f, "dossier vide", ""); err != nil {
				return Applied{}, err
			}
		}
		return Applied{}, nil
	}
	return Applied{}, fmt.Errorf("action inconnue : %s", a.Kind)
}

func (genericFamily) Undo(c *Ctx, e safety.Entry) error {
	if e.Undo != nil && e.Undo.Kind == "task" {
		return undoTask(c, e)
	}
	return safety.UndoCommon(e, c.Reg, c.Trash)
}
