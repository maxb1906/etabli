// Package diag relie les collecteurs de Loupe au contrat de la suite :
// environnement système, statut, synthèse, rapport HTML et comparaison
// avant/après.
package diag

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/maxb1906/etabli/loupe/internal/collect"
	"github.com/maxb1906/etabli/loupe/internal/rules"
	"github.com/maxb1906/socle/v2/cli"
	report "github.com/maxb1906/socle/v2/cli/page"
	"github.com/maxb1906/socle/v2/suite"
	"github.com/maxb1906/socle/v2/winutil"
)

// Options d'un diagnostic.
type Options struct {
	Days          int
	SampleMinutes int
	ArtefactDir   string
	Progress      func(pct int, label string)
}

// Run lance un diagnostic sur le poste.
func Run(ctx context.Context, o Options) (*collect.Diagnosis, error) {
	env := &collect.Env{
		Ctx: ctx, Events: winutil.SystemEvents(), Reg: winutil.SystemRegistry(), Run: winutil.ExecRunner{}, Sys: collect.NewSystem(),
		Now: time.Now(), Admin: winutil.IsAdmin(), Days: o.Days, SampleMinutes: o.SampleMinutes,
		ArtefactDir: o.ArtefactDir, TempDir: os.TempDir(), Debugger: winutil.FindBeside("cdb.exe", "kd.exe"), Progress: o.Progress,
	}
	return collect.Diagnose(env, rules.Builtin())
}

// Status déduit le statut : critique → échec, haute/moyenne → avertissement.
func Status(d *collect.Diagnosis) suite.Status {
	st := suite.StatusOK
	for _, c := range d.Conclusions {
		switch c.Severity {
		case suite.SevCritical:
			return suite.StatusFail
		case suite.SevHigh, suite.SevMedium:
			st = suite.StatusWarn
		}
	}
	return st
}

func sec(ms int64) string { return fmt.Sprintf("%.1f s", float64(ms)/1000) }

// Summary construit 3 à 5 lignes « résumé ticket ».
func Summary(d *collect.Diagnosis) []suite.Text {
	var out []suite.Text
	if d.Boot.Dernier != nil && d.Boot.Dernier.TotalMs > 0 {
		out = append(out, suite.T3(fmt.Sprintf("Dernier démarrage : %s (moyenne %s sur %d jours)", sec(d.Boot.Dernier.TotalMs), sec(d.Boot.MoyenneMs), d.PeriodeJours), fmt.Sprintf("Laatste opstart: %s (gemiddeld %s over %d dagen)", sec(d.Boot.Dernier.TotalMs), sec(d.Boot.MoyenneMs), d.PeriodeJours), fmt.Sprintf("Last boot: %s (average %s over %d days)", sec(d.Boot.Dernier.TotalMs), sec(d.Boot.MoyenneMs), d.PeriodeJours)))
	}
	out = append(out, suite.T3(fmt.Sprintf("%d écran(s) bleu(s) et %d arrêt(s) brutal(aux) en 30 jours", d.BSOD.Total30j, d.BSOD.Brutaux30j), fmt.Sprintf("%d blauw(e) scherm(en) en %d onverwachte uitschakeling(en) in 30 dagen", d.BSOD.Total30j, d.BSOD.Brutaux30j), fmt.Sprintf("%d blue screen(s) and %d unexpected shutdown(s) in 30 days", d.BSOD.Total30j, d.BSOD.Brutaux30j)))
	for i, c := range d.Conclusions {
		if i >= 3 {
			break
		}
		out = append(out, c.Title)
	}
	if len(d.Conclusions) == 0 {
		out = append(out, suite.T3("Aucune conclusion notable : le poste ne présente pas d'anomalie mesurable.", "Geen opvallende conclusie: geen meetbare afwijking op deze pc.", "No notable conclusion: no measurable anomaly on this computer."))
	}
	return out
}

// Outcome construit le résultat du contrat.
func Outcome(d *collect.Diagnosis, lang string) *cli.Outcome {
	return &cli.Outcome{
		Status: Status(d), Summary: Summary(d), Findings: d.Conclusions, Gaps: d.Lacunes, Data: d,
		Report: Report(d, lang),
	}
}

