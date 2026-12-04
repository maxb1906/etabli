package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/maxb1906/etabli/equerre/internal/engine"
	"github.com/maxb1906/etabli/equerre/internal/fix"
	"github.com/maxb1906/socle/v2/safety/filet"
	"github.com/maxb1906/socle/v2/suite"
	"github.com/maxb1906/socle/v2/winutil"
)

const fwPublic = `SYSTEM\CurrentControlSet\Services\SharedAccess\Parameters\FirewallPolicy\PublicProfile`

// fixInput produit un result.json réel puis remplace ses contrôles.
func fixInput(t *testing.T, dir, host string) string {
	var out bytes.Buffer
	newTool().MainIO([]string{"check", "--profile", "base-entreprise", "--out", filepath.Join(dir, "a"), "--quiet"}, &out, &out)
	p := filepath.Join(dir, "a", "result.json")
	var doc map[string]any
	b, _ := os.ReadFile(p)
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	ko := func(cle, nom string, params map[string]any) engine.CheckResult {
		return engine.CheckResult{ID: cle, Cle: cle, Nom: nom, Statut: engine.Fail, Resultat: engine.KO, Params: params, Titre: suite.T3(cle, cle, cle)}
	}
	ctl := []engine.CheckResult{
		ko("reg-uac", "perso.registre", map[string]any{"cle": `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System`, "valeur": "EnableLUA", "attendu": "1"}),
		ko("reg-absent", "perso.registre", map[string]any{"cle": `HKLM\SOFTWARE\Acme`, "valeur": "Debug", "operateur": "absent"}),
		ko("svc-spool", "perso.service", map[string]any{"service": "Spooler", "etat": "stopped", "demarrage": "disabled"}),
		ko("agent", "agents.service", map[string]any{"agent": "defender"}),
		ko("fw", "securite.parefeu", map[string]any{"profils": []any{"public"}}),
		ko("bitlocker", "securite.bitlocker", nil),
		{ID: "ok", Cle: "ok", Nom: "perso.service", Statut: engine.Pass, Resultat: engine.OK},
	}
	extra := doc["extra"].(map[string]any)
	data := extra["data"].(map[string]any)
	data["controles"] = ctl
	doc["host"].(map[string]any)["name"] = host
	b, _ = json.Marshal(doc)
	os.WriteFile(p, b, 0o644)
	return p
}

func TestFixUndo(t *testing.T) {
	f := fix.NewFake()
	pol := `SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System`
	f.Reg.Set(winutil.HKLM, pol, winutil.DWORD("EnableLUA", 0))
	f.Reg.Set(winutil.HKLM, `SOFTWARE\Acme`, winutil.SZ("Debug", "1"))
	f.Services["Spooler"] = fix.Svc{StartType: "auto", Running: true}
	f.Services["WinDefend"] = fix.Svc{StartType: "disabled", Running: false}
	fixSystem = func() fix.System { return f }
	restorePoint = func(string) filet.RestorePoint { return filet.RestorePoint{Created: true} }
	dir := t.TempDir()
	from := fixInput(t, dir, winutil.Host().Name)
	var out bytes.Buffer
	if code := newTool().MainIO([]string{"fix", "--from", from, "--out", filepath.Join(dir, "sim"), "--quiet"}, &out, &out); code != 1 {
		t.Fatalf("simulation %d %s", code, out.String())
	}
	if v, _ := f.Reg.Get(winutil.HKLM, pol, "EnableLUA"); v.Int != 0 {
		t.Fatal("la simulation a écrit")
	}
	fd := filepath.Join(dir, "fix")
	if code := newTool().MainIO([]string{"fix", "--from", from, "--apply", "--out", fd, "--quiet"}, &out, &out); code != 1 {
		t.Fatalf("fix %d %s", code, out.String())
	}
	if v, _ := f.Reg.Get(winutil.HKLM, pol, "EnableLUA"); v.Int != 1 {
		t.Fatal("UAC")
	}
	if _, err := f.Reg.Get(winutil.HKLM, `SOFTWARE\Acme`, "Debug"); err == nil {
		t.Fatal("valeur non supprimée")
	}
	if s := f.Services["Spooler"]; s.StartType != "disabled" || s.Running {
		t.Fatal(s)
	}
	if s := f.Services["WinDefend"]; s.StartType != "auto" || !s.Running {
		t.Fatal(s)
	}
	if v, err := f.Reg.Get(winutil.HKLM, fwPublic, "EnableFirewall"); err != nil || v.Int != 1 {
		t.Fatal("pare-feu")
	}
	if _, err := os.Stat(filepath.Join(fd, "artefacts", "avant.reg")); err != nil {
		t.Fatal(err)
	}
	if code := newTool().MainIO([]string{"undo", fd, "--apply", "--out", filepath.Join(dir, "undo"), "--quiet"}, &out, &out); code != 0 {
		t.Fatalf("undo %d %s", code, out.String())
	}
	if v, _ := f.Reg.Get(winutil.HKLM, pol, "EnableLUA"); v.Int != 0 {
		t.Fatal("UAC non rétabli")
	}
	if v, _ := f.Reg.Get(winutil.HKLM, `SOFTWARE\Acme`, "Debug"); v.Str != "1" {
		t.Fatal("valeur non rétablie")
	}
	if s := f.Services["Spooler"]; s.StartType != "auto" || !s.Running {
		t.Fatal(s)
	}
	if _, err := f.Reg.Get(winutil.HKLM, fwPublic, "EnableFirewall"); err == nil {
		t.Fatal("valeur créée non retirée")
	}
}

func TestFixRefusals(t *testing.T) {
	f := fix.NewFake()
	fixSystem = func() fix.System { return f }
	restorePoint = func(string) filet.RestorePoint { return filet.RestorePoint{Error: "désactivée"} }
	dir := t.TempDir()
	var out bytes.Buffer
	if code := newTool().MainIO([]string{"fix", "--from", fixInput(t, dir, "AUTRE-PC"), "--apply", "--out", filepath.Join(dir, "x"), "--quiet"}, &out, &out); code != suite.ExitError {
		t.Fatalf("autre poste : %d", code)
	}
	f.Reg.Set(winutil.HKLM, `SOFTWARE\Policies\Microsoft\WindowsFirewall\PublicProfile`, winutil.DWORD("EnableFirewall", 0))
	if code := newTool().MainIO([]string{"fix", "--from", fixInput(t, t.TempDir(), winutil.Host().Name), "--apply", "--out", filepath.Join(dir, "y"), "--quiet"}, &out, &out); code != suite.ExitRefused {
		t.Fatalf("sans point de restauration : %d", code)
	}
	if _, err := f.Reg.Get(winutil.HKLM, `SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System`, "EnableLUA"); err == nil {
		t.Fatal("écrit malgré le refus")
	}
}
