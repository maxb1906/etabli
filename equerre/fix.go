package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/maxb1906/etabli/equerre/internal/fix"
	"github.com/maxb1906/socle/v2/cli"
	"github.com/maxb1906/socle/v2/cli/page"
	"github.com/maxb1906/socle/v2/safety"
	"github.com/maxb1906/socle/v2/safety/filet"
	"github.com/maxb1906/socle/v2/suite"
)

// Points d'injection pour les tests.
var (
	fixSystem    = fix.Real
	restorePoint = filet.CreateRestorePoint
)

const fixState = "etat-avant.json"

func confirmApply(c *cli.Context) safety.Confirmer {
	return safety.ConfirmFunc(func(context.Context, safety.Summary) (bool, error) { return c.Apply(), nil })
}

func runFix(c *cli.Context) (*cli.Outcome, error) {
	from := c.Opts.String("from")
	if from == "" {
		return nil, errors.New("--from <result.json> requis")
	}
	d, err := readData(from)
	if err != nil {
		return nil, err
	}
	if res, _, err := cli.ReadResult(from); err == nil && res.Host.Name != "" && !strings.EqualFold(res.Host.Name, c.Host.Name) {
		return nil, fmt.Errorf("le résultat concerne %s, pas ce poste (%s)", res.Host.Name, c.Host.Name)
	}
	only := map[string]bool{}
	for _, s := range strings.Split(c.Opts.String("only"), ",") {
		if s = strings.TrimSpace(s); s != "" {
			only[s] = true
		}
	}
	s := fixSystem()
	var fixes, todo []fix.Fix
	for _, r := range d.Controles {
		if !fix.Failed(r) || (len(only) > 0 && !only[r.Cle] && !only[r.ID]) {
			continue
		}
		f := fix.For(s, r)
		fixes = append(fixes, f)
		if f.Manual == "" {
			todo = append(todo, f)
		}
	}
	oc := &cli.Outcome{Profile: "fix"}
	for _, f := range fixes {
		if f.Manual != "" {
			oc.Findings = append(oc.Findings, suite.Finding{ID: "manuel." + f.Check, Severity: suite.SevLow,
				Title: suite.T3(f.Check+" : "+f.Manual, f.Check+": handmatig ("+f.Manual+")", f.Check+": manual ("+f.Manual+")")})
		}
	}
	if len(todo) == 0 {
		oc.Summary = []suite.Text{suite.T3("Aucune correction automatique à appliquer.", "Geen automatische correctie toe te passen.", "No automatic fix to apply.")}
		oc.Report = fixDoc(fixes, nil, c.Lang)
		return oc, nil
	}
	if c.Apply() {
		if rp := restorePoint("Equerre correction"); !rp.OK() && !c.Opts.Bool("no-restore-point") {
			oc.Status = suite.StatusRefused
			oc.Findings = append(oc.Findings, suite.Finding{ID: "restorepoint.failed", Severity: suite.SevHigh,
				Title: suite.T3("Point de restauration impossible ("+rp.Error+") : rien n'a été modifié.", "Herstelpunt onmogelijk ("+rp.Error+"): niets gewijzigd.", "Restore point failed ("+rp.Error+"): nothing was changed.")})
			oc.Report = fixDoc(fixes, nil, c.Lang)
			return oc, nil
		}
		var keys []filet.KeyRef
		seenKey := map[string]bool{}
		for _, f := range todo {
			for _, ch := range f.Changes {
				k := filet.KeyRef{Root: ch.Root, Path: ch.Path}
				// Clés absentes : rien à sauvegarder (l'annulation retire la valeur créée).
				if strings.HasPrefix(ch.Kind, "reg-") && s.Registry().Exists(ch.Root, ch.Path) && !seenKey[k.String()] {
					seenKey[k.String()] = true
					keys = append(keys, k)
				}
			}
		}
		if len(keys) > 0 {
			if b, err := filet.ExportRegKeys(s.Registry(), keys...); err == nil {
				if p, err := c.Out.Artefact("avant.reg"); err == nil {
					os.WriteFile(p, b, 0o600)
				}
			}
		}
	}
	var applied []fix.Applied
	status := map[string]string{}
	plan := safety.New("equerre", "Correction des écarts")
	plan.StopOnError = false
	for _, f := range todo {
		f := f
		var priors []fix.Prior
		var desc []string
		for _, ch := range f.Changes {
			desc = append(desc, ch.Describe())
		}
		plan.Add(safety.Action{ID: f.Check, Description: f.Title.In(c.Lang), Target: strings.Join(desc, " ; "), NeedsAdmin: true,
			Backup: func(context.Context) ([]string, error) {
				priors = priors[:0]
				for _, ch := range f.Changes {
					p, err := fix.Snapshot(s, ch)
					if err != nil {
						return nil, err
					}
					priors = append(priors, p)
				}
				return []string{filepath.Join("artefacts", fixState)}, nil
			},
			Run: func(context.Context) error {
				for i, ch := range f.Changes {
					if err := fix.Apply(s, ch, priors[i]); err != nil {
						for j := i - 1; j >= 0; j-- {
							fix.Revert(s, fix.Applied{Change: f.Changes[j], Prior: priors[j]})
						}
						status[f.Check] = "échec : " + err.Error()
						return err
					}
				}
				for i, ch := range f.Changes {
					applied = append(applied, fix.Applied{Check: f.Check, Change: ch, Prior: priors[i]})
				}
				status[f.Check] = "appliqué"
				p, err := c.Out.Artefact(fixState)
				if err != nil {
					return err
				}
				b, _ := json.MarshalIndent(applied, "", "  ")
				return os.WriteFile(p, b, 0o600)
			}})
	}
	if len(oc.Findings) > 0 {
		oc.Status = suite.StatusWarn // corrections manuelles restantes
	}
	res, runErr := safety.Execute(c, plan, confirmApply(c), nil)
	oc.Journal = res.Entries
	oc.Data = map[string]any{"fixes": fixes, "status": status}
	oc.Report = fixDoc(fixes, status, c.Lang)
	if errors.Is(runErr, safety.ErrRefused) {
		oc.Text = res.Summary.Text()
		oc.Summary = []suite.Text{suite.T3(fmt.Sprintf("Simulation : %d correction(s) seraient appliquées (relancer avec --apply).", len(todo)),
			fmt.Sprintf("Simulatie: %d correctie(s) zouden worden toegepast (opnieuw met --apply).", len(todo)),
			fmt.Sprintf("Simulation: %d fix(es) would be applied (run again with --apply).", len(todo)))}
		return oc, nil
	}
	for id, st := range status {
		if strings.HasPrefix(st, "échec") {
			oc.Findings = append(oc.Findings, suite.Finding{ID: "echec." + id, Severity: suite.SevHigh, Title: suite.T3(id+" : "+st, id+": mislukt", id+": failed")})
		}
	}
	if res.Failed > 0 {
		oc.Status = suite.StatusFail
	}
	oc.Summary = []suite.Text{suite.T3(
		fmt.Sprintf("%d correction(s) appliquée(s), %d échec(s). Le PV ne change qu'après relance : equerre check --retry %s. Annulation : equerre undo <ce dossier> --apply.", res.Done, res.Failed, from),
		fmt.Sprintf("%d correctie(s) toegepast, %d mislukt. Het rapport verandert pas na: equerre check --retry %s.", res.Done, res.Failed, from),
		fmt.Sprintf("%d fix(es) applied, %d failed. The report only changes after: equerre check --retry %s. Undo: equerre undo <this folder> --apply.", res.Done, res.Failed, from))}
	return oc, nil
}

