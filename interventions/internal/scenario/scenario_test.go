package scenario

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maxb1906/etabli/interventions/internal/tools"
	"github.com/maxb1906/socle/v2/cli"
	"github.com/maxb1906/socle/v2/suite"
)

// FakeRunner simule les outils en écrivant des résultats réalistes.
type FakeRunner struct {
	Calls []tools.Request
	Fail  string // outil.commande à faire échouer
}

func (f *FakeRunner) Run(_ context.Context, r tools.Request) (int, error) {
	f.Calls = append(f.Calls, r)
	key := r.Tool.Name + "." + r.Args[0]
	os.MkdirAll(r.Out, 0o700)
	if key == f.Fail {
		return suite.ExitError, errors.New("échec simulé")
	}
	res := cli.Result{Contract: cli.Version, Tool: r.Tool.Name, Status: suite.StatusOK, Ended: time.Now(), Host: suite.Host{Name: "PC-TEST"},
		Summary: suite.T(key+" terminé", key+" done")}
	var data any
	switch key {
	case "loupe.diagnose":
		res.Findings = []suite.Finding{{ID: "wu.echecs.repetes", Severity: suite.SevMedium, Title: suite.T3("4 échecs WU", "4 WU-fouten", "4 WU failures"), Link: "purge:cache.wu"},
			{ID: "profil.temporaire", Severity: suite.SevHigh, Title: suite.T3("Profil temporaire", "Tijdelijk profiel", "Temp profile"), Link: "purge:profiles.corrupt"}}
	case "purge.plan":
		os.WriteFile(filepath.Join(r.Out, "plan.json"), []byte(`{"tool":"purge"}`), 0o600)
	case "equerre.check":
		data = map[string]any{"profil": map[string]any{"nom": "Base", "version": 2, "client": "ACME"}, "verdict": "conforme", "verdict_texte": suite.T3("CONFORME", "CONFORM", "COMPLIANT"),
			"controles": []map[string]any{{"nom": "BitLocker", "famille": "securite", "statut": "pass", "gravite": "bloquant", "attendu": "actif", "constate": "actif"}}}
	case "baluchon.capture":
		dest := r.Args[2]
		os.MkdirAll(dest, 0o700)
		os.WriteFile(filepath.Join(dest, "PC-ANCIEN_jd_2026-11-30.baluchon"), []byte("x"), 0o600)
	case "baluchon.restore":
		data = map[string]any{"archive": map[string]any{"poste": "PC-ANCIEN", "utilisateur": "jd", "categories": []map[string]any{{"id": "folders", "elements": 10, "taille": 2048}}},
			"statistiques": map[string]int{"fait": 10}, "operations": []map[string]any{{"statut": "manuel", "detail": suite.T3("Reconnecter Chrome", "Chrome opnieuw verbinden", "Reconnect Chrome")}}}
	case "loupe.compare":
		res.Summary = suite.T3("Démarrage : 95 s → 40 s", "Opstarten: 95 s → 40 s", "Boot: 95 s → 40 s")
	}
	if data != nil {
		res.Extra = extraJSON(data)
	}
	b, _ := json.Marshal(res)
	os.WriteFile(filepath.Join(r.Out, cli.ResultFile), b, 0o600)
	os.WriteFile(filepath.Join(r.Out, cli.ReportFile), []byte("<html></html>"), 0o600)
	return suite.ExitOK, nil
}

func allTools() []tools.Tool {
	var out []tools.Tool
	for _, n := range tools.Names {
		out = append(out, tools.Tool{Name: n, Present: true, Compatible: true, Path: "/fake/" + n})
	}
	return out
}

func runAll(t *testing.T, iv *Intervention, fr *FakeRunner, in Inputs) {
	t.Helper()
	for n := iv.Next(); n != nil; n = iv.Next() {
		if err := iv.Run(context.Background(), n.ID, allTools(), fr, in); err != nil {
			t.Fatalf("%s : %v", n.ID, err)
		}
	}
}

