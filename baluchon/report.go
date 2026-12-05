package main

import (
	"fmt"
	"strings"

	"github.com/maxb1906/etabli/baluchon/internal/items"
	report "github.com/maxb1906/socle/v2/cli/page"
	safety "github.com/maxb1906/socle/v2/safety/filet"
)

func tr(lang, fr, en string) string {
	if lang == "en" || lang == "nl" || lang == "de" { // néerlandais et allemand : repli sur l'anglais
		return en
	}
	return fr
}

func detectReport(lang string, d DetectData) *report.Document {
	l := func(fr, en string) string { return tr(lang, fr, en) }
	doc := &report.Document{Title: l("Détection avant capture", "Pre-capture detection"), Subtitle: d.User.Name + " — " + d.User.Profile}
	var rows [][]string
	var cls []string
	for _, x := range d.Detections {
		def := ""
		if x.Default && x.Available {
			def = "✔"
		}
		var notes []string
		for _, n := range x.Notes {
			notes = append(notes, n.In(lang))
		}
		if len(x.Running) > 0 {
			notes = append(notes, l("ouvert : ", "open: ")+strings.Join(x.Running, ", "))
		}
		rows = append(rows, []string{def, x.Title.In(lang), fmt.Sprint(x.Count), safety.HumanSize(x.Size), strings.Join(x.Details, " ; "), strings.Join(notes, " ; ")})
		cls = append(cls, map[bool]string{true: "", false: "skip"}[x.Available])
	}
	doc.Sections = []report.Section{{ID: "categories", Title: l("Catégories", "Categories"), Blocks: []report.Block{
		report.TableBlock([]string{"", l("Catégorie", "Category"), l("Éléments", "Items"), l("Taille", "Size"), l("Détail", "Detail"), l("Remarques", "Notes")}, rows, cls...),
	}}}
	return doc
}

func captureReport(lang string, res *items.CaptureResult) *report.Document {
	l := func(fr, en string) string { return tr(lang, fr, en) }
	doc := &report.Document{Title: l("Rapport de capture", "Capture report"), Subtitle: res.Summary.User + " — " + res.Summary.Host}
	var rows [][]string
	for _, it := range res.Items {
		rows = append(rows, []string{it.ID, fmt.Sprint(it.Count), safety.HumanSize(it.Size), fmt.Sprint(len(it.Skipped))})
	}
	escrow := l("non", "no")
	if res.Summary.Escrow != "" {
		escrow = l("oui (", "yes (") + res.Summary.EscrowKey + ")"
	}
	doc.Sections = append(doc.Sections, report.Section{ID: "archive", Title: l("Archive", "Archive"), Blocks: []report.Block{
		report.KVBlock(l("Fichier", "File"), res.Archive, l("Morceaux", "Parts"), strings.Join(res.Parts, ", "),
			l("Contenu", "Content"), fmt.Sprintf("%d %s, %s", res.Summary.Files, l("fichiers", "files"), safety.HumanSize(res.Summary.TotalSize)),
			l("Chiffrement", "Encryption"), "age (scrypt)", l("Séquestre d'équipe", "Team escrow"), escrow,
			l("Cliché VSS", "VSS snapshot"), map[bool]string{true: l("oui", "yes"), false: l("non", "no")}[res.Shadow]),
		report.TableBlock([]string{l("Catégorie", "Category"), l("Éléments", "Items"), l("Taille", "Size"), l("Ignorés", "Skipped")}, rows),
	}})
	var skipped []string
	for _, it := range res.Items {
		for _, s := range it.Skipped {
			skipped = append(skipped, it.ID+" : "+s)
		}
	}
	for _, n := range res.Notes {
		skipped = append(skipped, n.In(lang))
	}
	if len(skipped) > 0 {
		doc.Sections = append(doc.Sections, report.Section{ID: "ignores", Title: l("Non capturé", "Not captured"), Blocks: []report.Block{report.ListBlock(skipped...)}})
	}
	doc.Sections = append(doc.Sections, report.Section{ID: "exclus", Title: l("Exclu volontairement", "Excluded on purpose"), Blocks: []report.Block{
		report.ListBlock(
			l("Mots de passe des navigateurs (DPAPI, liés au profil) : synchroniser le compte du navigateur ou exporter manuellement.", "Browser passwords (DPAPI, profile bound): sync the browser account or export manually."),
			l("Applications et licences.", "Applications and licences."),
			l("Fichiers .ost (reconstruits par Outlook), temporaires, caches, node_modules.", ".ost files (rebuilt by Outlook), temporary files, caches, node_modules."),
			l("Dossiers synchronisés par OneDrive (sauf option).", "Folders synchronised by OneDrive (unless option)."),
			l("Identifiants VPN et secrets 802.1X.", "VPN credentials and 802.1X secrets.")),
	}})
	return doc
}

