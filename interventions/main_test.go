package interventions

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/maxb1906/etabli/interventions/internal/scenario"
	"github.com/maxb1906/socle/v2/cli"
)

func run(args ...string) (int, string) {
	var out bytes.Buffer
	code := newTool().MainIO(args, &out, &out)
	return code, out.String()
}

func TestContractAndScenarios(t *testing.T) {
	if p := newTool().Bundle.Problems(); len(p) > 0 {
		t.Fatal(p)
	}
	code, out := run("--contract")
	var info cli.Info
	if code != 0 || json.Unmarshal([]byte(out), &info) != nil || info.Tool != "interventions" {
		t.Fatal(out)
	}
	if code, out := run("scenarios"); code != 0 || strings.Count(out, "\n") != 5 {
		t.Fatal(out)
	}
}

// TestEndToEndRealTools compile les vrais outils et déroule le scénario
// « ticket récurrent » (Loupe puis Purge en simulation) jusqu'aux livrables.
func TestEndToEndRealTools(t *testing.T) {
	if testing.Short() {
		t.Skip("compilation des outils")
	}
	bin := t.TempDir()
	root, _ := filepath.Abs("..")
	// Loupe vit dans son propre dépôt (réorganisation des suites) : il est
	// compilé depuis le dossier voisin ../loupe, sinon le test est sauté.
	loupe := filepath.Join(root, "..", "loupe")
	if _, err := os.Stat(filepath.Join(loupe, "go.mod")); err != nil {
		t.Skip("dépôt loupe absent à côté d'etabli")
	}
	for _, name := range []string{"loupe", "purge", "equerre", "baluchon"} {
		exe := filepath.Join(bin, name)
		if runtime.GOOS == "windows" {
			exe += ".exe"
		}
		cmd := exec.Command("go", "build", "-o", exe, "./"+name)
		cmd.Dir = root
		if name == "loupe" {
			cmd = exec.Command("go", "build", "-o", exe, ".")
			cmd.Dir = loupe
		}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build %s : %v\n%s", name, err, out)
		}
	}
	t.Setenv("ETABLI_TOOLS", bin)
	t.Setenv("PURGE_ROOT", t.TempDir())
	t.Setenv("PURGE_DATA", t.TempDir())
	if code, out := run("tools"); code != 0 || strings.Contains(out, "absent") {
		t.Fatal(code, out)
	}
	dir := filepath.Join(t.TempDir(), "intervention")
	if code, out := run("new", "ticket_recurrent", dir, "--technicien", "Maxime", "--ticket", "T-7", "--symptome", "PC lent le matin"); code != 0 {
		t.Fatal(code, out)
	}
	for i := 0; i < 2; i++ {
		if code, out := run("step", dir, "next"); code != 0 {
			t.Fatal(code, out)
		}
	}
	iv, err := scenario.Load(dir)
	if err != nil || iv.Next() != nil {
		t.Fatal(err, iv.Next())
	}
	if code, out := run("deliver", dir, "--out", filepath.Join(t.TempDir(), "o")); code != 0 {
		t.Fatal(code, out)
	}
	md, _ := os.ReadFile(filepath.Join(dir, "ticket.md"))
	if !strings.Contains(string(md), "T-7") || !strings.Contains(string(md), "PC lent le matin") {
		t.Fatal(string(md))
	}
	if code, out := run("verify", dir); code != 0 || !strings.Contains(out, "intègre") {
		t.Fatal(out)
	}
}