type tr struct{ lang string }

func (t tr) s(fr, en string) string {
	if t.lang == "en" {
		return en
	}
	return fr
}

func date(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format("02/01/2006 15:04")
}

func yesNo(t tr, b bool) string {
	return t.s(map[bool]string{true: "Oui", false: "Non"}[b], map[bool]string{true: "Yes", false: "No"}[b])
}

func mb(v float64) string { return fmt.Sprintf("%.0f Mo", v) }

// Report construit le rapport HTML détaillé.
func Report(d *collect.Diagnosis, lang string) *report.Document {
	t := tr{lang}
	doc := &report.Document{Title: t.s("Diagnostic du poste", "Computer diagnosis"),
		Subtitle: t.s(fmt.Sprintf("Démarrage, session, instabilité et consommation — %d derniers jours", d.PeriodeJours), fmt.Sprintf("Boot, logon, stability and resource usage — last %d days", d.PeriodeJours))}
	doc.Sections = append(doc.Sections, bootSection(t, d), logonSection(t, d), bsodSection(t, d), relSection(t, d), procSection(t, d), powerSection(t, d))
	return doc
}

func bootSection(t tr, d *collect.Diagnosis) report.Section {
	b := d.Boot
	s := report.Section{ID: "boot", Title: t.s("Démarrage et arrêt", "Boot and shutdown")}
	last := "—"
	if b.Dernier != nil && b.Dernier.TotalMs > 0 {
		last = fmt.Sprintf("%s (%s %s, %s %s) — %s", sec(b.Dernier.TotalMs), t.s("chemin principal", "main path"), sec(b.Dernier.PrincipalMs), t.s("post-démarrage", "post-boot"), sec(b.Dernier.PostMs), date(b.Dernier.Date))
	}
	s.Blocks = append(s.Blocks, report.KVBlock(
		t.s("Dernier démarrage mesuré", "Last measured boot"), last,
		t.s("Moyenne", "Average"), sec(b.MoyenneMs),
		t.s("Source", "Source"), b.Source,
		t.s("Démarrage rapide (Fast Startup)", "Fast Startup"), yesNo(t, b.DemarrageRapide),
		t.s("Dernier démarrage du noyau", "Last kernel boot"), fmt.Sprintf("%s (%.1f %s)", date(b.DernierDemarrage), b.UptimeJours, t.s("jours", "days")),
		t.s("Type du dernier démarrage", "Last boot type"), b.TypeDernierDemarrage,
	))
	var labels []string
	var vals []float64
	for _, r := range b.Historique {
		if r.TotalMs > 0 {
			labels = append(labels, r.Date.Local().Format("02/01"))
			vals = append(vals, float64(r.TotalMs)/1000)
		}
	}
	if len(vals) > 0 {
		s.Blocks = append(s.Blocks, report.ChartBlock(report.Chart{Kind: "line", Title: t.s("Durée de démarrage (s), seuil 60 s", "Boot duration (s), 60 s threshold"), Unit: " s", Labels: labels, Values: vals, Threshold: 60}))
	}
	var rows [][]string
	for _, g := range b.Degradations {
		rows = append(rows, []string{g.Type, g.Nom, g.Fichier, sec(g.DegradationMs), fmt.Sprint(g.Occurrences), date(g.Derniere)})
	}
	s.Blocks = append(s.Blocks, report.NoteBlock("info", t.s("Éléments qui ont ralenti le démarrage (événements 101 à 110)", "Items that slowed boot (events 101 to 110)")),
		report.TableBlock([]string{t.s("Type", "Type"), t.s("Nom", "Name"), t.s("Fichier", "File"), t.s("Temps perdu", "Time lost"), t.s("Fois", "Times"), t.s("Dernière", "Last")}, rows))
	rows = nil
	for _, g := range b.ArretsLents {
		rows = append(rows, []string{g.Type, g.Nom, sec(g.DegradationMs), fmt.Sprint(g.Occurrences)})
	}
	if len(rows) > 0 {
		s.Blocks = append(s.Blocks, report.NoteBlock("info", t.s("Arrêts lents (200 à 203)", "Slow shutdowns (200 to 203)")),
			report.TableBlock([]string{t.s("Type", "Type"), t.s("Nom", "Name"), t.s("Temps perdu", "Time lost"), t.s("Fois", "Times")}, rows))
	}
	return s
}

