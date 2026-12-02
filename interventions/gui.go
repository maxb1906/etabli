package interventions

import (
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/maxb1906/etabli/interventions/internal/deliver"
	"github.com/maxb1906/etabli/interventions/internal/scenario"
	"github.com/maxb1906/etabli/interventions/internal/tools"
	"github.com/maxb1906/socle/v2/cli"
	"github.com/maxb1906/socle/v2/cli/gui"
	"github.com/maxb1906/socle/v2/winutil"
)

//go:embed all:frontend
var frontend embed.FS

// App est exposée au JavaScript (window.go.main.App).
type App struct {
	common *gui.Common
	tools  []tools.Tool
}

// Tools détecte (ou redétecte) les outils.
func (a *App) Tools() []tools.Tool {
	a.tools = tools.Discover(context.Background(), toolsDir())
	return a.tools
}

// Scenarios renvoie les scénarios.
func (a *App) Scenarios() []scenario.Scenario { return scenario.All() }

// DefaultDir propose un dossier d'intervention à côté de la console.
func (a *App) DefaultDir(scenarioID string) string {
	return filepath.Join(winutil.SuiteDir(), "interventions", time.Now().Format("2006-01-02_1504")+"_"+scenarioID)
}

// NewRequest regroupe la saisie d'une nouvelle intervention.
type NewRequest struct {
	Scenario   string `json:"scenario"`
	Dir        string `json:"dir"`
	Technician string `json:"technician"`
	User       string `json:"user"`
	Ticket     string `json:"ticket"`
	Symptom    string `json:"symptom"`
	Profile    string `json:"profile"`
}

// New ouvre une intervention.
func (a *App) New(r NewRequest) (*scenario.Intervention, error) {
	iv, err := scenario.New(r.Dir, r.Scenario, time.Now())
	if err != nil {
		return nil, err
	}
	iv.Technician, iv.User, iv.Ticket, iv.Symptom = r.Technician, r.User, r.Ticket, r.Symptom
	if r.Profile != "" {
		iv.Profile = r.Profile
	}
	return iv, iv.Save()
}

// Open reprend une intervention.
func (a *App) Open(dir string) (*scenario.Intervention, error) { return scenario.Load(dir) }

// RunStep exécute une étape.
func (a *App) RunStep(dir, id string, in scenario.Inputs) (*scenario.Intervention, error) {
	iv, err := scenario.Load(dir)
	if err != nil {
		return nil, err
	}
	if a.tools == nil {
		a.Tools()
	}
	in.Lang = a.common.Lang()
	in.Host = winutil.Host().Name
	a.common.Emit("progress", 10, id)
	err = iv.Run(context.Background(), id, a.tools, runner, in)
	a.common.Emit("progress", 100, id)
	return iv, err
}

// Skip marque une étape comme ignorée.
func (a *App) Skip(dir, id string) (*scenario.Intervention, error) {
	iv, err := scenario.Load(dir)
	if err != nil {
		return nil, err
	}
	if s := iv.Step(id); s != nil {
		s.Status = scenario.Skipped
	}
	return iv, iv.Save()
}

// Deliver produit les livrables.
func (a *App) Deliver(dir string) (deliver.Files, error) {
	iv, err := scenario.Load(dir)
	if err != nil {
		return deliver.Files{}, err
	}
	return deliver.Build(iv, a.common.Lang(), Version)
}

// Profiles interroge Équerre pour la liste de ses profils.
func (a *App) Profiles() []map[string]any {
	t, ok := tools.Find(a.tools, "equerre")
	if !ok {
		return nil
	}
	cmd := exec.Command(t.Path, "profiles", "--json")
	winutil.HideWindow(cmd)
	b, err := cmd.Output()
	if err != nil {
		return nil
	}
	var out []map[string]any
	json.Unmarshal(b, &out)
	return out
}

// Launch ouvre l'interface graphique d'un outil (usage autonome).
func (a *App) Launch(name string) error {
	t, ok := tools.Find(a.tools, name)
	if !ok {
		return exec.ErrNotFound
	}
	return exec.Command(t.Path).Start()
}

func runGUI(t *cli.Tool, lang string) int {
	front, err := fs.Sub(frontend, "frontend")
	if err != nil {
		panic(err)
	}
	app := &App{}
	return gui.Run(t, lang, front, app, func(c *gui.Common) { app.common = c })
}
