// Package pv produit le résultat d'Équerre (données, constats, verdict) et
// le PV de remise HTML imprimable.
package pv

import (
	"fmt"
	"time"

	"github.com/maxb1906/etabli/equerre/internal/engine"
	"github.com/maxb1906/etabli/equerre/profiles"
	"github.com/maxb1906/socle/v2/cli"
	report "github.com/maxb1906/socle/v2/cli/page"
	"github.com/maxb1906/socle/v2/suite"
)

// Handover contient les informations de remise.
type Handover struct {
	Technicien  string    `json:"technicien"`
	Utilisateur string    `json:"utilisateur"`
	Ticket      string    `json:"ticket"`
	Date        time.Time `json:"date"`
}

// ProfileInfo résume le profil appliqué.
type ProfileInfo struct {
	Nom       string            `json:"nom"`
	Version   int               `json:"version"`
	Client    string            `json:"client,omitempty"`
	Signature string            `json:"signature"`
	Chaine    []profiles.Source `json:"chaine"`
}

// Data est le contenu de result.json → data (schéma equerre/1).
type Data struct {
	Profil       ProfileInfo          `json:"profil"`
	Verdict      string               `json:"verdict"`
	VerdictTexte suite.Text           `json:"verdict_texte"`
	Controles    []engine.CheckResult `json:"controles"`
	Remise       Handover             `json:"remise"`
	Relance      bool                 `json:"relance"`
	Compteurs    map[string]int       `json:"compteurs"`
}

// NewData assemble les données d'une exécution.
func NewData(p *profiles.Profile, rs []engine.CheckResult, h Handover, rerun bool) *Data {
	v, _ := engine.Verdict(rs)
	d := &Data{
		Profil:  ProfileInfo{Nom: p.Name, Version: p.Version, Client: p.Client, Signature: p.Signature, Chaine: p.Chain},
		Verdict: v, VerdictTexte: engine.VerdictText(v), Controles: rs, Remise: h, Relance: rerun, Compteurs: map[string]int{},
	}
	for _, r := range rs {
		d.Compteurs[r.Statut]++
	}
	return d
}

func severity(r engine.CheckResult) suite.Severity {
	switch r.Statut {
	case engine.Fail:
		return suite.SevHigh
	case engine.Warn, engine.Error:
		return suite.SevMedium
	}
	return suite.SevInfo
}

// Findings convertit les écarts en constats du contrat.
func Findings(d *Data) []suite.Finding {
	var out []suite.Finding
	for _, r := range d.Controles {
		if r.Statut == engine.Pass || r.Statut == engine.Skip {
			continue
		}
		title := suite.T3(fmt.Sprintf("%s — attendu : %s, constaté : %s", r.Nom, r.Attendu, r.Constate), fmt.Sprintf("%s — verwacht: %s, vastgesteld: %s", nameEN(r), r.Attendu, r.Constate), fmt.Sprintf("%s — expected: %s, found: %s", nameEN(r), r.Attendu, r.Constate))
		if r.Attendu == "" && r.Constate == "" {
			title = suite.T(r.Nom+" — "+r.Preuve.FR, nameEN(r)+" — "+r.Preuve.EN)
		}
		out = append(out, suite.Finding{ID: "equerre." + r.Cle, Severity: severity(r), Title: title, Hint: r.Correction,
			Params: map[string]string{"statut": r.Statut, "gravite": r.Gravite}})
	}
	return out
}

func nameEN(r engine.CheckResult) string {
	if r.Nom == r.Titre.FR && r.Titre.EN != "" {
		return r.Titre.EN
	}
	return r.Nom
}

// Outcome construit le résultat du contrat avec le PV en report.html.
func Outcome(d *Data, lang string) *cli.Outcome {
	_, st := engine.Verdict(d.Controles)
	c := d.Compteurs
	sum := []suite.Text{
		suite.T("Verdict : "+d.VerdictTexte.FR, "Verdict: "+d.VerdictTexte.EN),
		suite.T3(fmt.Sprintf("Profil « %s » v%d", d.Profil.Nom, d.Profil.Version), fmt.Sprintf("Profiel \"%s\" v%d", d.Profil.Nom, d.Profil.Version), fmt.Sprintf("Profile \"%s\" v%d", d.Profil.Nom, d.Profil.Version)),
		suite.T3(fmt.Sprintf("%d conformes, %d écarts bloquants, %d avertissements, %d erreurs, %d non applicables", c[engine.Pass], c[engine.Fail], c[engine.Warn], c[engine.Error], c[engine.Skip]), fmt.Sprintf("%d geslaagd, %d blokkerende fouten, %d waarschuwingen, %d fouten, %d niet van toepassing", c[engine.Pass], c[engine.Fail], c[engine.Warn], c[engine.Error], c[engine.Skip]), fmt.Sprintf("%d passed, %d blocking failures, %d warnings, %d errors, %d not applicable", c[engine.Pass], c[engine.Fail], c[engine.Warn], c[engine.Error], c[engine.Skip])),
	}
	return &cli.Outcome{Status: st, Profile: d.Profil.Nom, Summary: sum, Findings: Findings(d), Data: d, Report: Document(d, lang)}
}

