// Package deliver produit les livrables de la console : fiche ticket (HTML
// + Markdown à coller dans GLPI, Jira SM, Zendesk…), PV de remise (HTML
// imprimable) et dossier d'intervention (index.html consolidé + manifeste
// global SHA-256).
package deliver

import (
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/maxb1906/etabli/interventions/internal/scenario"
	"github.com/maxb1906/etabli/interventions/internal/tools"
	"github.com/maxb1906/socle/v2/cli"
	report "github.com/maxb1906/socle/v2/cli/page"
	"github.com/maxb1906/socle/v2/suite"
)

func tr(lang, fr, en string) string {
	if lang == "en" || lang == "nl" || lang == "de" { // néerlandais et allemand : repli sur l'anglais
		return en
	}
	return fr
}

var statusLabel = map[string][2]string{scenario.Todo: {"À faire", "To do"}, scenario.Done: {"Fait", "Done"}, scenario.Failed: {"Échec", "Failed"}, scenario.Skipped: {"Ignoré", "Skipped"}}

func result(iv *scenario.Intervention, s *scenario.Step) *cli.Result {
	if s == nil {
		return nil
	}
	r, err := tools.ReadResult(iv.Path(s.Out))
	if err != nil {
		return nil
	}
	return r
}

func hosts(iv *scenario.Intervention) string {
	seen := map[string]bool{}
	var out []string
	for _, s := range iv.Steps {
		if s.Host != "" && !seen[s.Host] {
			seen[s.Host] = true
			out = append(out, s.Host)
		}
	}
	return strings.Join(out, " → ")
}

func header(iv *scenario.Intervention, lang string) report.Block {
	l := func(fr, en string) string { return tr(lang, fr, en) }
	return report.KVBlock(
		l("N° de ticket", "Ticket #"), iv.Ticket,
		l("Scénario", "Scenario"), iv.Title.In(lang),
		l("Technicien", "Technician"), iv.Technician,
		l("Utilisateur", "User"), iv.User,
		l("Poste(s)", "Computer(s)"), hosts(iv),
		l("Ouverture", "Opened"), iv.Created.Local().Format("02/01/2006 15:04"))
}

// Ticket construit la fiche ticket et sa version Markdown.
func Ticket(iv *scenario.Intervention, lang string) (*report.Document, string) {
	l := func(fr, en string) string { return tr(lang, fr, en) }
	doc := &report.Document{Lang: lang, ToolName: "Établi", Title: l("Fiche ticket", "Ticket sheet"), Subtitle: iv.Title.In(lang), HideMeta: true}
	doc.Sections = append(doc.Sections, report.Section{ID: "ticket", Title: l("Intervention", "Intervention"), Blocks: []report.Block{header(iv, lang)}})
	symptom := iv.Symptom
	if symptom == "" {
		symptom = l("(non renseigné)", "(not provided)")
	}
	doc.Sections = append(doc.Sections, report.Section{ID: "symptome", Title: l("Symptôme", "Symptom"), Blocks: []report.Block{{Pre: symptom}}})
	var findings []suite.Finding
	for _, s := range []*scenario.Step{iv.FirstDone("loupe", "diagnose"), iv.LastDone("equerre", "check")} {
		if r := result(iv, s); r != nil {
			for i, f := range r.Findings {
				if i >= 10 {
					break
				}
				findings = append(findings, f)
			}
		}
	}
	cons := []report.Block{report.FindingsBlock(findings)}
	if len(findings) == 0 {
		cons = []report.Block{report.NoteBlock("ok", l("Aucun constat notable.", "No notable finding."))}
	}
	doc.Sections = append(doc.Sections, report.Section{ID: "constats", Title: l("Constats", "Findings"), Blocks: cons})
	var rows [][]string
	var cls []string
	for _, s := range iv.Steps {
		var sum []string
		for _, x := range s.Summary {
			sum = append(sum, x.In(lang))
		}
		if s.Error != "" {
			sum = append(sum, s.Error)
		}
		st := statusLabel[s.Status]
		rows = append(rows, []string{tr(lang, st[0], st[1]), s.Title.In(lang), s.Host, strings.Join(sum, " ; ")})
		cls = append(cls, map[string]string{scenario.Done: "ok", scenario.Failed: "fail", scenario.Todo: "skip"}[s.Status])
	}
	doc.Sections = append(doc.Sections, report.Section{ID: "actions", Title: l("Actions", "Actions"), Blocks: []report.Block{
		report.TableBlock([]string{l("Statut", "Status"), l("Étape", "Step"), l("Poste", "Computer"), l("Résultat", "Result")}, rows, cls...)}})
	if r := result(iv, iv.LastDone("loupe", "compare")); r != nil {
		var lines []string
		lines = append(lines, strings.Split(r.Summary.In(lang), "\n")...)
		doc.Sections = append(doc.Sections, report.Section{ID: "avant-apres", Title: l("Avant / après", "Before / after"), Blocks: []report.Block{report.ListBlock(lines...)}})
	}
	return doc, ticketMarkdown(iv, lang, findings)
}

