package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/maxb1906/socle/v2/cli"
	"github.com/maxb1906/socle/v2/suite"
)

func run(t *testing.T, args ...string) (int, string) {
	t.Helper()
	var out bytes.Buffer
	code := newTool().MainIO(args, &out, &out)
	return code, out.String()
}

func TestContract(t *testing.T) {
	if p := newTool().Bundle.Problems(); len(p) > 0 {
		t.Fatal(p)
	}
	code, out := run(t, "--contract")
	var info cli.Info
	if code != 0 || json.Unmarshal([]byte(out), &info) != nil || !info.Writes {
		t.Fatal(out)
	}
	for _, c := range info.Commands {
		if (c.Name == "apply" || c.Name == "undo" || c.Name == "trash") != c.Writes {
			t.Errorf("%s : writes=%v", c.Name, c.Writes)
		}
	}
}

func TestPlanApplyDryRun(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("simulation hors Windows ; sous Windows, couvert par les tests d'intégration")
	}
	root := t.TempDir()
	t.Setenv("PURGE_ROOT", root)
	t.Setenv("PURGE_DATA", filepath.Join(root, "data"))
	tmp := filepath.Join(root, "Temp", "vieux.tmp")
	os.MkdirAll(filepath.Dir(tmp), 0o755)
	os.WriteFile(tmp, []byte("x"), 0o644)
	old := time.Now().AddDate(0, 0, -30)
	os.Chtimes(tmp, old, old)

	out := filepath.Join(root, "plan")
	code, txt := run(t, "plan", "--profile", "prudent", "--out", out)
	if code != 0 {
		t.Fatal(code, txt)
	}
	if _, err := os.Stat(filepath.Join(out, "plan.json")); err != nil {
		t.Fatal(err)
	}
	html, _ := os.ReadFile(filepath.Join(out, "report.html"))
	if !strings.Contains(string(html), "cache.temp.user") && !strings.Contains(string(html), "Fichiers temporaires") {
		t.Fatal("plan sans fichiers temporaires")
	}
	// Sans --apply : simulation, le fichier reste.
	code, txt = run(t, "apply", "--plan", filepath.Join(out, "plan.json"), "--out", filepath.Join(root, "dry"))
	if code != 0 || !strings.Contains(txt, "Simulation") {
		t.Fatal(code, txt)
	}
	if _, err := os.Stat(tmp); err != nil {
		t.Fatal("modifié en simulation")
	}
	// Avec --apply (action utilisateur de risque faible : pas de point de restauration).
	code, txt = run(t, "apply", "--plan", filepath.Join(out, "plan.json"), "--select", "cache.temp.user", "--apply", "--out", filepath.Join(root, "real"))
	if code != 0 {
		t.Fatal(code, txt)
	}
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Fatal("fichier temporaire non supprimé")
	}
	if _, err := os.Stat(filepath.Join(root, "real", "journal.jsonl")); err != nil {
		t.Fatal("journal absent")
	}
	code, txt = run(t, "history")
	if code != 0 || !strings.Contains(txt, "cache.temp.user") {
		t.Fatal(txt)
	}
	if code, _ := run(t, "trash", "list"); code != 0 {
		t.Fatal(code)
	}
	if code, _ := run(t, "undo", "inexistant", "--out", filepath.Join(root, "u")); code != suite.ExitError {
		t.Fatal("undo inexistant")
	}
	if code, _ := run(t, "plan", "--profile", "nimporte", "--out", filepath.Join(root, "x")); code != suite.ExitError {
		t.Fatal("profil inconnu")
	}
}
