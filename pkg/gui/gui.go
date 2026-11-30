// Package gui amorce l'interface Wails commune aux outils : actifs fusionnés
// (charte commune sous /common/ + front de l'outil), méthodes communes
// exposées au JavaScript (window.go.gui.Common), langue, dossier WebView2
// portable, console masquée au lancement par double-clic.
package gui

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/maxb1906/etabli/pkg/cli"
	"github.com/maxb1906/etabli/pkg/contract"
	"github.com/maxb1906/etabli/pkg/i18n"
	"github.com/maxb1906/etabli/pkg/winutil"
)

//go:embed assets
var assets embed.FS

// Common regroupe les méthodes communes exposées au front.
type Common struct {
	tool *cli.Tool
	mu   sync.Mutex
	ctx  context.Context
	lang string
	host winutil.HostInfo
}

// Info décrit l'outil et le poste pour l'en-tête des interfaces.
type Info struct {
	Tool    string           `json:"tool"`
	Title   string           `json:"title"`
	Version string           `json:"version"`
	Lang    string           `json:"lang"`
	Host    winutil.HostInfo `json:"host"`
	Admin   bool             `json:"admin"`
	Writes  bool             `json:"writes"`
}

// Ctx renvoie le contexte Wails (disponible après le démarrage).
func (c *Common) Ctx() context.Context {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ctx
}

// Emit envoie un événement au front (progression…).
func (c *Common) Emit(event string, data ...any) {
	if ctx := c.Ctx(); ctx != nil {
		wruntime.EventsEmit(ctx, event, data...)
	}
}

// Lang renvoie la langue courante de l'interface.
func (c *Common) Lang() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lang
}

// Info renvoie la description de l'outil et du poste.
func (c *Common) Info() Info {
	return Info{Tool: c.tool.Name, Title: c.tool.Title.In(c.Lang()), Version: c.tool.Version, Lang: c.Lang(), Host: c.host, Admin: c.host.Admin, Writes: c.tool.Writes}
}

// Messages renvoie le catalogue de la langue demandée et la mémorise.
func (c *Common) Messages(lang string) map[string]string {
	lang = i18n.Normalize(lang)
	c.mu.Lock()
	c.lang = lang
	c.mu.Unlock()
	return c.tool.Bundle.Messages(lang)
}

// Contract renvoie la description --contract de l'outil.
func (c *Common) Contract() contract.Info { return c.tool.Contract() }

// DefaultOut propose un dossier de résultats.
func (c *Common) DefaultOut() string { return cli.DefaultOut(c.tool.Name, c.host.Name) }

// OpenPath ouvre un fichier ou un dossier dans l'Explorateur.
func (c *Common) OpenPath(path string) error {
	if path == "" {
		return errors.New("chemin vide")
	}
	return winutil.ShellOpen(path)
}

// ChooseFile ouvre un sélecteur de fichier. pattern ex. « *.yaml;*.yml ».
func (c *Common) ChooseFile(title, name, pattern string) (string, error) {
	opts := wruntime.OpenDialogOptions{Title: title}
	if pattern != "" {
		opts.Filters = []wruntime.FileFilter{{DisplayName: name, Pattern: pattern}}
	}
	return wruntime.OpenFileDialog(c.Ctx(), opts)
}

// ChooseDir ouvre un sélecteur de dossier.
func (c *Common) ChooseDir(title string) (string, error) {
	return wruntime.OpenDirectoryDialog(c.Ctx(), wruntime.OpenDialogOptions{Title: title, CanCreateDirectories: true})
}

// ChooseSave ouvre une boîte « Enregistrer sous ».
func (c *Common) ChooseSave(title, def, pattern string) (string, error) {
	opts := wruntime.SaveDialogOptions{Title: title, DefaultFilename: def}
	if pattern != "" {
		opts.Filters = []wruntime.FileFilter{{DisplayName: pattern, Pattern: pattern}}
	}
	return wruntime.SaveFileDialog(c.Ctx(), opts)
}

// CopyText copie un texte dans le presse-papiers.
func (c *Common) CopyText(text string) error {
	return wruntime.ClipboardSetText(c.Ctx(), text)
}

