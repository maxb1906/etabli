package main

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/maxb1906/etabli/equerre/internal/checks"
	"github.com/maxb1906/etabli/equerre/profiles"
	"github.com/maxb1906/socle/v2/cli"
	"github.com/maxb1906/socle/v2/cli/gui"
)

//go:embed all:frontend
var frontend embed.FS

// App est exposée au JavaScript (window.go.main.App).
type App struct {
	common *gui.Common
}

// Handover sont les informations de remise saisies dans l'interface.
type Handover struct {
	Technicien  string `json:"technicien"`
	Utilisateur string `json:"utilisateur"`
	Ticket      string `json:"ticket"`
}

func (h Handover) args() []string {
	var a []string
	for _, kv := range [][2]string{{"technicien", h.Technicien}, {"utilisateur", h.Utilisateur}, {"ticket", h.Ticket}} {
		if kv[1] != "" {
			a = append(a, "--"+kv[0], kv[1])
		}
	}
	return a
}

// Profiles liste les profils disponibles.
func (a *App) Profiles() []profiles.Entry { return profiles.List(profileDirs()...) }

// Check vérifie le poste. retryFrom : result.json dont on relance les écarts.
func (a *App) Check(out, profile, retryFrom string, h Handover) gui.RunResult {
	args := append([]string{"check", "--profile", profile}, h.args()...)
	if retryFrom != "" {
		args = append(args, "--retry", retryFrom)
	}
	return a.common.RunCommand(out, args...)
}

// PV régénère le PV avec les informations de remise.
func (a *App) PV(out, from string, h Handover) gui.RunResult {
	return a.common.RunCommand(out, append([]string{"pv", "--from", from}, h.args()...)...)
}

// Catalog renvoie le catalogue des contrôles (éditeur de profils).
func (a *App) Catalog() []CatalogEntry { return catalogEntries() }

// Agents renvoie les identifiants de la bibliothèque d'agents.
func (a *App) Agents() map[string]string {
	out := map[string]string{}
	for k, v := range checks.Agents {
		out[k] = v.Nom
	}
	return out
}

// Resolved renvoie le profil résolu et ses problèmes de validation.
func (a *App) Resolved(ref string) (map[string]any, error) {
	p, err := loadProfile(ref)
	if err != nil {
		return nil, err
	}
	return map[string]any{"profil": p, "problemes": checks.Catalog().Validate(p)}, nil
}

// OpenProfile lit un profil sans résoudre l'héritage (édition).
func (a *App) OpenProfile(ref string) (*profiles.File, error) {
	b, err := os.ReadFile(ref)
	if err != nil {
		if b, err = profiles.Example(ref); err != nil {
			return nil, fmt.Errorf("profil introuvable : %s", ref)
		}
	}
	return profiles.Parse(b)
}

// SaveProfile enregistre un profil (fichier choisi par le technicien ; le
// poste contrôlé n'est pas modifié).
func (a *App) SaveProfile(path string, f profiles.File) error {
	if !strings.HasSuffix(strings.ToLower(path), ".yaml") && !strings.HasSuffix(strings.ToLower(path), ".yml") {
		path += ".yaml"
	}
	b, err := profiles.Marshal(&f)
	if err != nil {
		return err
	}
	if _, err := profiles.Parse(b); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// ProfileYAML rend un profil en YAML (aperçu de l'éditeur).
func (a *App) ProfileYAML(f profiles.File) (string, error) {
	b, err := profiles.Marshal(&f)
	return string(b), err
}

func runGUI(t *cli.Tool, lang string) int {
	front, err := fs.Sub(frontend, "frontend")
	if err != nil {
		panic(err)
	}
	app := &App{}
	return gui.Run(t, lang, front, app, func(c *gui.Common) { app.common = c })
}
