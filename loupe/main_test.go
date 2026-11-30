package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/maxb1906/etabli/pkg/contract"
)

func TestContractAndCatalog(t *testing.T) {
	tool := newTool()
	var out bytes.Buffer
	if code := tool.MainIO([]string{"--contract"}, &out, &out); code != 0 {
		t.Fatal(code)
	}
	var info contract.Info
	if err := json.Unmarshal(out.Bytes(), &info); err != nil || info.Tool != "loupe" || info.Writes || len(info.Commands) != 2 {
		t.Fatal(info, err)
	}
	if p := tool.Bundle.CheckComplete(); len(p) > 0 {
		t.Fatal(p)
	}
}

func TestDiagnoseCLI(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "out")
	var out bytes.Buffer
	code := newTool().MainIO([]string{"diagnose", "--out", dir, "--quiet"}, &out, &out)
	if code > contract.ExitFail {
		t.Fatal(code, out.String())
	}
	for _, f := range []string{"manifest.json", "result.json", "report.html", "ticket.md"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Error(f, err)
		}
	}
	if code := newTool().MainIO([]string{"diagnose", "--minutes", "99", "--out", dir}, &out, &out); code != contract.ExitError {
		t.Fatal(code)
	}
}