func tr(lang, fr, en string) string {
	if lang == "en" || lang == "nl" || lang == "de" { // néerlandais et allemand : repli sur l'anglais
		return en
	}
	return fr
}

var statusLabel = map[string][2]string{
	engine.Pass: {"Conforme", "Pass"}, engine.Warn: {"Avertissement", "Warning"}, engine.Fail: {"Non conforme", "Fail"},
	engine.Skip: {"Non applicable", "N/A"}, engine.Error: {"Erreur", "Error"}, engine.InfoS: {"Info", "Info"},
}

var rowClass = map[string]string{engine.Pass: "ok", engine.Warn: "warn", engine.Fail: "fail", engine.Error: "fail", engine.Skip: "skip", engine.InfoS: "info"}

// Document construit le PV de remise.
func Document(d *Data, lang string) *report.Document {
	l := func(fr, en string) string { return tr(lang, fr, en) }
	doc := &report.Document{
		Title:    l("PV de remise du poste", "Computer handover report"),
		Subtitle: fmt.Sprintf("%s — %s v%d", d.Profil.Client, d.Profil.Nom, d.Profil.Version),
		Verdict:  d.VerdictTexte.In(lang),
	}
	if d.Profil.Client == "" {
		doc.Subtitle = fmt.Sprintf("%s v%d", d.Profil.Nom, d.Profil.Version)
	}
	date := d.Remise.Date
	if date.IsZero() {
		date = time.Now()
	}
	kv := []string{
		l("Client", "Customer"), d.Profil.Client,
		l("Profil", "Profile"), fmt.Sprintf("%s (version %d)", d.Profil.Nom, d.Profil.Version),
		l("Signature du profil", "Profile signature"), map[string]string{"verifiee": l("vérifiée (SHA-256)", "verified (SHA-256)"), "absente": l("absente", "none")}[d.Profil.Signature],
		l("Technicien", "Technician"), d.Remise.Technicien,
		l("Utilisateur destinataire", "Receiving user"), d.Remise.Utilisateur,
		l("N° de ticket", "Ticket #"), d.Remise.Ticket,
		l("Date", "Date"), date.Local().Format("02/01/2006 15:04"),
	}
	for _, s := range d.Profil.Chaine {
		kv = append(kv, "SHA-256 "+s.Profil, s.SHA256)
	}
	doc.Sections = append(doc.Sections, report.Section{ID: "identification", Title: l("Identification", "Identification"), Blocks: []report.Block{report.KVBlock(kv...)}})
	var rows [][]string
	var cls []string
	for _, r := range d.Controles {
		st := statusLabel[r.Statut]
		label := st[0]
		if lang == "en" || lang == "nl" || lang == "de" { // néerlandais et allemand : repli sur l'anglais
			label = st[1]
		}
		corr := ""
		if r.Statut != engine.Pass && r.Statut != engine.Skip {
			corr = r.Correction.In(lang)
			if corr == "" {
				corr = r.Preuve.In(lang)
			}
		}
		rows = append(rows, []string{label, r.Famille, r.Nom, r.Gravite, r.Attendu, r.Constate, corr})
		cls = append(cls, rowClass[r.Statut])
	}
	doc.Sections = append(doc.Sections, report.Section{ID: "controles", Title: l("Contrôles", "Checks"), Blocks: []report.Block{
		report.TableBlock([]string{l("Statut", "Status"), l("Famille", "Family"), l("Contrôle", "Check"), l("Gravité", "Severity"), l("Attendu", "Expected"), l("Constaté", "Found"), l("Correction suggérée", "Suggested fix")}, rows, cls...),
	}})
	var proofs []string
	for _, r := range d.Controles {
		if ev := r.Preuve.In(lang); ev != "" {
			proofs = append(proofs, r.Nom+" : "+ev)
		}
	}
	if len(proofs) > 0 {
		doc.Sections = append(doc.Sections, report.Section{ID: "preuves", Title: l("Preuves", "Evidence"), Blocks: []report.Block{report.ListBlock(proofs...)}})
	}
	doc.Sections = append(doc.Sections, report.Section{ID: "signatures", Title: l("Signatures", "Signatures"), Blocks: []report.Block{
		{Signatures: []string{l("Technicien", "Technician") + " : " + d.Remise.Technicien, l("Utilisateur", "User") + " : " + d.Remise.Utilisateur}},
	}})
	doc.Findings = []suite.Finding{}
	return doc
}