var opClass = map[string]string{items.OpDone: "ok", items.OpPlanned: "info", items.OpSkipped: "skip", items.OpFailed: "fail", items.OpManual: "warn"}

func restoreReport(lang string, d *RestoreData) *report.Document {
	l := func(fr, en string) string { return tr(lang, fr, en) }
	title := l("Simulation de restauration", "Restore simulation")
	if d.Applied {
		title = l("Rapport de restauration", "Restore report")
	}
	doc := &report.Document{Title: title, Subtitle: fmt.Sprintf("%s (%s) → %s", d.Source, d.Summary.Host, d.Target.Name)}
	statusLabel := map[string][2]string{items.OpDone: {"Fait", "Done"}, items.OpPlanned: {"Prévu", "Planned"}, items.OpSkipped: {"Ignoré", "Skipped"}, items.OpFailed: {"Échec", "Failed"}, items.OpManual: {"À faire", "To do"}}
	byItem := map[string][]*items.Op{}
	var order []string
	var manual []string
	for _, op := range d.Ops {
		if op.Status == items.OpManual {
			manual = append(manual, op.Detail.In(lang))
			continue
		}
		if _, ok := byItem[op.Item]; !ok {
			order = append(order, op.Item)
		}
		byItem[op.Item] = append(byItem[op.Item], op)
	}
	if len(manual) > 0 {
		doc.Sections = append(doc.Sections, report.Section{ID: "manuel", Title: l("Reste à faire à la main", "Still to do by hand"), Blocks: []report.Block{report.ListBlock(manual...)}})
	}
	for _, it := range order {
		var rows [][]string
		var cls []string
		for _, op := range byItem[it] {
			st := statusLabel[op.Status]
			conf := ""
			if op.Conflict {
				conf = l("conflit : ", "conflict: ") + op.Policy
			}
			rows = append(rows, []string{tr(lang, st[0], st[1]), op.Kind, op.Target, conf, op.Detail.In(lang) + " " + op.Error})
			cls = append(cls, opClass[op.Status])
		}
		title := it
		if x := items.Find(it); x != nil {
			title = x.Title().In(lang)
		}
		doc.Sections = append(doc.Sections, report.Section{ID: it, Title: fmt.Sprintf("%s (%d)", title, len(rows)), Blocks: []report.Block{
			report.TableBlock([]string{l("Statut", "Status"), l("Type", "Type"), l("Cible", "Target"), l("Conflit", "Conflict"), l("Détail", "Detail")}, rows, cls...),
		}})
	}
	if !d.Applied {
		doc.Sections = append(doc.Sections, report.Section{ID: "suite", Title: l("Exécuter", "Execute"), Blocks: []report.Block{
			report.NoteBlock("warn", l("Simulation : rien n'a été écrit. Relancer avec --apply (ou confirmer dans l'interface).", "Simulation: nothing was written. Run again with --apply (or confirm in the interface).")),
		}})
	}
	return doc
}