func ticketMarkdown(iv *scenario.Intervention, lang string, findings []suite.Finding) string {
	l := func(fr, en string) string { return tr(lang, fr, en) }
	var b strings.Builder
	fmt.Fprintf(&b, "## %s — %s\n\n", l("Intervention", "Intervention"), iv.Title.In(lang))
	fmt.Fprintf(&b, "- **%s** : %s\n- **%s** : %s\n- **%s** : %s\n- **%s** : %s\n\n", l("Ticket", "Ticket"), iv.Ticket, l("Technicien", "Technician"), iv.Technician,
		l("Utilisateur", "User"), iv.User, l("Poste(s)", "Computer(s)"), hosts(iv))
	if iv.Symptom != "" {
		fmt.Fprintf(&b, "**%s** : %s\n\n", l("Symptôme", "Symptom"), iv.Symptom)
	}
	if len(findings) > 0 {
		fmt.Fprintf(&b, "**%s**\n\n", l("Constats", "Findings"))
		for _, f := range findings {
			fmt.Fprintf(&b, "- %s\n", f.Title.In(lang))
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "**%s**\n\n", l("Actions", "Actions"))
	for _, s := range iv.Steps {
		st := statusLabel[s.Status]
		fmt.Fprintf(&b, "- [%s] %s", tr(lang, st[0], st[1]), s.Title.In(lang))
		if len(s.Summary) > 0 {
			fmt.Fprintf(&b, " — %s", s.Summary[0].In(lang))
		}
		b.WriteString("\n")
	}
	if r := resultMD(iv); r != "" {
		fmt.Fprintf(&b, "\n**%s** : %s\n", l("Avant / après", "Before / after"), r)
	}
	return b.String()
}

func resultMD(iv *scenario.Intervention) string {
	if s := iv.LastDone("loupe", "compare"); s != nil && len(s.Summary) > 0 {
		var parts []string
		for _, x := range s.Summary {
			parts = append(parts, x.FR)
		}
		return strings.Join(parts, " ; ")
	}
	return ""
}

// équerreData et baluchonData : sous-ensembles des données des outils.
type equerreData struct {
	Profil struct {
		Nom     string `json:"nom"`
		Version int    `json:"version"`
		Client  string `json:"client"`
	} `json:"profil"`
	Verdict      string     `json:"verdict"`
	VerdictTexte suite.Text `json:"verdict_texte"`
	Controles    []struct {
		Nom      string     `json:"nom"`
		Famille  string     `json:"famille"`
		Statut   string     `json:"statut"`
		Gravite  string     `json:"gravite"`
		Attendu  string     `json:"attendu"`
		Constate string     `json:"constate"`
		Correct  suite.Text `json:"correction"`
	} `json:"controles"`
}

type baluchonData struct {
	Archive struct {
		Host       string `json:"poste"`
		User       string `json:"utilisateur"`
		Categories []struct {
			ID    string `json:"id"`
			Count int    `json:"elements"`
			Size  int64  `json:"taille"`
		} `json:"categories"`
	} `json:"archive"`
	Stats map[string]int `json:"statistiques"`
	Ops   []struct {
		Status string     `json:"statut"`
		Detail suite.Text `json:"detail"`
	} `json:"operations"`
}

var rowClass = map[string]string{"pass": "ok", "warn": "warn", "fail": "fail", "error": "fail", "skip": "skip", "info": "info"}

// PV construit le PV de remise.
func PV(iv *scenario.Intervention, lang string) *report.Document {
	l := func(fr, en string) string { return tr(lang, fr, en) }
	doc := &report.Document{Lang: lang, ToolName: "Établi", Title: l("PV de remise du poste", "Computer handover report"), Subtitle: iv.Title.In(lang), HideMeta: true}
	doc.Sections = append(doc.Sections, report.Section{ID: "intervention", Title: l("Intervention", "Intervention"), Blocks: []report.Block{header(iv, lang)}})
	if r := result(iv, iv.LastDone("equerre", "check")); r != nil {
		var d equerreData
		json.Unmarshal(extraData(r), &d)
		doc.Verdict = d.VerdictTexte.In(lang)
		doc.Status = r.Status
		var rows [][]string
		var cls []string
		for _, c := range d.Controles {
			corr := ""
			if c.Statut != "pass" && c.Statut != "skip" {
				corr = c.Correct.In(lang)
			}
			rows = append(rows, []string{c.Statut, c.Famille, c.Nom, c.Gravite, c.Attendu, c.Constate, corr})
			cls = append(cls, rowClass[c.Statut])
		}
		doc.Sections = append(doc.Sections, report.Section{ID: "conformite", Title: fmt.Sprintf("%s — %s v%d", l("Conformité Équerre", "Équerre compliance"), d.Profil.Nom, d.Profil.Version), Blocks: []report.Block{
			report.KVBlock(l("Verdict", "Verdict"), d.VerdictTexte.In(lang), l("Client", "Customer"), d.Profil.Client, l("Vérifié le", "Checked on"), r.Ended.Local().Format("02/01/2006 15:04"), l("Poste", "Computer"), r.Host.Name),
			report.TableBlock([]string{l("Statut", "Status"), l("Famille", "Family"), l("Contrôle", "Check"), l("Gravité", "Severity"), l("Attendu", "Expected"), l("Constaté", "Found"), l("Correction", "Fix")}, rows, cls...),
		}})
	} else {
		doc.Sections = append(doc.Sections, report.Section{ID: "conformite", Title: l("Conformité Équerre", "Équerre compliance"), Blocks: []report.Block{report.NoteBlock("warn", l("Aucune vérification Équerre dans cette intervention.", "No Équerre check in this intervention."))}})
	}
	if r := result(iv, iv.LastDone("baluchon", "restore")); r != nil {
		var d baluchonData
		json.Unmarshal(extraData(r), &d)
		var rows [][]string
		for _, c := range d.Archive.Categories {
			rows = append(rows, []string{c.ID, fmt.Sprint(c.Count), fmt.Sprintf("%.1f Mo", float64(c.Size)/(1<<20))})
		}
		var manual []string
		for _, op := range d.Ops {
			if op.Status == "manuel" {
				manual = append(manual, op.Detail.In(lang))
			}
		}
		blocks := []report.Block{
			report.KVBlock(l("Profil restauré", "Restored profile"), d.Archive.User+" ("+d.Archive.Host+")",
				l("Opérations", "Operations"), fmt.Sprintf("%s %d, %s %d, %s %d", l("faites", "done"), d.Stats["fait"], l("ignorées", "skipped"), d.Stats["ignore"], l("en échec", "failed"), d.Stats["echec"])),
			report.TableBlock([]string{l("Catégorie", "Category"), l("Éléments", "Items"), l("Taille", "Size")}, rows),
		}
		if len(manual) > 0 {
			blocks = append(blocks, report.NoteBlock("warn", l("Reste à faire par l'utilisateur ou le technicien :", "Still to do by the user or technician:")), report.ListBlock(manual...))
		}
		doc.Sections = append(doc.Sections, report.Section{ID: "baluchon", Title: l("Éléments restaurés (Baluchon)", "Restored items (Baluchon)"), Blocks: blocks})
	}
	doc.Sections = append(doc.Sections, report.Section{ID: "signatures", Title: l("Signatures", "Signatures"), Blocks: []report.Block{
		report.NoteBlock("info", l("L'utilisateur reconnaît avoir reçu le poste dans l'état décrit ci-dessus.", "The user acknowledges receiving the computer in the state described above.")),
		{Signatures: []string{l("Technicien", "Technician") + " : " + iv.Technician, l("Utilisateur", "User") + " : " + iv.User}},
	}})
	return doc
}

// Files sont les livrables écrits.
type Files struct {
	Index    string `json:"index"`
	Ticket   string `json:"ticket"`
	Markdown string `json:"ticket_md"`
	PV       string `json:"pv"`
	Manifest string `json:"manifeste"`
	Seal     string `json:"empreinte"`
}

// GlobalManifest est le manifeste global du dossier d'intervention.
type GlobalManifest struct {
	Format       string         `json:"format"`
	Intervention string         `json:"intervention"`
	Scenario     string         `json:"scenario"`
	Created      time.Time      `json:"cree"`
	Generated    time.Time      `json:"genere"`
	Files        []cli.FileHash `json:"fichiers"`
}

func writeDoc(p string, d *report.Document) error {
	b, err := d.HTML()
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o600)
}

