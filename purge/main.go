// Purge — nettoyage en profondeur des profils, des résidus logiciels et des
// caches système. Simulation par défaut ; rien n'est modifié sans --apply
// (ou la confirmation de l'interface). Filet : point de restauration,
// export .reg, corbeille, journal et annulation.
package main

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/maxb1906/etabli/purge/internal/actions"
	"github.com/maxb1906/etabli/purge/internal/sys"
	"github.com/maxb1906/socle/v2/cli"
	i18n "github.com/maxb1906/socle/v2/i18n/named"
	safety "github.com/maxb1906/socle/v2/safety/filet"
	"github.com/maxb1906/socle/v2/suite"
	"github.com/maxb1906/socle/v2/winutil"
)

var version = "dev"

//go:embed locales/*.json
var locales embed.FS

// newSys est remplaçable dans les tests.
var newSys = sys.New

var planFlags = []cli.FlagSpec{
	{Name: "days", Kind: "int", Desc: suite.T3("inactivité des profils en jours (défaut 90)", "inactiviteit van profielen in dagen (standaard 90)", "profile inactivity in days (default 90)")},
	{Name: "temp-days", Kind: "int", Desc: suite.T3("âge des fichiers temporaires supprimés (défaut 7)", "ouderdom van verwijderde tijdelijke bestanden (standaard 7)", "age of deleted temporary files (default 7)")},
	{Name: "exclude", Kind: "string", Desc: suite.T3("comptes ou dossiers exclus, séparés par des virgules", "uitgesloten accounts of mappen, gescheiden door komma's", "excluded accounts or folders, comma-separated")},
	{Name: "select", Kind: "string", Desc: suite.T3("actions à cocher (identifiants ou motifs, séparés par des virgules) au lieu du profil", "te selecteren acties (id's of patronen, gescheiden door komma's) in plaats van het profiel", "actions to select (ids or patterns, comma-separated) instead of the profile")},
	{Name: "cadastre", Kind: "string", Desc: suite.T3("sélection exportée par Cadastre (cadastre select / « Exporter pour Purge ») à exécuter", "selectie geëxporteerd door Cadastre (cadastre select / \"Exporteren voor Purge\") om uit te voeren", "selection exported by Cadastre (cadastre select / \"Export for Purge\") to run")},
	{Name: "no-trash", Kind: "bool", Desc: suite.T3("supprimer les profils sans passer par la corbeille (irréversible)", "profielen verwijderen zonder prullenbak (onomkeerbaar)", "delete profiles without the recycle bin (irreversible)")},
}

func newTool() *cli.Tool {
	t := &cli.Tool{
		Name: "purge", Title: suite.T3("Purge", "Purge", "Purge"), Version: version, Schema: "purge/1", Writes: true,
		Suite:  suiteSpec,
		Bundle: cli.NewBundle(i18n.Sub(locales, "locales")),
	}
	t.Commands = []*cli.Command{
		{
			Name: "plan", Output: true, Risk: cli.RiskNone, Admin: suite.AdminRecommended,
			Desc:  suite.T3("Analyse et simulation : plan détaillé selon le profil (--profile prudent|standard|poste-recycle)", "Analyse en simulatie: gedetailleerd plan voor het profiel (--profile prudent|standard|poste-recycle)", "Analysis and simulation: detailed plan for the profile (--profile prudent|standard|poste-recycle)"),
			Flags: planFlags, Run: runPlan,
		},
		{
			Name: "apply", Output: true, Writes: true, Risk: cli.RiskHigh, Admin: suite.AdminRequired,
			Desc: suite.T3("Exécute le plan (--plan plan.json ou recalculé) ; simulation sans --apply", "Voert het plan uit (--plan plan.json of opnieuw berekend); simulatie zonder --apply", "Executes the plan (--plan plan.json or recomputed); simulation without --apply"),
			Flags: append([]cli.FlagSpec{
				{Name: "plan", Kind: "string", Desc: suite.T3("plan.json issu de « purge plan »", "plan.json uit \"purge plan\"", "plan.json from \"purge plan\"")},
				{Name: "scope", Kind: "string", Desc: suite.T3("user (sans élévation), admin ou all (défaut)", "user (zonder verhoging), admin of all (standaard)", "user (no elevation), admin or all (default)")},
				{Name: "no-restore-point", Kind: "bool", Desc: suite.T3("continuer si le point de restauration est impossible", "doorgaan als het herstelpunt niet kan worden gemaakt", "continue if the restore point cannot be created")},
			}, planFlags...),
			Run: runApply,
		},
		{
			Name: "undo", Output: true, Writes: true, Risk: cli.RiskMedium, Admin: suite.AdminRequired, Args: "<id>",
			Desc: suite.T3("Annule une action de l'historique (simulation sans --apply)", "Maakt een actie uit de geschiedenis ongedaan (simulatie zonder --apply)", "Undoes a history action (simulation without --apply)"),
			Run:  runUndo,
		},
		{
			Name: "history", Risk: cli.RiskNone, Admin: suite.AdminNo,
			Desc: suite.T3("Historique des actions et état d'annulation", "Geschiedenis van acties en status van ongedaan maken", "Action history and undo state"), Run: runHistory,
		},
		{
			Name: "trash", Writes: true, Risk: cli.RiskMedium, Admin: suite.AdminRequired, Args: "list | restore <id> | delete <id> | purge-expired",
			Desc: suite.T3("Corbeille Purge (rétention 7 jours) ; restore/delete/purge-expired exigent --apply", "Prullenbak van Purge (7 dagen bewaard); restore/delete/purge-expired vereisen --apply", "Purge recycle bin (7-day retention); restore/delete/purge-expired require --apply"),
			Run:  runTrash,
		},
	}
	t.GUI = func(lang string) int { return runGUI(t, lang) }
	return t
}

