package diag

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/maxb1906/etabli/loupe/internal/collect"
	"github.com/maxb1906/etabli/loupe/internal/minidump"
	"github.com/maxb1906/socle/v2/cli"
	report "github.com/maxb1906/socle/v2/cli/page"
	"github.com/maxb1906/socle/v2/suite"
)

func lookup(code string) (minidump.BugCheck, bool) {
	n, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(code), "0x"), 16, 32)
	if err != nil {
		return minidump.BugCheck{}, false
	}
	return minidump.Lookup(uint32(n))
}

// Comparison compare deux diagnostics (avant / après intervention).
type Comparison struct {
	Avant        time.Time       `json:"avant"`
	Apres        time.Time       `json:"apres"`
	BootAvantMs  int64           `json:"boot_avant_ms"`
	BootApresMs  int64           `json:"boot_apres_ms"`
	BSODAvant    int             `json:"bsod_avant_30j"`
	BSODApres    int             `json:"bsod_apres_30j"`
	Resolues     []suite.Finding `json:"resolues"`
	Nouvelles    []suite.Finding `json:"nouvelles"`
	Persistantes []suite.Finding `json:"persistantes"`
}

func lastBoot(d *collect.Diagnosis) int64 {
	if d.Boot.Dernier != nil {
		return d.Boot.Dernier.TotalMs
	}
	return 0
}

// Compare calcule les conclusions résolues, nouvelles et persistantes.
func Compare(before, after *collect.Diagnosis, tBefore, tAfter time.Time) Comparison {
	c := Comparison{Avant: tBefore, Apres: tAfter, BootAvantMs: lastBoot(before), BootApresMs: lastBoot(after),
		BSODAvant: before.BSOD.Total30j, BSODApres: after.BSOD.Total30j,
		Resolues: []suite.Finding{}, Nouvelles: []suite.Finding{}, Persistantes: []suite.Finding{}}
	in := func(list []suite.Finding, id string) bool {
		for _, f := range list {
			if f.ID == id {
				return true
			}
		}
		return false
	}
	for _, f := range before.Conclusions {
		if in(after.Conclusions, f.ID) {
			c.Persistantes = append(c.Persistantes, f)
		} else {
			c.Resolues = append(c.Resolues, f)
		}
	}
	for _, f := range after.Conclusions {
		if !in(before.Conclusions, f.ID) {
			c.Nouvelles = append(c.Nouvelles, f)
		}
	}
	return c
}

// CompareOutcome construit le résultat de « loupe compare ».
func CompareOutcome(c Comparison, lang string) *cli.Outcome {
	t := tr{lang}
	st := suite.StatusOK
	var findings []suite.Finding
	for _, f := range append(append([]suite.Finding{}, c.Nouvelles...), c.Persistantes...) {
		findings = append(findings, f)
		if f.Severity.Rank() <= suite.SevMedium.Rank() {
			st = cli.Worst(st, suite.StatusWarn)
		}
		if f.Severity == suite.SevCritical {
			st = suite.StatusFail
		}
	}
	sum := []suite.Text{
		suite.T3(fmt.Sprintf("%d conclusion(s) résolue(s), %d persistante(s), %d nouvelle(s)", len(c.Resolues), len(c.Persistantes), len(c.Nouvelles)), fmt.Sprintf("%d conclusie(s) opgelost, %d blijvend, %d nieuw", len(c.Resolues), len(c.Persistantes), len(c.Nouvelles)), fmt.Sprintf("%d conclusion(s) resolved, %d persisting, %d new", len(c.Resolues), len(c.Persistantes), len(c.Nouvelles))),
	}
	if c.BootAvantMs > 0 && c.BootApresMs > 0 {
		sum = append(sum, suite.T3(fmt.Sprintf("Démarrage : %s → %s", sec(c.BootAvantMs), sec(c.BootApresMs)), fmt.Sprintf("Opstarten: %s → %s", sec(c.BootAvantMs), sec(c.BootApresMs)), fmt.Sprintf("Boot: %s → %s", sec(c.BootAvantMs), sec(c.BootApresMs))))
	}
	doc := &report.Document{Title: t.s("Comparaison avant / après", "Before / after comparison"), Findings: []suite.Finding{}}
	doc.Sections = []report.Section{
		{ID: "chiffres", Title: t.s("Chiffres clés", "Key figures"), Blocks: []report.Block{report.TableBlock(
			[]string{"", t.s("Avant", "Before"), t.s("Après", "After")},
			[][]string{
				{"Date", date(c.Avant), date(c.Apres)},
				{t.s("Dernier démarrage", "Last boot"), sec(c.BootAvantMs), sec(c.BootApresMs)},
				{t.s("Écrans bleus (30 j)", "Blue screens (30 d)"), fmt.Sprint(c.BSODAvant), fmt.Sprint(c.BSODApres)},
			})}},
		{ID: "resolues", Title: t.s("Résolues", "Resolved"), Blocks: []report.Block{report.FindingsBlock(c.Resolues), emptyNote(t, len(c.Resolues))}},
		{ID: "persistantes", Title: t.s("Persistantes", "Persisting"), Blocks: []report.Block{report.FindingsBlock(c.Persistantes), emptyNote(t, len(c.Persistantes))}},
		{ID: "nouvelles", Title: t.s("Nouvelles", "New"), Blocks: []report.Block{report.FindingsBlock(c.Nouvelles), emptyNote(t, len(c.Nouvelles))}},
	}
	return &cli.Outcome{Status: st, Summary: sum, Findings: findings, Data: c, Report: doc}
}

func emptyNote(t tr, n int) report.Block {
	if n > 0 {
		return report.Block{}
	}
	return report.NoteBlock("info", t.s("Aucune.", "None."))
}
