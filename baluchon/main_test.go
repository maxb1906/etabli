package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/maxb1906/socle/v2/cli"
	"github.com/maxb1906/socle/v2/suite"
)

func run(args ...string) (int, string) {
	var out bytes.Buffer
	code := newTool().MainIO(args, &out, &out)
	return code, out.String()
}

func TestContract(t *testing.T) {
	if p := newTool().Bundle.Problems(); len(p) > 0 {
		t.Fatal(p)
	}
	code, out := run("--contract")
	var info cli.Info
	if code != 0 || json.Unmarshal([]byte(out), &info) != nil || !info.Writes {
		t.Fatal(out)
	}
}

func TestCaptureRestoreCLI(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("simulation hors Windows ; sous Windows, couvert par les tests d'intégration")
	}
	root := t.TempDir()
	home := filepath.Join(root, "profil")
	t.Setenv("BALUCHON_PROFILE", home)
	os.MkdirAll(filepath.Join(home, "Documents", "Projet"), 0o755)
	os.WriteFile(filepath.Join(home, "Documents", "Projet", "plan.txt"), []byte("plan"), 0o644)
	os.MkdirAll(filepath.Join(home, ".ssh"), 0o700)
	os.WriteFile(filepath.Join(home, ".ssh", "config"), []byte("Host x"), 0o600)
	pass := filepath.Join(root, "pass.txt")
	os.WriteFile(pass, []byte("une phrase longue\n"), 0o600)

	if code, out := run("detect", "--out", filepath.Join(root, "det")); code != 0 {
		t.Fatal(code, out)
	}
	if code, out := run("capture", "--out", filepath.Join(root, "cap"), "--passphrase-file", pass, "--dest", filepath.Join(root, "usb"), "--items", "folders,ssh"); code != 0 {
		t.Fatal(code, out)
	}
	arch, _ := filepath.Glob(filepath.Join(root, "usb", "*.baluchon"))
	if len(arch) != 1 {
		t.Fatal(arch)
	}
	if code, out := run("inspect", arch[0]); code != 0 || !strings.Contains(out, "folders") {
		t.Fatal(out)
	}
	if code, out := run("verify", arch[0], "--passphrase-file", pass); code != 0 || !strings.Contains(out, "intègre") {
		t.Fatal(out)
	}
	if code, _ := run("capture", "--out", filepath.Join(root, "x")); code != suite.ExitError {
		t.Fatal("capture sans phrase de passe acceptée")
	}
	// Simulation : rien n'est écrit.
	os.Remove(filepath.Join(home, "Documents", "Projet", "plan.txt"))
	if code, out := run("restore", arch[0], "--passphrase-file", pass, "--out", filepath.Join(root, "sim")); code != 0 {
		t.Fatal(code, out)
	}
	if _, err := os.Stat(filepath.Join(home, "Documents", "Projet", "plan.txt")); err == nil {
		t.Fatal("écrit en simulation")
	}
	if code, out := run("restore", arch[0], "--passphrase-file", pass, "--apply", "--out", filepath.Join(root, "real")); code != 0 {
		b, _ := os.ReadFile(filepath.Join(root, "real", "result.json"))
		t.Fatal(code, out, string(b))
	}
	if b, _ := os.ReadFile(filepath.Join(home, "Documents", "Projet", "plan.txt")); string(b) != "plan" {
		t.Fatal("fichier non restauré")
	}
	if _, err := os.Stat(filepath.Join(home, ".ssh", "config (Baluchon)")); err != nil {
		t.Fatal("conflit non renommé")
	}
	os.WriteFile(pass, []byte("mauvaise phrase\n"), 0o600)
	if code, _ := run("restore", arch[0], "--passphrase-file", pass, "--out", filepath.Join(root, "bad")); code != suite.ExitError {
		t.Fatal("mauvaise phrase acceptée")
	}
}
