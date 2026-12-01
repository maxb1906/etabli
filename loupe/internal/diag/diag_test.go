package diag

import (
	"strings"
	"testing"
	"time"

	"github.com/maxb1906/etabli/loupe/internal/collect"
	"github.com/maxb1906/socle/v2/suite"
)

func sample() *collect.Diagnosis {
	return &collect.Diagnosis{
		PeriodeJours: 90,
		Boot: collect.Boot{Dernier: &collect.BootRun{TotalMs: 95000, Date: time.Now()}, MoyenneMs: 80000,
			Historique:   []collect.BootRun{{Date: time.Now().Add(-48 * time.Hour), TotalMs: 70000}, {Date: time.Now(), TotalMs: 95000}},
			Degradations: []collect.Degradation{{Type: "service", Nom: "Spooler", DegradationMs: 8000, Occurrences: 2}}},
		BSOD: collect.BSOD{Total30j: 2, Groupes: []collect.Group{{Nom: "netwtw10.sys", Code: "0x000000D1", CodeNom: "DRIVER_IRQL_NOT_LESS_OR_EQUAL", Occurrences: 2}},
			Plantages: []collect.Crash{{Date: time.Now(), Code: "0x000000D1", Source: "1001"}}},
		Fiabilite: collect.Reliability{Disponible: true},
		Conso:     collect.Procs{Echantillon: &collect.Sampling{Minutes: 1, TopCPU: []collect.ProcStat{{Nom: "x.exe", CPUMoyen: 30}}}, Fuites: []collect.Leak{{Nom: "y.exe", CroissanceMo: 80}}},
		Energie:   collect.Power{Batteries: []collect.Battery{{Nom: "B", SantePct: 50}}, MinuteursReveil: "Timer"},
		Conclusions: []suite.Finding{
			{ID: "bsod.driver.recurrent:netwtw10.sys", Severity: suite.SevCritical, Title: suite.T3("BSOD pilote", "Stuurprogramma BSOD", "BSOD driver")},
			{ID: "boot.lent", Severity: suite.SevMedium, Title: suite.T3("Lent", "Traag", "Slow")},
		},
	}
}

func TestOutcomeAndReport(t *testing.T) {
	d := sample()
	if Status(d) != suite.StatusFail {
		t.Fatal(Status(d))
	}
	o := Outcome(d, "fr")
	if len(o.Summary) < 3 || !strings.Contains(o.Summary[0].FR, "95.0 s") {
		t.Fatal(o.Summary)
	}
	html, err := o.Report.HTML()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Démarrage et arrêt", "Spooler", "netwtw10.sys", "DRIVER_IRQL_NOT_LESS_OR_EQUAL", "y.exe", "polyline", "Fiabilité"} {
		if !strings.Contains(string(html), want) {
			t.Errorf("rapport sans %q", want)
		}
	}
	d.Conclusions = nil
	if Status(d) != suite.StatusOK || !strings.Contains(Summary(d)[2].EN, "No notable") {
		t.Fatal("aucune conclusion")
	}
}

func TestCompare(t *testing.T) {
	a := sample()
	b := sample()
	b.Boot.Dernier = &collect.BootRun{TotalMs: 40000}
	b.Conclusions = []suite.Finding{b.Conclusions[1], {ID: "new", Severity: suite.SevLow, Title: suite.T3("n", "n", "n")}}
	c := Compare(a, b, time.Now().Add(-time.Hour), time.Now())
	if len(c.Resolues) != 1 || len(c.Persistantes) != 1 || len(c.Nouvelles) != 1 || c.BootApresMs != 40000 {
		t.Fatalf("%+v", c)
	}
	o := CompareOutcome(c, "en")
	if o.Status != suite.StatusWarn || !strings.Contains(o.Summary[1].EN, "95.0 s → 40.0 s") {
		t.Fatal(o.Status, o.Summary)
	}
	if _, err := o.Report.HTML(); err != nil {
		t.Fatal(err)
	}
}