func logonSection(t tr, d *collect.Diagnosis) report.Section {
	l := d.Session
	s := report.Section{ID: "logon", Title: t.s("Ouverture de session", "Logon")}
	if l.GPO.Disponible {
		s.Blocks = append(s.Blocks, report.KVBlock(
			t.s("GPO ordinateur", "Computer GPO"), sec(l.GPO.OrdinateurMs),
			t.s("GPO utilisateur", "User GPO"), sec(l.GPO.UtilisateurMs)+" — "+date(l.GPO.Date)))
		var rows [][]string
		for _, c := range l.GPO.CSE {
			rows = append(rows, []string{c.Nom, sec(c.TempsMs), fmt.Sprint(c.Erreur)})
		}
		for _, c := range l.GPO.Scripts {
			rows = append(rows, []string{c.Nom, sec(c.TempsMs), fmt.Sprint(c.Erreur)})
		}
		s.Blocks = append(s.Blocks, report.TableBlock([]string{t.s("Extension / script", "Extension / script"), t.s("Durée", "Duration"), t.s("Code", "Code")}, rows))
	} else {
		s.Blocks = append(s.Blocks, report.NoteBlock("info", t.s("Aucun traitement GPO journalisé (poste hors domaine ?).", "No GPO processing logged (computer not domain joined?).")))
	}
	var rows [][]string
	for _, sv := range l.Services {
		rows = append(rows, []string{sv.Nom, joinInts(sv.Evenements), fmt.Sprint(sv.Occurrences), date(sv.Derniere)})
	}
	s.Blocks = append(s.Blocks, report.NoteBlock("info", t.s("Services en échec ou en timeout (7000, 7009, 7011, 7022, 7023, 7031, 7034)", "Failed or timed out services (7000, 7009, 7011, 7022, 7023, 7031, 7034)")),
		report.TableBlock([]string{t.s("Service", "Service"), t.s("Événements", "Events"), t.s("Fois", "Times"), t.s("Dernière", "Last")}, rows))
	s.Blocks = append(s.Blocks, report.KVBlock(
		t.s("Profil temporaire (1511)", "Temporary profile (1511)"), fmt.Sprint(l.Profil.Temporaire),
		t.s("Profil de sauvegarde (1515)", "Backup profile (1515)"), fmt.Sprint(l.Profil.Sauvegarde),
		t.s("Fuites de ruche (1530)", "Hive leaks (1530)"), fmt.Sprint(l.Profil.FuitesRegistre)))
	rows = nil
	var cls []string
	for _, e := range l.Demarrage.Entrees {
		rows = append(rows, []string{e.Nom, e.Source, yesNo(t, e.Actif), e.Commande})
		cls = append(cls, map[bool]string{true: "", false: "skip"}[e.Actif])
	}
	s.Blocks = append(s.Blocks, report.NoteBlock("info", t.s(fmt.Sprintf("Applications au démarrage : %d actives sur %d", l.Demarrage.Actives, l.Demarrage.Total), fmt.Sprintf("Startup applications: %d enabled out of %d", l.Demarrage.Actives, l.Demarrage.Total))),
		report.TableBlock([]string{t.s("Nom", "Name"), t.s("Source", "Source"), t.s("Actif", "Enabled"), t.s("Commande", "Command")}, rows, cls...))
	rows, cls = nil, nil
	for _, n := range l.Lecteurs {
		rows = append(rows, []string{n.Nom, n.Chemin, yesNo(t, n.Joignable)})
		cls = append(cls, map[bool]string{true: "ok", false: "fail"}[n.Joignable])
	}
	if len(rows) > 0 {
		s.Blocks = append(s.Blocks, report.TableBlock([]string{t.s("Lecteur", "Drive"), t.s("Chemin", "Path"), t.s("Joignable", "Reachable")}, rows, cls...))
	}
	return s
}

