package fix

import (
	"testing"

	"github.com/maxb1906/etabli/equerre/internal/engine"
	"github.com/maxb1906/socle/v2/winutil"
)

func ko(nom string, p map[string]any) engine.CheckResult {
	return engine.CheckResult{Cle: nom, Nom: nom, Statut: engine.Fail, Resultat: engine.KO, Params: p}
}

func TestFor(t *testing.T) {
	f := NewFake()
	f.Reg.Set(winutil.HKLM, `SOFTWARE\A`, winutil.SZ("Mode", "x"))
	f.Reg.Set(winutil.HKLM, `SOFTWARE\A`, winutil.Value{Name: "Bin", Type: winutil.RegBinary, Bin: []byte{1}})
	cases := []struct {
		p      map[string]any
		manual bool
		typ    winutil.ValueType
	}{
		{map[string]any{"cle": `HKLM\SOFTWARE\A`, "valeur": "Mode", "attendu": "y"}, false, winutil.RegSZ},
		{map[string]any{"cle": `HKLM\SOFTWARE\A`, "valeur": "Neuf", "attendu": "0x10"}, false, winutil.RegDWORD},
		{map[string]any{"cle": `HKLM\SOFTWARE\A`, "valeur": "Bin", "attendu": "1"}, true, 0},
		{map[string]any{"cle": `HKLM\SOFTWARE\A`, "valeur": "Mode", "operateur": "existe"}, true, 0},
		{map[string]any{"cle": `HKLM\SOFTWARE\A`, "valeur": "Mode", "attendu": "abc", "operateur": "min"}, true, 0},
	}
	for i, c := range cases {
		fx := For(f, ko("perso.registre", c.p))
		if (fx.Manual != "") != c.manual || (!c.manual && fx.Changes[0].Value.Type != c.typ) {
			t.Errorf("%d : %+v", i, fx)
		}
	}
	if fx := For(f, ko("perso.service", map[string]any{"service": "Absent"})); fx.Manual == "" {
		t.Error("service absent")
	}
	f.Services["S"] = Svc{StartType: "disabled"}
	if fx := For(f, ko("perso.service", map[string]any{"service": "S", "etat": "running"})); fx.Manual == "" {
		t.Error("profil incohérent")
	}
	f.Services["WinDefend"] = Svc{StartType: "auto", Running: true}
	if fx := For(f, ko("agents.service", map[string]any{"agent": "defender"})); fx.Manual == "" {
		t.Error("agent démarré : écart de version")
	}
	if fx := For(f, ko("securite.parefeu", map[string]any{"profils": []any{"bizarre"}})); fx.Manual == "" {
		t.Error("profil inconnu")
	}
	if fx := For(f, ko("securite.bitlocker", nil)); fx.Manual == "" {
		t.Error("hors catalogue")
	}
	if Failed(engine.CheckResult{Statut: engine.Fail, Resultat: engine.Errored}) {
		t.Error("erreur de sonde traitée comme écart")
	}
}
