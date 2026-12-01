package main

import (
	"embed"
	"io/fs"
	"strconv"
	"strings"

	"github.com/maxb1906/etabli/baluchon/internal/archive"
	"github.com/maxb1906/etabli/baluchon/internal/model"
	"github.com/maxb1906/socle/v2/cli"
	"github.com/maxb1906/socle/v2/cli/gui"
)

//go:embed all:frontend
var frontend embed.FS

// App est exposée au JavaScript (window.go.main.App).
type App struct {
	common *gui.Common
}

// withPass exécute une commande en interne avec la phrase de passe saisie
// dans l'interface (jamais sur la ligne de commande).
func (a *App) withPass(pass, out string, args ...string) gui.RunResult {
	guiPassphrase = pass
	defer func() { guiPassphrase = "" }()
	return a.common.RunCommand(out, args...)
}

// Users liste l'utilisateur courant puis les autres profils (administrateur).
func (a *App) Users() []model.User {
	s := newSys()
	var out []model.User
	if u, err := s.Current(); err == nil {
		out = append(out, u)
	}
	if others, err := s.Users(); err == nil {
		for _, o := range others {
			if len(out) == 0 || !strings.EqualFold(o.SID, out[0].SID) {
				out = append(out, o)
			}
		}
	}
	return out
}

func userArgs(user string) []string {
	if user == "" {
		return nil
	}
	return []string{"--user", user}
}

// Detect lance la détection.
func (a *App) Detect(user string) gui.RunResult {
	return a.common.RunCommand(a.common.DefaultOut(), append([]string{"detect"}, userArgs(user)...)...)
}

// CaptureRequest regroupe les choix de capture.
type CaptureRequest struct {
	User            string   `json:"user"`
	Dest            string   `json:"dest"`
	Items           []string `json:"items"`
	Folders         []string `json:"folders"`
	Passphrase      string   `json:"passphrase"`
	TeamKey         string   `json:"teamKey"`
	SplitGo         int      `json:"splitGo"`
	IncludeOneDrive bool     `json:"includeOneDrive"`
}

// Capture crée l'archive.
func (a *App) Capture(req CaptureRequest) gui.RunResult {
	args := append([]string{"capture", "--items", strings.Join(req.Items, ",")}, userArgs(req.User)...)
	if req.Dest != "" {
		args = append(args, "--dest", req.Dest)
	}
	if len(req.Folders) > 0 {
		args = append(args, "--folders", strings.Join(req.Folders, ","))
	}
	if req.TeamKey != "" {
		args = append(args, "--team-key", req.TeamKey)
	}
	if req.SplitGo > 0 {
		args = append(args, "--split-go", strconv.Itoa(req.SplitGo))
	}
	if req.IncludeOneDrive {
		args = append(args, "--include-onedrive")
	}
	return a.withPass(req.Passphrase, a.common.DefaultOut(), args...)
}

// Inspect lit le résumé en clair d'une archive.
func (a *App) Inspect(path string) (archive.Summary, error) { return archive.ReadSummary(path) }

// RestoreRequest regroupe les choix de restauration.
type RestoreRequest struct {
	Archive    string   `json:"archive"`
	Passphrase string   `json:"passphrase"`
	User       string   `json:"user"`
	Items      []string `json:"items"`
	Conflict   string   `json:"conflict"`
	CloseApps  bool     `json:"closeApps"`
	Apply      bool     `json:"apply"`
}

// Restore simule ou exécute la restauration.
func (a *App) Restore(req RestoreRequest) gui.RunResult {
	args := append([]string{"restore", req.Archive}, userArgs(req.User)...)
	if len(req.Items) > 0 {
		args = append(args, "--items", strings.Join(req.Items, ","))
	}
	if req.Conflict != "" {
		args = append(args, "--conflict", req.Conflict)
	}
	if req.CloseApps {
		args = append(args, "--close-apps")
	}
	if req.Apply {
		args = append(args, "--apply")
	}
	return a.withPass(req.Passphrase, a.common.DefaultOut(), args...)
}

func runGUI(t *cli.Tool, lang string) int {
	front, err := fs.Sub(frontend, "frontend")
	if err != nil {
		panic(err)
	}
	app := &App{}
	return gui.Run(t, lang, front, app, func(c *gui.Common) { app.common = c })
}