func joinInts(v []int) string {
	var s []string
	for _, x := range v {
		s = append(s, fmt.Sprint(x))
	}
	return strings.Join(s, ", ")
}

func bsodSection(t tr, d *collect.Diagnosis) report.Section {
	b := d.BSOD
	s := report.Section{ID: "bsod", Title: t.s("Instabilité et écrans bleus", "Stability and blue screens")}
	s.Blocks = append(s.Blocks, report.KVBlock(
		t.s("Écrans bleus (30 j / période)", "Blue screens (30 d / period)"), fmt.Sprintf("%d / %d", b.Total30j, b.TotalPeriode),
		t.s("Arrêts non propres (30 j)", "Unexpected shutdowns (30 d)"), fmt.Sprint(b.Brutaux30j),
		t.s("Erreurs matérielles WHEA", "WHEA hardware errors"), fmt.Sprint(b.WHEA.Total),
		t.s("Minidumps", "Minidumps"), fmt.Sprintf("%d (%s)", b.MinidumpsTotal, map[bool]string{true: t.s("lus", "read"), false: t.s("non lus", "not read")}[b.MinidumpsLus]),
		t.s("Analyse approfondie (cdb)", "Deep analysis (cdb)"), map[bool]string{true: b.Debogueur, false: t.s("non disponible (cdb.exe absent)", "not available (cdb.exe missing)")}[b.Debogueur != ""]))
	var rows [][]string
	for _, g := range b.Groupes {
		rows = append(rows, []string{g.Nom, g.Code + " " + g.CodeNom, fmt.Sprint(g.Occurrences), date(g.Derniere), g.Editeur, g.Version, g.DatePilote, g.Confiance})
	}
	s.Blocks = append(s.Blocks, report.NoteBlock("info", t.s("Plantages regroupés par cause probable. Un pilote désigné par l'analyse de base reste « suspect » : confirmer avec !analyze -v.", "Crashes grouped by probable cause. A driver named by the basic analysis remains a \"suspect\": confirm with !analyze -v.")),
		report.TableBlock([]string{t.s("Cause probable", "Probable cause"), t.s("Code d'arrêt", "Stop code"), t.s("Fois", "Times"), t.s("Dernier", "Last"), t.s("Éditeur", "Vendor"), "Version", t.s("Date pilote", "Driver date"), t.s("Confiance", "Confidence")}, rows))
	rows = nil
	for _, c := range b.Plantages {
		rows = append(rows, []string{date(c.Date), c.Code, c.CodeNom, c.Source, strings.Join(c.Params, " ")})
	}
	s.Blocks = append(s.Blocks, report.NoteBlock("info", t.s("Chronologie des plantages", "Crash timeline")),
		report.TableBlock([]string{"Date", t.s("Code", "Code"), t.s("Nom", "Name"), t.s("Source", "Source"), t.s("Paramètres", "Parameters")}, rows))
	for _, g := range b.Groupes {
		if bc, ok := lookup(g.Code); ok {
			s.Blocks = append(s.Blocks, report.NoteBlock("warn", g.Code+" "+bc.Name+" — "+bc.Meaning.In(t.lang)+"\n"+bc.Hints.In(t.lang)))
		}
	}
	rows = nil
	for _, m := range b.Minidumps {
		rows = append(rows, []string{m.Fichier, date(m.Date), m.Code + " " + m.CodeNom, m.Suspect, m.Confiance, m.Analyse, m.Erreur})
	}
	if len(rows) > 0 {
		s.Blocks = append(s.Blocks, report.TableBlock([]string{t.s("Fichier", "File"), "Date", t.s("Code", "Code"), t.s("Suspect", "Suspect"), t.s("Confiance", "Confidence"), "!analyze", t.s("Erreur", "Error")}, rows))
	}
	if b.WHEA.Total > 0 {
		var keys []string
		for k := range b.WHEA.ParID {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var items []string
		for _, k := range keys {
			items = append(items, fmt.Sprintf("WHEA %s : %d", k, b.WHEA.ParID[k]))
		}
		s.Blocks = append(s.Blocks, report.ListBlock(items...))
	}
	return s
}

func relSection(t tr, d *collect.Diagnosis) report.Section {
	r := d.Fiabilite
	s := report.Section{ID: "reliability", Title: t.s("Fiabilité", "Reliability")}
	if !r.Disponible {
		s.Blocks = append(s.Blocks, report.NoteBlock("info", t.s("Moniteur de fiabilité indisponible.", "Reliability monitor unavailable.")))
		return s
	}
	idx := "—"
	if r.Indice != nil {
		idx = fmt.Sprintf("%.1f / 10", *r.Indice)
	}
	s.Blocks = append(s.Blocks, report.KVBlock(t.s("Indice de stabilité", "Stability index"), idx,
		t.s("Échecs de mise à jour (30 j)", "Update failures (30 d)"), fmt.Sprint(r.MajEchec30j),
		t.s("Plantages d'applications (30 j)", "Application crashes (30 d)"), fmt.Sprint(r.PlantagesApplis30j)))
	var rows [][]string
	for _, a := range r.Applis {
		rows = append(rows, []string{a.Nom, fmt.Sprint(a.Plantages), fmt.Sprint(a.Blocages), date(a.Derniere)})
	}
	s.Blocks = append(s.Blocks, report.TableBlock([]string{t.s("Application", "Application"), t.s("Plantages", "Crashes"), t.s("Blocages", "Hangs"), t.s("Dernier", "Last")}, rows))
	rows = nil
	for i, e := range r.Echecs {
		if i >= 15 {
			break
		}
		rows = append(rows, []string{date(e.Date), e.Produit, e.Message})
	}
	if len(rows) > 0 {
		s.Blocks = append(s.Blocks, report.TableBlock([]string{"Date", t.s("Mise à jour", "Update"), "Message"}, rows))
	}
	return s
}

func procSection(t tr, d *collect.Diagnosis) report.Section {
	p := d.Conso
	s := report.Section{ID: "procs", Title: t.s("Consommation en arrière-plan", "Background resource usage")}
	m := p.Memoire
	s.Blocks = append(s.Blocks, report.KVBlock(
		t.s("Mémoire physique", "Physical memory"), fmt.Sprintf("%s, %s %s (%.0f %%)", mb(m.TotalMo), mb(m.DispoMo), t.s("disponibles", "available"), m.ChargePct),
		t.s("Mémoire engagée", "Committed memory"), fmt.Sprintf("%s / %s (%.0f %%)", mb(m.EngagementMo), mb(m.LimiteMo), m.EngagementPct),
		t.s("Fichier d'échange", "Page file"), mb(m.FichierEchangeMo)))
	var rows [][]string
	for _, pi := range p.Instantane {
		rows = append(rows, []string{pi.Nom, fmt.Sprint(pi.PID), mb(pi.RamMo), mb(pi.WSMo), fmt.Sprintf("%.0f s", pi.CPUSec), fmt.Sprint(pi.Handles)})
	}
	s.Blocks = append(s.Blocks, report.NoteBlock("info", t.s("Instantané : processus les plus gourmands en mémoire privée", "Snapshot: processes using the most private memory")),
		report.TableBlock([]string{t.s("Processus", "Process"), "PID", t.s("Mémoire privée", "Private memory"), t.s("Jeu de travail", "Working set"), t.s("CPU cumulé", "Total CPU"), "Handles"}, rows))
	if e := p.Echantillon; e != nil {
		rows = nil
		for _, st := range e.TopCPU {
			rows = append(rows, []string{st.Nom, fmt.Sprint(st.PID), fmt.Sprintf("%.1f %%", st.CPUMoyen), fmt.Sprintf("%.1f %%", st.CPUPic), mb(st.RamMoyenMo), mb(st.RamPicMo)})
		}
		s.Blocks = append(s.Blocks, report.NoteBlock("info", t.s(fmt.Sprintf("Échantillonnage : %d min, %d relevés (toutes les 2 s)", e.Minutes, e.Echantillons), fmt.Sprintf("Sampling: %d min, %d samples (every 2 s)", e.Minutes, e.Echantillons))),
			report.TableBlock([]string{t.s("Processus", "Process"), "PID", t.s("CPU moyen", "Average CPU"), t.s("CPU pic", "Peak CPU"), t.s("RAM moyenne", "Average RAM"), t.s("RAM pic", "Peak RAM")}, rows))
	}
	rows = nil
	for _, l := range p.Fuites {
		rows = append(rows, []string{l.Nom, fmt.Sprint(l.PID), mb(l.DebutMo), mb(l.FinMo), "+" + mb(l.CroissanceMo)})
	}
	if len(rows) > 0 {
		s.Blocks = append(s.Blocks, report.TableBlock([]string{t.s("Fuite probable", "Probable leak"), "PID", t.s("Début", "Start"), t.s("Fin", "End"), t.s("Croissance", "Growth")}, rows, "warn"))
	}
	return s
}

func powerSection(t tr, d *collect.Diagnosis) report.Section {
	p := d.Energie
	s := report.Section{ID: "power", Title: t.s("Énergie", "Power")}
	var rows [][]string
	for _, b := range p.Batteries {
		rows = append(rows, []string{b.Nom, fmt.Sprintf("%d mWh", b.ConceptionMWh), fmt.Sprintf("%d mWh", b.PleineChargeMWh), fmt.Sprintf("%.0f %%", b.SantePct), fmt.Sprint(b.Cycles)})
	}
	if len(rows) == 0 {
		s.Blocks = append(s.Blocks, report.NoteBlock("info", t.s("Aucune batterie détectée (poste fixe ?).", "No battery detected (desktop?).")))
	} else {
		s.Blocks = append(s.Blocks, report.TableBlock([]string{t.s("Batterie", "Battery"), t.s("Capacité nominale", "Design capacity"), t.s("Pleine charge", "Full charge"), t.s("Santé", "Health"), t.s("Cycles", "Cycles")}, rows))
	}
	if p.SRUMDisponible {
		rows = nil
		for _, a := range p.SRUM {
			rows = append(rows, []string{a.Nom, fmt.Sprintf("%.0f", a.Energie), fmt.Sprintf("%.0f s", a.CPUSec)})
		}
		s.Blocks = append(s.Blocks, report.NoteBlock("info", t.s("Énergie par application sur 30 jours (SRUM, unités relatives)", "Energy per application over 30 days (SRUM, relative units)")),
			report.TableBlock([]string{t.s("Application", "Application"), t.s("Énergie", "Energy"), t.s("Temps CPU", "CPU time")}, rows))
	}
	s.Blocks = append(s.Blocks, report.KVBlock(t.s("Veille moderne (S0)", "Modern standby (S0)"), yesNo(t, p.VeilleModerne)))
	if p.MinuteursReveil != "" {
		s.Blocks = append(s.Blocks, report.NoteBlock("info", t.s("Minuteurs de réveil (powercfg /waketimers)", "Wake timers (powercfg /waketimers)")), report.Block{Pre: p.MinuteursReveil})
	}
	if p.DernierReveil != "" {
		s.Blocks = append(s.Blocks, report.NoteBlock("info", t.s("Dernier réveil (powercfg /lastwake)", "Last wake (powercfg /lastwake)")), report.Block{Pre: p.DernierReveil})
	}
	if len(p.Artefacts) > 0 {
		s.Blocks = append(s.Blocks, report.ListBlock(p.Artefacts...))
	}
	return s
}

// LoadResult relit le diagnostic d'un result.json de Loupe.
func LoadResult(path string) (*collect.Diagnosis, *cli.Result, error) {
	res, ex, err := cli.ReadResult(path)
	if err != nil {
		return nil, nil, err
	}
	if res.Tool != "loupe" {
		return nil, nil, fmt.Errorf("%s n'est pas un résultat de Loupe (%s)", path, res.Tool)
	}
	var d collect.Diagnosis
	if err := json.Unmarshal(ex.Data, &d); err != nil {
		return nil, nil, err
	}
	return &d, res, nil
}
