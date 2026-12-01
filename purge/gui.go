package main

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"github.com/maxb1906/etabli/purge/internal/actions"
	"github.com/maxb1906/socle/v2/cli"
	"github.com/maxb1906/socle/v2/cli/gui"
	safety "github.com/maxb1906/socle/v2/safety/filet"
	"github.com/maxb1906/socle/v2/winutil"
)

//go:embed all:frontend
var frontend embed.FS

// App est exposée au JavaScript (window.go.main.App).
type App struct {
	common *gui.Common
}

// Plan lance l'analyse et la simulation.
func (a *App) Plan(out, profile string, days int, exclude string) gui.RunResult {
	args := []string{"plan", "--profile", profile, "--days", strconv.Itoa(days)}
	if exclude != "" {
		args = append(args, "--exclude", exclude)
	}
	return a.common.RunCommand(out, args...)
}

// PlanCadastre simule l'exécution d'une sélection exportée par Cadastre.
func (a *App) PlanCadastre(out, file string) gui.RunResult {
	return a.common.RunCommand(out, "plan", "--cadastre", file)
}

// runMaybeElevated exécute une commande dans le processus si l'outil est
// administrateur, sinon dans un processus élevé (invite UAC au moment de
// l'action, pas au lancement de l'outil).
func (a *App) runMaybeElevated(out string, args ...string) gui.RunResult {
	if winutil.IsAdmin() {
		return a.common.RunCommand(out, args...)
	}
	exe, err := os.Executable()
	if err != nil {
		return gui.RunResult{Code: 3, Error: err.Error()}
	}
	full := append(append([]string{}, args...), "--out", out, "--lang", a.common.Lang(), "--quiet")
	code, err := winutil.RunElevated(exe, full)
	rr := gui.RunResult{Code: code, Out: out}
	if err != nil {
		rr.Error = err.Error()
		return rr
	}
	if res, rerr := gui.ReadResult(out); rerr == nil {
		rr.Result = res
	} else {
		rr.Error = rerr.Error()
	}
	return rr
}

// Apply exécute les actions confirmées. Les actions sans élévation
// (caches de l'utilisateur) s'exécutent dans la session de l'utilisateur ;
// les autres dans un processus élevé.
func (a *App) Apply(planFile string, selected []string, allowNoRP bool) ([]gui.RunResult, error) {
	p, err := safety.LoadPlan(planFile)
	if err != nil {
		return nil, err
	}
	p.Select(selected)
	base := a.common.DefaultOut()
	confirmed := filepath.Join(filepath.Dir(planFile), "plan-confirme.json")
	if err := p.Save(confirmed); err != nil {
		return nil, err
	}
	extra := []string{}
	if allowNoRP {
		extra = append(extra, "--no-restore-point")
	}
	var user, admin bool
	for _, x := range p.SelectedActions() {
		if x.Admin {
			admin = true
		} else {
			user = true
		}
	}
	var out []gui.RunResult
	if winutil.IsAdmin() || !admin {
		return append(out, a.common.RunCommand(base, append([]string{"apply", "--plan", confirmed, "--apply"}, extra...)...)), nil
	}
	if user {
		out = append(out, a.common.RunCommand(base+"_utilisateur", append([]string{"apply", "--plan", confirmed, "--apply", "--scope", "user"}, extra...)...))
	}
	out = append(out, a.runMaybeElevated(base+"_admin", append([]string{"apply", "--plan", confirmed, "--apply", "--scope", "admin"}, extra...)...))
	return out, nil
}

// History renvoie l'historique.
func (a *App) History() ([]safety.HistoryItem, error) { return safety.History(historyPath(newSys())) }

// Undo annule une entrée (élévation si nécessaire).
func (a *App) Undo(id string) gui.RunResult {
	return a.runMaybeElevated(a.common.DefaultOut(), "undo", id, "--apply")
}

// Trash liste la corbeille.
func (a *App) Trash() ([]safety.TrashItem, error) { return trash(newSys()).List() }

// TrashAction restaure ou supprime définitivement un élément.
func (a *App) TrashAction(op, id string) gui.RunResult {
	return a.runMaybeElevated(a.common.DefaultOut(), "trash", op, id, "--apply")
}

// Profiles renvoie les profils de sélection.
func (a *App) Profiles() []string {
	return []string{actions.ProfilePrudent, actions.ProfileStandard, actions.ProfileRecycle}
}

func runGUI(t *cli.Tool, lang string) int {
	front, err := fs.Sub(frontend, "frontend")
	if err != nil {
		panic(err)
	}
	app := &App{}
	return gui.Run(t, lang, front, app, func(c *gui.Common) { app.common = c })
}