func runUndo(c *cli.Context) (*cli.Outcome, error) {
	if len(c.Opts.Args) != 1 {
		return nil, errors.New("dossier d'une exécution « equerre fix » attendu")
	}
	b, err := os.ReadFile(filepath.Join(c.Opts.Args[0], "artefacts", fixState))
	if err != nil {
		return nil, fmt.Errorf("état antérieur introuvable : %w", err)
	}
	var applied []fix.Applied
	if err := json.Unmarshal(b, &applied); err != nil {
		return nil, err
	}
	s := fixSystem()
	plan := safety.New("equerre", "Annulation des corrections")
	plan.StopOnError = false
	for i := len(applied) - 1; i >= 0; i-- {
		a := applied[i]
		plan.Add(safety.Action{ID: "undo." + a.Check, Description: "Rétablir : " + a.Change.Describe(), Target: a.Check, NeedsAdmin: true,
			Run: func(context.Context) error { return fix.Revert(s, a) }})
	}
	res, runErr := safety.Execute(c, plan, confirmApply(c), nil)
	oc := &cli.Outcome{Profile: "undo", Journal: res.Entries, Text: res.Summary.Text()}
	if errors.Is(runErr, safety.ErrRefused) {
		oc.Summary = []suite.Text{suite.T3(fmt.Sprintf("Simulation : %d réglage(s) seraient rétablis.", len(applied)), fmt.Sprintf("Simulatie: %d instelling(en) zouden worden hersteld.", len(applied)), fmt.Sprintf("Simulation: %d setting(s) would be restored.", len(applied)))}
		return oc, nil
	}
	if res.Failed > 0 {
		oc.Status = suite.StatusFail
	}
	oc.Summary = []suite.Text{suite.T3(fmt.Sprintf("%d réglage(s) rétabli(s), %d échec(s).", res.Done, res.Failed), fmt.Sprintf("%d hersteld, %d mislukt.", res.Done, res.Failed), fmt.Sprintf("%d restored, %d failed.", res.Done, res.Failed))}
	return oc, nil
}

func fixDoc(fixes []fix.Fix, status map[string]string, lang string) *page.Document {
	var rows [][]string
	for _, f := range fixes {
		var ch []string
		for _, c := range f.Changes {
			ch = append(ch, c.Describe())
		}
		st := f.Manual
		if st == "" {
			st = "automatique"
			if s, ok := status[f.Check]; ok {
				st = s
			}
		}
		rows = append(rows, []string{f.Check, f.Title.In(lang), strings.Join(ch, " ; "), f.Warning.In(lang), st})
	}
	return &page.Document{Title: "Correction des écarts", Sections: []page.Section{{ID: "corrections", Title: "Corrections", Blocks: []page.Block{
		{Table: &page.Table{Headers: []string{"Contrôle", "Titre", "Changements", "Attention", "État"}, Rows: rows}}}}}}
}