// dataDir est le dossier persistant (corbeille, historique).
func dataDir(s sys.System) string {
	if d := os.Getenv("PURGE_DATA"); d != "" {
		return d
	}
	return s.Paths().DataDir
}

func historyPath(s sys.System) string { return filepath.Join(dataDir(s), "history.jsonl") }

func trash(s sys.System) *safety.Trash {
	return &safety.Trash{Root: filepath.Join(dataDir(s), "Corbeille"), Retention: safety.DefaultRetention}
}

func newCtx(c *cli.Context) (*actions.Ctx, error) {
	s := newSys()
	opts := actions.Options{Profile: c.Opts.Profile, InactiveDays: c.Opts.Int("days", 90), TempDays: c.Opts.Int("temp-days", 7), NoTrash: c.Opts.Bool("no-trash"), Cadastre: c.Opts.String("cadastre")}
	if ex := c.Opts.String("exclude"); ex != "" {
		opts.Exclude = strings.Split(ex, ",")
	}
	opts.Defaults()
	switch opts.Profile {
	case actions.ProfilePrudent, actions.ProfileStandard, actions.ProfileRecycle:
	default:
		return nil, fmt.Errorf("--profile : prudent, standard ou poste-recycle")
	}
	vendors := actions.BuiltinVendors()
	if p := winutil.FindBeside("vendors.yaml"); p != "" {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		if vendors, err = actions.LoadVendors(b); err != nil {
			return nil, fmt.Errorf("vendors.yaml : %w", err)
		}
	}
	ctx := &actions.Ctx{Context: c, Reg: winutil.SystemRegistry(), Sys: s, Paths: s.Paths(), Opts: opts, Now: time.Now(), Admin: winutil.IsAdmin(),
		Trash: trash(s), Vendors: vendors, Logf: c.Logf}
	if c.Out != nil {
		ctx.RegDir = c.Out.Path(cli.ArtefactsDir, "reg")
	}
	return ctx, nil
}

func buildPlan(c *cli.Context, ctx *actions.Ctx) (*safety.Plan, error) {
	if f := c.Opts.String("plan"); f != "" {
		p, err := safety.LoadPlan(f)
		if err != nil {
			return nil, err
		}
		if p.Tool != "purge" {
			return nil, fmt.Errorf("%s n'est pas un plan de Purge", f)
		}
		if p.Host != "" && !strings.EqualFold(p.Host, c.Host.Name) {
			return nil, fmt.Errorf("plan établi sur %s, poste courant %s : refaire la simulation", p.Host, c.Host.Name)
		}
		return p, nil
	}
	c.Progress(10, "analyse")
	p := actions.BuildPlan(ctx)
	p.Host = c.Host.Name
	switch sel := c.Opts.String("select"); {
	case sel != "":
		actions.Select(p, strings.Split(sel, ","))
	case ctx.Opts.Cadastre != "":
		// Sélection Cadastre : seules ses actions sont cochées (l'utilisateur
		// a choisi ces éléments dans Cadastre ; le profil n'ajoute rien).
		actions.Select(p, []string{"cadastre.*"})
	}
	return p, nil
}

// PlanData est le contenu de result.json → data pour « plan ».
type PlanData struct {
	Plan   *safety.Plan    `json:"plan"`
	Totals safety.Totals   `json:"totaux"`
	Report *actions.Report `json:"execution,omitempty"`
}

func runPlan(c *cli.Context) (*cli.Outcome, error) {
	ctx, err := newCtx(c)
	if err != nil {
		return nil, err
	}
	p, err := buildPlan(c, ctx)
	if err != nil {
		return nil, err
	}
	if err := p.Save(c.Out.Path("plan.json")); err != nil {
		return nil, err
	}
	return planOutcome(c, p, ctx.Gaps()), nil
}