func TestAllScenarios(t *testing.T) {
	for _, s := range All() {
		t.Run(s.ID, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "intervention")
			iv, err := New(dir, s.ID, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			iv.Technician, iv.User, iv.Ticket = "Maxime", "Jean Dupont", "T-1"
			fr := &FakeRunner{}
			runAll(t, iv, fr, Inputs{Passphrase: "une phrase longue", Confirm: true, Host: "PC"})
			re, err := Load(dir)
			if err != nil {
				t.Fatal(err)
			}
			for _, st := range re.Steps {
				if st.Status != Done {
					t.Errorf("%s : %s", st.ID, st.Status)
				}
			}
			for _, c := range fr.Calls {
				if strings.Contains(strings.Join(c.Args, " "), "phrase longue") {
					t.Fatal("phrase de passe sur la ligne de commande")
				}
			}
		})
	}
}

func TestArgsAndGuards(t *testing.T) {
	dir := t.TempDir()
	iv, _ := New(dir, "poste_lent", time.Now())
	fr := &FakeRunner{}
	in := Inputs{Host: "PC"}
	if err := iv.Run(context.Background(), "propositions", allTools(), fr, in); err == nil {
		t.Fatal("propositions sans diagnostic acceptées")
	}
	if err := iv.Run(context.Background(), "diagnostic", allTools(), fr, in); err != nil {
		t.Fatal(err)
	}
	if err := iv.Run(context.Background(), "propositions", allTools(), fr, in); err != nil {
		t.Fatal(err)
	}
	last := fr.Calls[len(fr.Calls)-1]
	if got := strings.Join(last.Args, " "); !strings.Contains(got, "--select cache.wu,profiles.repair_bak:*") {
		t.Fatal(got)
	}
	if err := iv.Run(context.Background(), "nettoyage", allTools(), fr, in); !errors.Is(err, ErrNeedConfirm) {
		t.Fatal("exécution Purge sans confirmation", err)
	}
	in.Confirm, in.AllowNoRP = true, true
	if err := iv.Run(context.Background(), "nettoyage", allTools(), fr, in); err != nil {
		t.Fatal(err)
	}
	apply := fr.Calls[len(fr.Calls)-1]
	if !apply.Elevated || !strings.Contains(strings.Join(apply.Args, " "), "--no-restore-point") || !strings.HasSuffix(apply.Args[2], "plan.json") {
		t.Fatalf("%+v", apply)
	}
	if err := iv.Run(context.Background(), "comparaison", allTools(), fr, in); err == nil {
		t.Fatal("comparaison avec un seul diagnostic acceptée")
	}
	// Outil absent.
	iv2, _ := New(t.TempDir(), "recyclage", time.Now())
	if err := iv2.Run(context.Background(), "plan", nil, fr, in); err == nil {
		t.Fatal("outil absent accepté")
	}
	// Échec d'un outil : étape en échec, reprenable.
	fr.Fail = "purge.plan"
	if err := iv2.Run(context.Background(), "plan", allTools(), fr, in); err == nil || iv2.Step("plan").Status != Failed || iv2.Next().ID != "plan" {
		t.Fatal("échec non enregistré")
	}
	// Restauration Baluchon sans archive.
	iv3, _ := New(t.TempDir(), "reinstallation", time.Now())
	if err := iv3.Run(context.Background(), "restauration", allTools(), fr, Inputs{Passphrase: "une phrase longue", Confirm: true}); err == nil {
		t.Fatal("restauration sans archive acceptée")
	}
	if _, err := New(dir, "poste_lent", time.Now()); err == nil {
		t.Fatal("intervention écrasée")
	}
	if _, err := New(t.TempDir(), "inconnu", time.Now()); err == nil {
		t.Fatal("scénario inconnu accepté")
	}
}

// extraJSON range des données d'outil dans « extra.data » (result.json v2).
func extraJSON(v any) json.RawMessage {
	d, _ := json.Marshal(v)
	b, _ := json.Marshal(cli.Extra{Data: d})
	return b
}