// Build écrit tous les livrables dans le dossier d'intervention : fiche
// ticket, PV, index consolidé, manifeste global et son empreinte.
func Build(iv *scenario.Intervention, lang, version string) (Files, error) {
	f := Files{Index: iv.Path("index.html"), Ticket: iv.Path("ticket.html"), Markdown: iv.Path("ticket.md"), PV: iv.Path("pv.html"),
		Manifest: iv.Path("manifest.json"), Seal: iv.Path("manifest.json.sha256")}
	ticket, md := Ticket(iv, lang)
	ticket.Version = version
	if err := writeDoc(f.Ticket, ticket); err != nil {
		return f, err
	}
	if err := os.WriteFile(f.Markdown, []byte(md), 0o600); err != nil {
		return f, err
	}
	pv := PV(iv, lang)
	pv.Version = version
	if err := writeDoc(f.PV, pv); err != nil {
		return f, err
	}
	if err := writeDoc(f.Index, index(iv, lang, version)); err != nil {
		return f, err
	}
	od := &cli.OutDir{Root: iv.Dir}
	files, err := od.Hashes("manifest.json", "manifest.json.sha256", scenario.StateFile+".tmp")
	if err != nil {
		return f, err
	}
	m := GlobalManifest{Format: "etabli-dossier/1", Intervention: iv.ID, Scenario: iv.Scenario, Created: iv.Created, Generated: time.Now(), Files: files}
	if err := od.WriteJSON("manifest.json", m); err != nil {
		return f, err
	}
	sum, _, err := cli.HashFile(f.Manifest)
	if err != nil {
		return f, err
	}
	return f, os.WriteFile(f.Seal, []byte(sum+"  manifest.json\n"), 0o600)
}

