package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maxb1906/etabli/pkg/contract"
	"github.com/maxb1906/etabli/pkg/report"
)

func testTool() *Tool {
	return &Tool{
		Name: "essai", Title: contract.T("Essai", "Test"), Version: "1.2.3", Schema: "essai/1", Writes: true,
		Commands: []*Command{
			{Name: "scan", Output: true, Desc: contract.T("Analyse", "Scan"), Flags: []contract.FlagSpec{{Name: "minutes", Kind: "int"}, {Name: "deep", Kind: "bool"}},
				Run: func(c *Context) (*Outcome, error) {
					return &Outcome{Status: contract.StatusWarn, Summary: []contract.Text{contract.T("Résumé", "Summary")},
						Findings: []contract.Finding{{ID: "b", Severity: contract.SevLow, Title: contract.T("b", "b")}, {ID: "a", Severity: contract.SevCritical, Title: contract.T("a", "a")}},
						Data:     map[string]any{"minutes": c.Opts.Int("minutes", 0), "deep": c.Opts.Bool("deep"), "args": c.Opts.Args},
						Report:   &report.Document{Title: "Essai"}}, nil
				}},
			{Name: "clean", Output: true, Writes: true, Risk: contract.RiskLow,
				Run: func(c *Context) (*Outcome, error) {
					return &Outcome{Status: contract.StatusOK, Reboot: c.Apply(), Data: c.Mode()}, nil
				}},
			{Name: "boom", Output: true, Run: func(*Context) (*Outcome, error) { return nil, errors.New("prérequis absent") }},
			{Name: "panic", Run: func(*Context) (*Outcome, error) { panic("x") }},
			{Name: "list", Run: func(*Context) (*Outcome, error) { return &Outcome{Text: "liste\n", Data: []string{"a"}}, nil }},
		},
	}
}

func run(t *testing.T, args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := testTool().MainIO(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestContract(t *testing.T) {
	code, out, _ := run(t, "--contract")
	var info contract.Info
	if code != 0 || json.Unmarshal([]byte(out), &info) != nil {
		t.Fatal(code, out)
	}
	if info.Contract != contract.Version || info.Tool != "essai" || len(info.Commands) != 5 || !info.Commands[1].Writes {
		t.Fatalf("%+v", info)
	}
}

func TestScanOutputs(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "out dir")
	code, out, _ := run(t, "scan", "pos1", "--out", dir, "--minutes", "5", "--deep", "--lang", "en")
	if code != contract.ExitWarn {
		t.Fatal(code, out)
	}
	if !strings.Contains(out, "Summary") || !strings.Contains(out, "Warnings") {
		t.Fatal(out)
	}
	var res contract.Result
	b, _ := os.ReadFile(filepath.Join(dir, contract.ResultFile))
	if err := json.Unmarshal(b, &res); err != nil {
		t.Fatal(err)
	}
	if res.Findings[0].ID != "a" || res.Counts.Critical != 1 || res.ExitCode != 1 || res.Mode != "read-only" || res.Schema != "essai/1" {
		t.Fatalf("%+v", res)
	}
	var data struct {
		Minutes int
		Deep    bool
		Args    []string
	}
	if json.Unmarshal(res.Data, &data) != nil || data.Minutes != 5 || !data.Deep || data.Args[0] != "pos1" {
		t.Fatal(string(res.Data))
	}
	for _, f := range []string{contract.ReportFile, contract.MarkdownFile, contract.ManifestFile} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Fatal(f, err)
		}
	}
	if bad, err := contract.VerifyManifest(dir); err != nil || len(bad) > 0 {
		t.Fatal(bad, err)
	}
}

func TestDryRunApply(t *testing.T) {
	dir := t.TempDir()
	code, out, _ := run(t, "clean", "--out", dir)
	if code != 0 || !strings.Contains(out, "Simulation") {
		t.Fatal(code, out)
	}
	code, out, _ = run(t, "clean", "--out", dir, "--apply", "--json")
	var res contract.Result
	if json.Unmarshal([]byte(out), &res) != nil || code != contract.ExitReboot || res.Mode != "apply" {
		t.Fatal(code, out)
	}
	if code, _, _ := run(t, "clean", "--dry-run", "--apply"); code != contract.ExitError {
		t.Fatal(code)
	}
}

func TestErrors(t *testing.T) {
	dir := t.TempDir()
	code, _, errs := run(t, "boom", "--out", dir)
	if code != contract.ExitError || !strings.Contains(errs, "prérequis absent") {
		t.Fatal(code, errs)
	}
	if _, err := os.Stat(filepath.Join(dir, contract.ResultFile)); err != nil {
		t.Fatal("result.json absent après erreur")
	}
	if code, _, _ := run(t, "panic"); code != contract.ExitError {
		t.Fatal(code)
	}
	if code, _, _ := run(t, "inconnue"); code != contract.ExitError {
		t.Fatal(code)
	}
	if code, _, _ := run(t, "scan", "--nope"); code != contract.ExitError {
		t.Fatal(code)
	}
	if code, _, _ := run(t, "scan", "--minutes", "x"); code != contract.ExitError {
		t.Fatal(code)
	}
	if code, _, _ := run(t); code != contract.ExitError {
		t.Fatal("sans GUI")
	}
}

func TestListAndHelp(t *testing.T) {
	code, out, _ := run(t, "list")
	if code != 0 || out != "liste\n" {
		t.Fatal(out)
	}
	_, out, _ = run(t, "list", "--json")
	if strings.TrimSpace(out) != "[\n  \"a\"\n]" {
		t.Fatal(out)
	}
	_, out, _ = run(t, "--help")
	if !strings.Contains(out, "--minutes <int>") {
		t.Fatal(out)
	}
}