func planOutcome(c *cli.Context, p *safety.Plan, gaps []suite.Gap) *cli.Outcome {
	tot := p.Totals()
	sum := []suite.Text{
		suite.T3(fmt.Sprintf("%d action(s) possibles, %d cochée(s) (profil %s)", len(p.Actions), tot.Count, p.Profile), fmt.Sprintf("%d mogelijke actie(s), %d geselecteerd (profiel %s)", len(p.Actions), tot.Count, p.Profile), fmt.Sprintf("%d possible action(s), %d selected (profile %s)", len(p.Actions), tot.Count, p.Profile)),
		suite.T("Espace récupérable (cochées) : "+safety.HumanSize(tot.Size), "Recoverable space (selected): "+safety.HumanSize(tot.Size)),
		suite.T3(fmt.Sprintf("Risque maximal : %s ; %d action(s) irréversible(s)", c.Tool.Bundle.T("fr", "risk."+string(tot.MaxRisk)), tot.Irreversible), fmt.Sprintf("Maximaal risico: %s; %d onomkeerbare actie(s)", c.Tool.Bundle.T("en", "risk."+string(tot.MaxRisk)), tot.Irreversible), fmt.Sprintf("Maximum risk: %s; %d irreversible action(s)", c.Tool.Bundle.T("en", "risk."+string(tot.MaxRisk)), tot.Irreversible)),
	}
	if tot.RestorePoint {
		sum = append(sum, suite.T3("Un point de restauration sera créé avant l'exécution", "Vóór de uitvoering wordt een herstelpunt gemaakt", "A restore point will be created before execution"))
	}
	return &cli.Outcome{Status: suite.StatusOK, Profile: p.Profile, Summary: sum, Findings: planFindings(p), Gaps: gaps, Reboot: false,
		Data: PlanData{Plan: p, Totals: tot}, Report: planReport(c.Lang, p, nil)}
}

func riskSeverity(r cli.Risk) suite.Severity {
	switch r {
	case cli.RiskHigh:
		return suite.SevHigh
	case cli.RiskMedium:
		return suite.SevMedium
	case cli.RiskLow:
		return suite.SevLow
	}
	return suite.SevInfo
}

func planFindings(p *safety.Plan) []suite.Finding {
	var out []suite.Finding
	for _, a := range p.SelectedActions() {
		f := suite.Finding{ID: "purge:" + a.ID, Severity: riskSeverity(a.Risk), Title: a.Title, Link: "purge:" + a.Kind}
		if a.Size > 0 {
			f.Title = suite.T(a.Title.FR+" ("+safety.HumanSize(a.Size)+")", a.Title.EN+" ("+safety.HumanSize(a.Size)+")")
		}
		out = append(out, f)
	}
	return out
}

func runApply(c *cli.Context) (*cli.Outcome, error) {
	ctx, err := newCtx(c)
	if err != nil {
		return nil, err
	}
	p, err := buildPlan(c, ctx)
	if err != nil {
		return nil, err
	}
	actions.Scope(p, c.Opts.String("scope"))
	if err := p.Save(c.Out.Path("plan.json")); err != nil {
		return nil, err
	}
	if !c.Apply() {
		return planOutcome(c, p, ctx.Gaps()), nil
	}
	if len(p.SelectedActions()) == 0 {
		o := planOutcome(c, p, ctx.Gaps())
		o.Summary = append(o.Summary, suite.T3("Aucune action cochée : rien à faire.", "Geen actie geselecteerd: niets te doen.", "No action selected: nothing to do."))
		return o, nil
	}
	j, err := safety.NewJournal("purge", c.Out.Path(cli.JournalFile), historyPath(ctx.Sys))
	if err != nil {
		return nil, err
	}
	ctx.Journal = j
	c.Progress(20, "exécution")
	rep, err := actions.Execute(ctx, p, c.Opts.Bool("no-restore-point"))
	if err != nil {
		return nil, err
	}
	var findings []suite.Finding
	for _, r := range rep.Results {
		if r.Status != actions.Done {
			sev := suite.SevHigh
			if r.Status == actions.Skipped {
				sev = suite.SevMedium
			}
			findings = append(findings, suite.Finding{ID: "purge:" + r.ID, Severity: sev, Title: suite.T(r.Title.FR+" : "+r.Error, r.Title.EN+": "+r.Error)})
		}
	}
	st := rep.Status()
	if c.Err() != nil {
		st = suite.StatusPartial
	}
	return &cli.Outcome{Status: st, Reboot: rep.Reboot, Profile: p.Profile, Summary: rep.Summary(), Findings: findings, Gaps: ctx.Gaps(),
		Data: PlanData{Plan: p, Totals: p.Totals(), Report: rep}, Report: planReport(c.Lang, p, rep)}, nil
}