// ReadText lit un fichier texte produit par l'outil (rapport Markdown…).
func (c *Common) ReadText(path string) (string, error) {
	b, err := os.ReadFile(path)
	return string(b), err
}

// RelaunchAdmin relance l'outil élevé puis ferme l'instance courante.
func (c *Common) RelaunchAdmin() error {
	if err := winutil.RelaunchElevated(nil); err != nil {
		return err
	}
	wruntime.Quit(c.Ctx())
	return nil
}

// mergedFS sert /common/* depuis les actifs communs et le reste depuis le
// front de l'outil.
type mergedFS struct {
	common fs.FS
	tool   fs.FS
}

func (m mergedFS) Open(name string) (fs.File, error) {
	if strings.HasPrefix(name, "common/") {
		return m.common.Open(strings.TrimPrefix(name, "common/"))
	}
	return m.tool.Open(name)
}

// Assets construit le système de fichiers servi au WebView.
func Assets(front fs.FS) fs.FS {
	common, err := fs.Sub(assets, "assets")
	if err != nil {
		panic(err)
	}
	return mergedFS{common: common, tool: front}
}

func webviewDir(tool string) string {
	dir := filepath.Join(winutil.ExeDir(), tool+"-data", "webview2")
	if err := os.MkdirAll(dir, 0o700); err == nil {
		return dir
	}
	return filepath.Join(os.TempDir(), "etabli-"+tool+"-webview2")
}

// Run lance l'interface : front contient index.html (et ses scripts) ; app
// est la structure de l'outil exposée au JavaScript (window.go.main.App).
// startup reçoit Common une fois la fenêtre prête.
func Run(tool *cli.Tool, lang string, front fs.FS, app any, startup func(*Common)) int {
	winutil.DetachConsoleIfOwned()
	c := &Common{tool: tool, lang: i18n.Normalize(lang), host: winutil.Host()}
	err := wails.Run(&options.App{
		Title:     tool.Title.In(lang) + " — Établi",
		Width:     1240,
		Height:    820,
		MinWidth:  980,
		MinHeight: 640,
		AssetServer: &assetserver.Options{
			Assets: Assets(front),
		},
		OnStartup: func(ctx context.Context) {
			c.mu.Lock()
			c.ctx = ctx
			c.mu.Unlock()
			if startup != nil {
				startup(c)
			}
		},
		Bind: []any{c, app},
		Windows: &windows.Options{
			WebviewUserDataPath: webviewDir(tool.Name),
		},
	})
	if err != nil {
		os.Stderr.WriteString(err.Error() + "\n")
		return contract.ExitError
	}
	return contract.ExitOK
}

// RunResult est le résultat d'une commande exécutée depuis l'interface.
type RunResult struct {
	Code   int              `json:"code"`
	Out    string           `json:"out"`
	Result *contract.Result `json:"result"`
	Error  string           `json:"error,omitempty"`
}

var runMu sync.Mutex

// RunCommand exécute une commande de l'outil en interne (mêmes sorties que
// la CLI) et relit result.json. args ne contient ni --out ni --lang.
func (c *Common) RunCommand(out string, args ...string) RunResult {
	runMu.Lock()
	defer runMu.Unlock()
	if out == "" {
		out = c.DefaultOut()
	}
	c.tool.OnProgress = func(pct int, label string) { c.Emit("progress", pct, label) }
	defer func() { c.tool.OnProgress = nil }()
	var errb strings.Builder
	full := append(append([]string{}, args...), "--out", out, "--lang", c.Lang(), "--quiet")
	code := c.tool.MainIO(full, io.Discard, &errb)
	rr := RunResult{Code: code, Out: out, Error: strings.TrimSpace(errb.String())}
	if res, err := ReadResult(out); err == nil {
		rr.Result = res
	} else if rr.Error == "" {
		rr.Error = err.Error()
	}
	return rr
}

// ReadResult relit result.json d'un dossier de sortie.
func ReadResult(out string) (*contract.Result, error) {
	b, err := os.ReadFile(filepath.Join(out, contract.ResultFile))
	if err != nil {
		return nil, err
	}
	var res contract.Result
	return &res, json.Unmarshal(b, &res)
}
