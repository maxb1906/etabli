package console_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestNettoyageChain déroule le profil « Nettoyage » de bout en bout avec les
// vrais exe : Cadastre (dépôt voisin ../cadastre) écrit sa sélection, que la
// console passe à Purge en simulation ({{sortie:cadastre}}). Rien n'est
// supprimé.
func TestNettoyageChain(t *testing.T) {
	if testing.Short() {
		t.Skip("compilation des outils")
	}
	root, _ := filepath.Abs("..")
	cadastre := filepath.Join(root, "..", "cadastre")
	if _, err := os.Stat(filepath.Join(cadastre, "go.mod")); err != nil {
		t.Skip("dépôt cadastre absent à côté d'etabli")
	}
	tools := filepath.Join(t.TempDir(), "outils")
	arch := filepath.Join(tools, runtime.GOARCH)
	_ = os.MkdirAll(arch, 0o755)
	build := func(dir, pkg, name string) string {
		exe := filepath.Join(arch, name)
		cmd := exec.Command("go", "build", "-o", exe, pkg)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build %s : %v\n%s", name, err, out)
		}
		return exe
	}
	console := filepath.Join(t.TempDir(), "etabli")
	if out, err := exec.Command("go", "build", "-o", console, "./cmd/etabli").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	var entries []map[string]any
	for _, tl := range []struct{ id, exe string }{{"cadastre", build(cadastre, ".", "cadastre")}, {"purge", build(root, "./purge", "purge")}} {
		out, err := exec.Command(tl.exe, "suite", "info", "--json").Output()
		if err != nil {
			t.Fatal(tl.id, err)
		}
		var m struct{ Version, Contract string }
		_ = json.Unmarshal(out, &m)
		b, _ := os.ReadFile(tl.exe)
		sum := sha256.Sum256(b)
		entries = append(entries, map[string]any{"tool": tl.id, "version": m.Version, "arch": runtime.GOARCH, "os": runtime.GOOS,
			"file": runtime.GOARCH + "/" + filepath.Base(tl.exe), "sha256": hex.EncodeToString(sum[:]), "size": len(b), "contract": m.Contract})
	}
	man, _ := json.Marshal(map[string]any{"suite": "test", "generated": time.Now().UTC(), "tools": entries})
	_ = os.WriteFile(filepath.Join(tools, "manifest.json"), man, 0o644)

	vol := t.TempDir()
	victim := filepath.Join(vol, "fichier.tmp")
	_ = os.WriteFile(victim, []byte(strings.Repeat("x", 4096)), 0o644)
	data := t.TempDir()
	cmd := exec.Command(console, "--lang", "fr", "--data", data, "--tools", tools, "run", "--profile", "nettoyage", "--target", "local",
		"--param", "cadastre.volumes="+vol, "--yes", "--no-pdf")
	cmd.Env = append(os.Environ(), "PURGE_ROOT="+t.TempDir(), "PURGE_DATA="+t.TempDir())
	out, err := cmd.CombinedOutput()
	if ee, ok := err.(*exec.ExitError); err != nil && (!ok || ee.ExitCode() > 2) {
		t.Fatalf("%v\n%s", err, out)
	}
	// La sélection de Cadastre existe et Purge a reçu son chemin.
	var sel []string
	_ = filepath.WalkDir(data, func(p string, d os.DirEntry, _ error) error {
		if d != nil && !d.IsDir() && d.Name() == "cadastre-selection.json" {
			sel = append(sel, p)
		}
		return nil
	})
	if len(sel) != 1 {
		t.Fatalf("sélection Cadastre : %v\n%s", sel, out)
	}
	// Les paramètres effectifs de l'étape Purge désignent la sélection écrite
	// par Cadastre (consignés dans le dossier d'intervention).
	want := filepath.ToSlash(sel[0])
	var found []string
	_ = filepath.WalkDir(data, func(p string, d os.DirEntry, _ error) error {
		if d == nil || d.IsDir() || p == sel[0] {
			return nil
		}
		if b, err := os.ReadFile(p); err == nil && strings.Contains(string(b), want) {
			found = append(found, p)
		}
		return nil
	})
	t.Logf("%v", found)
	if len(found) == 0 {
		t.Fatalf("chemin de la sélection absent des traces de l'étape Purge")
	}
	if _, err := os.Stat(victim); err != nil {
		t.Fatal("un fichier a été supprimé")
	}
}