func runUndo(c *cli.Context) (*cli.Outcome, error) {
	if len(c.Opts.Args) != 1 {
		return nil, fmt.Errorf("undo <id> : identifiant d'entrée attendu (voir « purge history »)")
	}
	ctx, err := newCtx(c)
	if err != nil {
		return nil, err
	}
	it, err := safety.FindHistory(historyPath(ctx.Sys), c.Opts.Args[0])
	if err != nil {
		return nil, err
	}
	desc := suite.T3(fmt.Sprintf("%s — %s (%s)", it.Action, it.Target, it.Detail), fmt.Sprintf("%s — %s (%s)", it.Action, it.Target, it.Detail), fmt.Sprintf("%s — %s (%s)", it.Action, it.Target, it.Detail))
	switch {
	case it.Undone:
		return nil, fmt.Errorf("entrée %s déjà annulée", it.ID)
	case !it.Reversible:
		return nil, fmt.Errorf("entrée %s irréversible", it.ID)
	case !c.Apply():
		return &cli.Outcome{Summary: []suite.Text{suite.T("Annulation simulée : "+desc.FR, "Simulated undo: "+desc.EN)}, Data: it}, nil
	}
	j, err := safety.NewJournal("purge", c.Out.Path(cli.JournalFile), historyPath(ctx.Sys))
	if err != nil {
		return nil, err
	}
	if err := actions.Undo(ctx, it.Entry); err != nil {
		return nil, err
	}
	if _, err := j.Record(safety.Entry{Action: "undo", Target: it.Target, Status: safety.EntryUndone, Ref: it.ID, Detail: "annulation de " + it.Action}); err != nil {
		return nil, err
	}
	return &cli.Outcome{Summary: []suite.Text{suite.T("Annulé : "+desc.FR, "Undone: "+desc.EN)}, Data: it}, nil
}

func runHistory(c *cli.Context) (*cli.Outcome, error) {
	items, err := safety.History(historyPath(newSys()))
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	for _, it := range items {
		state := "irréversible"
		switch {
		case it.Undone:
			state = "annulée"
		case it.Reversible:
			state = "annulable"
		}
		fmt.Fprintf(&b, "%s  %s  %-12s %-24s %s %s\n", it.ID, it.Time.Local().Format("02/01 15:04"), state, it.Action, it.Target, it.Error)
	}
	if items == nil {
		items = []safety.HistoryItem{}
	}
	return &cli.Outcome{Text: b.String(), Data: items}, nil
}

func runTrash(c *cli.Context) (*cli.Outcome, error) {
	s := newSys()
	tr := trash(s)
	args := c.Opts.Args
	if len(args) == 0 || args[0] == "list" {
		items, err := tr.List()
		if err != nil {
			return nil, err
		}
		var b strings.Builder
		for _, it := range items {
			fmt.Fprintf(&b, "%s  %-10s expire le %s  %s ← %s\n", it.ID, safety.HumanSize(it.Size), it.Expires.Local().Format("02/01/2006"), it.Label, it.Original)
		}
		if items == nil {
			items = []safety.TrashItem{}
		}
		return &cli.Outcome{Text: b.String(), Data: items}, nil
	}
	j, err := safety.NewJournal("purge", historyPath(s))
	if err != nil {
		return nil, err
	}
	var ids []string
	switch args[0] {
	case "restore", "delete":
		if len(args) != 2 {
			return nil, fmt.Errorf("trash %s <id>", args[0])
		}
		ids = []string{args[1]}
	case "purge-expired":
		exp, err := tr.Expired(time.Now())
		if err != nil {
			return nil, err
		}
		for _, it := range exp {
			ids = append(ids, it.ID)
		}
	default:
		return nil, fmt.Errorf("trash : list, restore, delete ou purge-expired")
	}
	if !c.Apply() {
		return &cli.Outcome{Text: fmt.Sprintf("simulation : %s %s\n", args[0], strings.Join(ids, ", ")), Data: ids}, nil
	}
	var b strings.Builder
	for _, id := range ids {
		var err error
		if args[0] == "restore" {
			_, err = tr.Restore(id)
		} else {
			err = tr.Delete(id)
		}
		e := safety.Entry{Action: "trash." + args[0], Target: id, Status: safety.EntryDone}
		if err != nil {
			e.Status, e.Error = safety.EntryFailed, err.Error()
		}
		j.Record(e)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&b, "%s : %s\n", args[0], id)
	}
	return &cli.Outcome{Text: b.String(), Data: ids}, nil
}

func main() {
	os.Exit(newTool().Main(os.Args[1:]))
}
