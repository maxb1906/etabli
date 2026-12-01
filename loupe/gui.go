package main

import (
	"embed"
	"io/fs"
	"strconv"

	"github.com/maxb1906/socle/v2/cli"
	"github.com/maxb1906/socle/v2/cli/gui"
)

//go:embed all:frontend
var frontend embed.FS

// App est exposée au JavaScript (window.go.main.App).
type App struct {
	common *gui.Common
}

// Diagnose lance le diagnostic (mêmes sorties que la CLI).
func (a *App) Diagnose(out string, minutes, days int) gui.RunResult {
	return a.common.RunCommand(out, "diagnose", "--minutes", strconv.Itoa(minutes), "--days", strconv.Itoa(days))
}

// Compare compare deux result.json.
func (a *App) Compare(out, before, after string) gui.RunResult {
	return a.common.RunCommand(out, "compare", before, after)
}

func runGUI(t *cli.Tool, lang string) int {
	front, err := fs.Sub(frontend, "frontend")
	if err != nil {
		panic(err)
	}
	app := &App{}
	return gui.Run(t, lang, front, app, func(c *gui.Common) { app.common = c })
}
