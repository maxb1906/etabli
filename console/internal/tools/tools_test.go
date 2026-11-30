package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/maxb1906/etabli/pkg/contract"
)

// Le binaire de test se fait passer pour un outil quand ETABLI_FAKE_TOOL est
// défini : il répond à --contract et écrit un result.json.
func TestMain(m *testing.M) {
	if name := os.Getenv("ETABLI_FAKE_TOOL"); name != "" {
		if len(os.Args) > 1 && os.Args[1] == "--contract" {
			json.NewEncoder(os.Stdout).Encode(contract.Info{Contract: contract.Version, Tool: name, Version: "9.9"})
			os.Exit(0)
		}
		var out string
		for i, a := range os.Args {
			if a == "--out" && i+1 < len(os.Args) {
				out = os.Args[i+1]
			}
		}
		os.MkdirAll(out, 0o700)
		res := contract.Result{Tool: name, Status: contract.StatusWarn, ExitCode: 1, Summary: []contract.Text{contract.T("secret="+os.Getenv("BALUCHON_PASSPHRASE"), "x")}}
		b, _ := json.Marshal(res)
		os.WriteFile(filepath.Join(out, contract.ResultFile), b, 0o600)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

func fakeTools(t *testing.T) string {
	dir := t.TempDir()
	exe, _ := os.Executable()
	for _, n := range []string{"loupe", "equerre"} {
		script := filepath.Join(dir, exeName(n))
		body := fmt.Sprintf("#!/bin/sh\nETABLI_FAKE_TOOL=%s exec %q \"$@\"\n", n, exe)
		os.WriteFile(script, []byte(body), 0o755)
	}
	os.WriteFile(filepath.Join(dir, exeName("purge")), []byte("#!/bin/sh\necho pas du json\n"), 0o755)
	return dir
}

func TestDiscoverAndRun(t *testing.T) {
	if filepath.Separator == '\\' {
		t.Skip("faux outils en script shell")
	}
	dir := fakeTools(t)
	list := Discover(context.Background(), dir)
	got := map[string]Tool{}
	for _, x := range list {
		got[x.Name] = x
	}
	if !got["loupe"].Compatible || got["loupe"].Info.Version != "9.9" || got["purge"].Compatible || got["baluchon"].Present {
		t.Fatalf("%+v", list)
	}
	lt, ok := Find(list, "loupe")
	if !ok {
		t.Fatal("loupe")
	}
	out := filepath.Join(t.TempDir(), "o")
	code, err := ExecRunner{}.Run(context.Background(), Request{Tool: lt, Args: []string{"diagnose"}, Out: out, Lang: "fr", Env: []string{"BALUCHON_PASSPHRASE=abc"}})
	if err != nil || code != 1 {
		t.Fatal(code, err)
	}
	res, err := ReadResult(out)
	if err != nil || res.Summary[0].FR != "secret=abc" {
		t.Fatal(res, err)
	}
}