// Verify contrôle le dossier : empreinte du manifeste puis de chaque fichier.
func Verify(dir string) ([]string, error) {
	b, err := os.ReadFile(filepath.Join(dir, "manifest.json.sha256"))
	if err != nil {
		return nil, err
	}
	sum, _, err := cli.HashFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return nil, err
	}
	if f := strings.Fields(string(b)); len(f) == 0 || f[0] != sum {
		return []string{"manifest.json"}, nil
	}
	var m GlobalManifest
	mb, _ := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err := json.Unmarshal(mb, &m); err != nil {
		return nil, err
	}
	var bad []string
	for _, f := range m.Files {
		s, _, err := cli.HashFile(filepath.Join(dir, filepath.FromSlash(f.Path)))
		if err != nil || s != f.SHA256 {
			bad = append(bad, f.Path)
		}
	}
	return bad, nil
}

func index(iv *scenario.Intervention, lang, version string) *report.Document {
	l := func(fr, en string) string { return tr(lang, fr, en) }
	doc := &report.Document{Lang: lang, ToolName: "Établi", Version: version, Title: l("Dossier d'intervention", "Intervention file"), Subtitle: iv.Title.In(lang) + " — " + iv.Ticket, HideMeta: true}
	var b strings.Builder
	b.WriteString(`<table class="grid"><thead><tr><th>` + l("Étape", "Step") + `</th><th>` + l("Statut", "Status") + `</th><th>` + l("Poste", "Computer") + `</th><th>` + l("Rapport", "Report") + `</th></tr></thead><tbody>`)
	for _, s := range iv.Steps {
		st := statusLabel[s.Status]
		link := ""
		if s.Out != "" {
			if _, err := os.Stat(iv.Path(s.Out, cli.ReportFile)); err == nil {
				link = fmt.Sprintf(`<a href="%s/report.html">%s</a>`, html.EscapeString(filepath.ToSlash(s.Out)), html.EscapeString(s.Out))
			}
		}
		fmt.Fprintf(&b, "<tr class=%q><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>", map[string]string{scenario.Done: "ok", scenario.Failed: "fail"}[s.Status],
			html.EscapeString(s.Title.In(lang)), html.EscapeString(tr(lang, st[0], st[1])), html.EscapeString(s.Host), link)
	}
	b.WriteString("</tbody></table>")
	doc.Sections = []report.Section{
		{ID: "intervention", Title: l("Intervention", "Intervention"), Blocks: []report.Block{header(iv, lang)}},
		{ID: "livrables", Title: l("Livrables", "Deliverables"), Blocks: []report.Block{{HTML: template.HTML(`<ul class="list"><li><a href="ticket.html">` + l("Fiche ticket", "Ticket sheet") + `</a> (<a href="ticket.md">Markdown</a>)</li><li><a href="pv.html">` + l("PV de remise", "Handover report") + `</a></li><li><a href="manifest.json">` + l("Manifeste global SHA-256", "Global SHA-256 manifest") + `</a></li></ul>`)}}},
		{ID: "etapes", Title: l("Étapes et rapports des outils", "Steps and tool reports"), Blocks: []report.Block{{HTML: template.HTML(b.String())}}},
	}
	return doc
}

// extraData renvoie les données propres à l'outil (« extra.data » du
// result.json v2).
func extraData(r *cli.Result) json.RawMessage {
	var ex cli.Extra
	_ = json.Unmarshal(r.Extra, &ex)
	return ex.Data
}
