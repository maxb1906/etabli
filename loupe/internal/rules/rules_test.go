package rules

import (
	"testing"
)

func TestBuiltinValid(t *testing.T) {
	if len(Builtin()) < 20 {
		t.Fatal("règles manquantes")
	}
}

func TestEvaluate(t *testing.T) {
	rs, err := Load([]byte(`
- id: svc
  si: "boot.degradations[type=service].degradation_ms > 5000"
  gravite: haute
  titre: {fr: "Service {nom} : {degradation_s} s", en: "Service {nom}: {degradation_s} s"}
  pistes: {fr: ["a", "b"], en: ["a"]}
  renvoi: purge:x
- id: count
  si: "count(boot.degradations) >= 2"
  gravite: info
  titre: {fr: "{n} éléments", en: "{n} items"}
- id: bool
  si: "lecteurs[joignable=false,chemin!=].nom != \"\""
  gravite: moyenne
  titre: {fr: "{nom}", en: "{nom}"}
- id: scal
  si: "uptime >= 1.5"
  gravite: basse
  titre: {fr: "{valeur} j", en: "{valeur} d"}
`))
	if err != nil {
		t.Fatal(err)
	}
	data := map[string]any{
		"boot": map[string]any{"degradations": []any{
			map[string]any{"type": "service", "nom": "Spooler", "degradation_ms": 8250.0},
			map[string]any{"type": "service", "nom": "Fast", "degradation_ms": 100.0},
			map[string]any{"type": "pilote", "nom": "x.sys", "degradation_ms": 9000.0},
		}},
		"lecteurs": []any{map[string]any{"nom": "S:", "joignable": false, "chemin": `\\a\b`}, map[string]any{"nom": "T:", "joignable": false}, map[string]any{"nom": "P:", "joignable": true, "chemin": "x"}},
		"uptime":   2.5,
	}
	fs := Evaluate(rs, data)
	if len(fs) != 4 {
		t.Fatalf("%d : %+v", len(fs), fs)
	}
	if fs[0].ID != "svc:Spooler" || fs[0].Title.FR != "Service Spooler : 8.3 s" || fs[0].Hint.FR != "a\nb" || fs[0].Link != "purge:x" {
		t.Fatalf("%+v", fs[0])
	}
	byID := map[string]string{}
	for _, f := range fs {
		byID[f.ID] = f.Title.FR
	}
	if byID["count"] != "3 éléments" || byID["bool:S:"] != "S:" || byID["scal"] != "2.5 j" {
		t.Fatal(byID)
	}
}

func TestLoadErrors(t *testing.T) {
	bad := []string{
		`- {id: a, si: "x >", gravite: haute, titre: {fr: a, en: a}}`,
		`- {id: a, si: "x > 1", gravite: enorme, titre: {fr: a, en: a}}`,
		`- {id: a, si: "x > 1", gravite: haute, titre: {fr: a}}`,
		`- {id: a, si: "x[y > 1", gravite: haute, titre: {fr: a, en: a}}`,
		"- {id: a, si: \"x > 1\", gravite: haute, titre: {fr: a, en: a}}\n- {id: a, si: \"x > 1\", gravite: haute, titre: {fr: a, en: a}}",
	}
	for _, b := range bad {
		if _, err := Load([]byte(b)); err == nil {
			t.Errorf("accepté : %s", b)
		}
	}
}
