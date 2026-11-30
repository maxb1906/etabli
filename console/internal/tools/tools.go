// Package tools détecte les outils de la suite posés à côté de la console,
// lit leur description --contract et les exécute (processus enfant sans
// fenêtre, ou élevé si l'action l'exige).
package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/maxb1906/etabli/pkg/contract"
	"github.com/maxb1906/etabli/pkg/winutil"
)

// Names sont les outils connus de la suite.
var Names = []string{"loupe", "equerre", "purge", "baluchon"}

// Tool est un outil détecté.
type Tool struct {
	Name       string         `json:"nom"`
	Path       string         `json:"chemin"`
	Present    bool           `json:"present"`
	Compatible bool           `json:"compatible"`
	Info       *contract.Info `json:"contrat,omitempty"`
	Error      string         `json:"erreur,omitempty"`
}

// exeName renvoie le nom de fichier de l'outil sur la plateforme.
func exeName(name string) string {
	if filepath.Separator == '\\' {
		return name + ".exe"
	}
	return name
}

// Discover cherche les outils dans dir et lit leur contrat (délai 15 s).
func Discover(ctx context.Context, dir string) []Tool {
	var out []Tool
	for _, n := range Names {
		t := Tool{Name: n, Path: filepath.Join(dir, exeName(n))}
		if st, err := os.Stat(t.Path); err != nil || st.IsDir() {
			t.Error = "absent"
			out = append(out, t)
			continue
		}
		t.Present = true
		cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		cmd := exec.CommandContext(cctx, t.Path, "--contract")
		winutil.HideWindow(cmd)
		var stdout bytes.Buffer
		cmd.Stdout = &stdout
		err := cmd.Run()
		cancel()
		if err != nil {
			t.Error = "--contract : " + err.Error()
			out = append(out, t)
			continue
		}
		var info contract.Info
		if err := json.Unmarshal(stdout.Bytes(), &info); err != nil {
			t.Error = "--contract illisible : " + err.Error()
			out = append(out, t)
			continue
		}
		t.Info = &info
		t.Compatible = info.Contract == contract.Version && info.Tool == n
		if !t.Compatible {
			t.Error = fmt.Sprintf("contrat incompatible (%s, %s)", info.Contract, info.Tool)
		}
		out = append(out, t)
	}
	return out
}

// Find renvoie l'outil nommé.
func Find(list []Tool, name string) (Tool, bool) {
	for _, t := range list {
		if t.Name == name {
			return t, t.Present && t.Compatible
		}
	}
	return Tool{}, false
}

// Request est une exécution d'outil.
type Request struct {
	Tool     Tool
	Args     []string // commande et options, sans --out/--lang/--quiet
	Out      string
	Lang     string
	Env      []string // variables ajoutées (secrets : jamais sur la ligne de commande)
	Elevated bool     // lancer avec élévation UAC (pas d'environnement transmis)
}

// Runner exécute un outil.
type Runner interface {
	Run(ctx context.Context, r Request) (int, error)
}

// ExecRunner exécute réellement les outils.
type ExecRunner struct{}

// Run lance l'outil et attend sa fin.
func (ExecRunner) Run(ctx context.Context, r Request) (int, error) {
	args := append(append([]string{}, r.Args...), "--out", r.Out, "--lang", r.Lang, "--quiet")
	if r.Elevated && !winutil.IsAdmin() {
		return winutil.RunElevated(r.Tool.Path, args)
	}
	cmd := exec.CommandContext(ctx, r.Tool.Path, args...)
	winutil.HideWindow(cmd)
	cmd.Env = append(os.Environ(), r.Env...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	if cmd.ProcessState != nil {
		code := cmd.ProcessState.ExitCode()
		if code >= 0 && code <= 5 {
			return code, nil
		}
	}
	if err != nil && stderr.Len() > 0 {
		err = fmt.Errorf("%v : %s", err, bytes.TrimSpace(stderr.Bytes()))
	}
	return contract.ExitError, err
}

// ReadResult relit result.json d'une sortie d'outil.
func ReadResult(out string) (*contract.Result, error) {
	b, err := os.ReadFile(filepath.Join(out, contract.ResultFile))
	if err != nil {
		return nil, err
	}
	var res contract.Result
	return &res, json.Unmarshal(b, &res)
}
