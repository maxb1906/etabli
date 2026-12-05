package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maxb1906/etabli/equerre/internal/pv"
	"github.com/maxb1906/socle/v2/cli"
	"github.com/maxb1906/socle/v2/suite"
)

func TestContractCatalog(t *testing.T) {
	tool := newTool()
	if p := tool.Bundle.Problems(); len(p) > 0 {
		t.Fatal(p)
	}
	var out bytes.Buffer
	if tool.MainIO([]string{"--contract"}, &out, &out) != 0 {
		t.Fatal(out.String())
	}
	var info cli.Info
	if json.Unmarshal(out.Bytes(), &info) != nil || info.Tool != "equerre" || info.Writes {
		t.Fatal(info)
	}
	out.Reset()
	if tool.MainIO([]string{"catalog", "--json"}, &out, &out) != 0 || !strings.Contains(out.String(), "securite.bitlocker") {
		t.Fatal(out.String())
	}
	out.Reset()
	if tool.MainIO([]string{"validate", "--profile", "poste-hybride"}, &out, &out) != 0 || !strings.Contains(out.String(), "identite.jonction") {
		t.Fatal(out.String())
	}
}

func TestCheckRetryPV(t *testing.T) {
	dir := t.TempDir()
	var out bytes.Buffer
	code := newTool().MainIO([]string{"check", "--profile", "base-entreprise", "--out", filepath.Join(dir, "a"), "--technicien", "Maxime", "--quiet"}, &out, &out)
	// Hors Windows, la sonde ne lit rien : contrôles en erreur → non conforme.
	if code != suite.ExitFail {
		t.Fatal(code, out.String())
	}
	var d pv.Data
	if _, err := cli.ReadData(filepath.Join(dir, "a"), &d); err != nil || d.Remise.Technicien != "Maxime" || len(d.Controles) < 10 {
		t.Fatalf("%+v", d)
	}
	html, _ := os.ReadFile(filepath.Join(dir, "a", "report.html"))
	if !strings.Contains(string(html), "PV de remise") || !strings.Contains(string(html), "NON CONFORME") {
		t.Fatal("PV")
	}
	code = newTool().MainIO([]string{"check", "--profile", "base-entreprise", "--retry", filepath.Join(dir, "a", "result.json"), "--out", filepath.Join(dir, "b"), "--quiet"}, &out, &out)
	if code != suite.ExitFail {
		t.Fatal(code)
	}
	code = newTool().MainIO([]string{"pv", "--from", filepath.Join(dir, "a", "result.json"), "--utilisateur", "Jean Dupont", "--ticket", "T-42", "--out", filepath.Join(dir, "c"), "--lang", "en", "--quiet"}, &out, &out)
	html, _ = os.ReadFile(filepath.Join(dir, "c", "report.html"))
	if code != suite.ExitFail || !strings.Contains(string(html), "Jean Dupont") || !strings.Contains(string(html), "Computer handover report") {
		t.Fatal(code)
	}
	if newTool().MainIO([]string{"check", "--out", filepath.Join(dir, "d")}, &out, &out) != suite.ExitError {
		t.Fatal("profil manquant accepté")
	}
}

// Le catalogue allemand est complet : le socle l'active.
func TestGerman(t *testing.T) {
	b := newTool().Bundle
	if !b.HasLang("de") {
		t.Fatalf("langues = %v, allemand attendu", b.Languages())
	}
	if got := b.T("de", "tab.check"); got != "Prüfung" {
		t.Errorf("tab.check (de) = %q", got)
	}
}
