package main

import (
	"fmt"
	"strings"

	"github.com/maxb1906/etabli/purge/internal/actions"
	"github.com/maxb1906/socle/v2/cli"
	report "github.com/maxb1906/socle/v2/cli/page"
	safety "github.com/maxb1906/socle/v2/safety/filet"
)

func tr(lang, fr, en string) string {
	if lang == "en" || lang == "nl" || lang == "de" { // néerlandais et allemand : repli sur l'anglais
		return en
	}
	return fr
}

var riskClass = map[cli.Risk]string{cli.RiskLow: "info", cli.RiskMedium: "warn", cli.RiskHigh: "fail"}

// planReport construit le rapport de simulation et, après exécution, le
// rapport avant/après.
func planReport(lang string, p *safety.Plan, rep *actions.Report) *report.Document {
	l := func(fr, en string) string { return tr(lang, fr, en) }
	doc := &report.Document{Title: l("Plan de nettoyage (simulation)", "Clean-up plan (simulation)")}
	if rep != nil {
		doc.Title = l("Rapport de nettoyage", "Clean-up report")
		var rows [][]string
		var cls []string
		for _, r := range rep.Results {
			st := map[string][2]string{actions.Done: {"Fait", "Done"}, actions.Failed: {"Échec", "Failed"}, actions.Skipped: {"Ignoré", "Skipped"}}[r.Status]
			rows = append(rows, []string{tr(lang, st[0], st[1]), r.Title.In(lang), safety.HumanSize(r.Freed), r.Detail + " " + r.Error})
			cls = append(cls, map[string]string{actions.Done: "ok", actions.Failed: "fail", actions.Skipped: "warn"}[r.Status])
		}
		rp := l("non requis", "not required")
		switch {
		case rep.RestorePoint.Created:
			rp = l("créé", "created")
		case !rep.RestorePoint.Existing.IsZero():
			rp = l("point récent réutilisé", "recent point reused") + " (" + rep.RestorePoint.Existing.Local().Format("02/01/2006 15:04") + ")"
		case rep.RestorePoint.Disabled:
			rp = l("impossible : protection système désactivée (poursuite acceptée)", "impossible: system protection disabled (continuation accepted)")
		case rep.RestorePoint.Error != "":
			rp = l("impossible", "impossible") + " : " + rep.RestorePoint.Error
		}
		doc.Sections = append(doc.Sections, report.Section{ID: "avant-apres", Title: l("Avant / après", "Before / after"), Blocks: []report.Block{
			report.KVBlock(
				l("Espace libre avant", "Free space before"), safety.HumanSize(int64(rep.FreeBefore)),
				l("Espace libre après", "Free space after"), safety.HumanSize(int64(rep.FreeAfter)),
				l("Espace récupéré (déclaré)", "Space recovered (reported)"), safety.HumanSize(rep.Freed()),
				l("Point de restauration", "Restore point"), rp,
				l("Redémarrage requis", "Reboot required"), map[bool]string{true: l("Oui", "Yes"), false: l("Non", "No")}[rep.Reboot]),
			report.TableBlock([]string{l("Statut", "Status"), l("Action", "Action"), l("Récupéré", "Recovered"), l("Détail", "Detail")}, rows, cls...),
		}})
		var jr [][]string
		for _, e := range rep.Journal {
			undo := l("non", "no")
			if e.Reversible {
				undo = "purge undo " + e.ID
			}
			jr = append(jr, []string{e.ID, e.Time.Local().Format("15:04:05"), e.Action, e.Target, e.Status, e.Detail + " " + e.Error, undo})
		}
		doc.Sections = append(doc.Sections, report.Section{ID: "journal", Title: l("Journal", "Log"), Blocks: []report.Block{
			report.TableBlock([]string{"ID", l("Heure", "Time"), l("Action", "Action"), l("Cible", "Target"), l("Statut", "Status"), l("Détail", "Detail"), l("Annulation", "Undo")}, jr),
		}})
	}
	byCat := map[string][]safety.Action{}
	var cats []string
	for _, a := range p.Actions {
		if _, ok := byCat[a.Category]; !ok {
			cats = append(cats, a.Category)
		}
		byCat[a.Category] = append(byCat[a.Category], a)
	}
	catTitle := map[string][2]string{"profils": {"Profils utilisateur", "User profiles"}, "residus": {"Résidus de désinstallation", "Uninstall leftovers"}, "caches": {"Caches système", "System caches"}}
	for _, cat := range cats {
		var rows [][]string
		var cls []string
		for _, a := range byCat[cat] {
			var steps []string
			for _, s := range a.Steps {
				st := s.Kind + " " + s.Target
				if d := s.Detail.In(lang); d != "" {
					st += " (" + d + ")"
				}
				steps = append(steps, st)
			}
			for _, w := range a.Warnings {
				steps = append(steps, "⚠ "+w.In(lang))
			}
			mark := ""
			if a.Selected {
				mark = "✔"
			}
			rev := l("oui", "yes")
			if !a.Reversible {
				rev = l("non", "no")
			}
			if a.Reboot {
				rev += l(", redémarrage", ", reboot")
			}
			rows = append(rows, []string{mark, a.Title.In(lang), tr(lang, riskLabel[a.Risk][0], riskLabel[a.Risk][1]), safety.HumanSize(a.Size), rev, strings.Join(steps, " ; ")})
			cls = append(cls, riskClass[a.Risk])
		}
		ct := catTitle[cat]
		doc.Sections = append(doc.Sections, report.Section{ID: cat, Title: fmt.Sprintf("%s (%d)", tr(lang, ct[0], ct[1]), len(rows)), Blocks: []report.Block{
			report.TableBlock([]string{"", l("Action", "Action"), l("Risque", "Risk"), l("Taille", "Size"), l("Réversible", "Reversible"), l("Étapes", "Steps")}, rows, cls...),
		}})
	}
	if rep == nil {
		doc.Sections = append(doc.Sections, report.Section{ID: "suite", Title: l("Exécuter", "Execute"), Blocks: []report.Block{
			report.NoteBlock("warn", l("Simulation : rien n'a été modifié. Pour exécuter les actions cochées : purge apply --plan plan.json --apply (ou bouton « Exécuter » de l'interface, après confirmation).",
				"Simulation: nothing was changed. To execute the selected actions: purge apply --plan plan.json --apply (or the \"Execute\" button of the interface, after confirmation).")),
		}})
	}
	return doc
}

var riskLabel = map[cli.Risk][2]string{cli.RiskNone: {"aucun", "none"}, cli.RiskLow: {"faible", "low"}, cli.RiskMedium: {"moyen", "medium"}, cli.RiskHigh: {"élevé", "high"}}
