// Package interventions : les interventions guidées d'Établi (scénarios en
// plusieurs étapes et plusieurs sessions : capture/restauration Baluchon,
// Purge confirmée, redémarrage, réinstallation, PV de remise, fiche ticket).
// Depuis la réorganisation des suites, c'est une extension de l'édition
// Intervention du moteur de console commun : « etabli interventions … »
// (sans argument : sa fenêtre).
package interventions

import (
	"embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/maxb1906/etabli/interventions/internal/deliver"
	"github.com/maxb1906/etabli/interventions/internal/scenario"
	"github.com/maxb1906/etabli/interventions/internal/tools"
	"github.com/maxb1906/socle/v2/cli"
	i18n "github.com/maxb1906/socle/v2/i18n/named"
	"github.com/maxb1906/socle/v2/suite"
	"github.com/maxb1906/socle/v2/winutil"
)

// Version est fixée par la console (édition Intervention).
var Version = "dev"

//go:embed locales/*.json
var locales embed.FS

// runner est remplaçable dans les tests.
var runner tools.Runner = tools.ExecRunner{}

func toolsDir() string {
	if d := os.Getenv("ETABLI_TOOLS"); d != "" {
		return d
	}
	// outils\ à côté de la console ; repli sur le dossier de la console
	// (disposition à plat).
	dir := filepath.Join(winutil.ExeDir(), winutil.ToolsDirName)
	// Disposition du bundle (moteur commun) : outils\<arch>\*.exe.
	if st, err := os.Stat(filepath.Join(dir, runtime.GOARCH)); err == nil && st.IsDir() {
		return filepath.Join(dir, runtime.GOARCH)
	}
	if st, err := os.Stat(dir); err == nil && st.IsDir() {
		return dir
	}
	return winutil.ExeDir()
}

func newTool() *cli.Tool {
	t := &cli.Tool{
		Name: "interventions", Title: suite.T3("Établi — interventions guidées", "Établi — begeleide interventies", "Établi — guided interventions"), Version: Version, Schema: "etabli/1", Writes: true,
		Bundle: cli.NewBundle(i18n.Sub(locales, "locales")),
	}
	str := func(name, fr, en string) cli.FlagSpec {
		return cli.FlagSpec{Name: name, Kind: "string", Desc: suite.T(fr, en)}
	}
	t.Commands = []*cli.Command{
		{Name: "tools", Risk: cli.RiskNone, Admin: suite.AdminNo, Desc: suite.T3("Outils détectés et leur contrat", "Gedetecteerde hulpmiddelen en hun contract", "Detected tools and their contract"), Run: runTools},
		{Name: "scenarios", Risk: cli.RiskNone, Admin: suite.AdminNo, Desc: suite.T3("Scénarios disponibles", "Beschikbare scenario's", "Available scenarios"), Run: runScenarios},
		{Name: "new", Risk: cli.RiskNone, Admin: suite.AdminNo, Args: "<scenario> <dossier>",
			Desc: suite.T3("Ouvre une intervention dans un dossier (clé USB, partage)", "Opent een interventie in een map (USB-stick, share)", "Opens an intervention in a folder (USB key, share)"),
			Flags: []cli.FlagSpec{str("technicien", "technicien", "technician"), str("utilisateur", "utilisateur", "user"), str("ticket", "n° de ticket", "ticket #"),
				str("symptome", "symptôme décrit par l'utilisateur", "symptom described by the user")},
			Run: runNew},
		{Name: "status", Risk: cli.RiskNone, Admin: suite.AdminNo, Args: "<dossier>", Desc: suite.T3("État d'une intervention", "Status van de interventie", "Intervention status"), Run: runStatus},
		{Name: "step", Writes: true, Risk: cli.RiskHigh, Admin: suite.AdminRecommended, Args: "<dossier> <étape|next>",
			Desc: suite.T3("Exécute une étape (les étapes qui modifient le poste exigent --apply)", "Voert een stap uit (stappen die de pc wijzigen vereisen --apply)", "Runs a step (steps that change the computer require --apply)"),
			Flags: []cli.FlagSpec{str("archive", "archive Baluchon à restaurer", "Baluchon archive to restore"),
				str("passphrase-file", "fichier de la phrase de passe Baluchon", "Baluchon passphrase file"),
				{Name: "no-restore-point", Kind: "bool", Desc: suite.T3("Purge : continuer sans point de restauration", "Purge: doorgaan zonder herstelpunt", "Purge: continue without restore point")}},
			Run: runStep},
		{Name: "deliver", Output: true, Risk: cli.RiskNone, Admin: suite.AdminNo, Args: "<dossier>",
			Desc: suite.T3("Produit fiche ticket, PV de remise, index et manifeste global SHA-256", "Maakt ticketfiche, overdrachtsrapport, index en globaal SHA-256-manifest", "Produces ticket sheet, handover report, index and global SHA-256 manifest"), Run: runDeliver},
		{Name: "verify", Risk: cli.RiskNone, Admin: suite.AdminNo, Args: "<dossier>", Desc: suite.T3("Vérifie le manifeste global d'un dossier", "Controleert het globale manifest van een map", "Verifies the global manifest of a folder"), Run: runVerify},
	}
	t.GUI = func(lang string) int { return runGUI(t, lang) }
	return t
}

func runTools(c *cli.Context) (*cli.Outcome, error) {
	list := tools.Discover(c, toolsDir())
	var b strings.Builder
	st := suite.StatusOK
	for _, x := range list {
		state := "OK " + x.Info.Version
		if !x.Present || !x.Compatible {
			state = x.Error
			st = suite.StatusWarn
		}
		fmt.Fprintf(&b, "%-10s %s\n", x.Name, state)
	}
	return &cli.Outcome{Status: st, Text: b.String(), Data: list}, nil
}

func runScenarios(c *cli.Context) (*cli.Outcome, error) {
	var b strings.Builder
	for _, s := range scenario.All() {
		fmt.Fprintf(&b, "%-18s %s — %s\n", s.ID, s.Title.In(c.Lang), s.Desc.In(c.Lang))
	}
	return &cli.Outcome{Text: b.String(), Data: scenario.All()}, nil
}

func runNew(c *cli.Context) (*cli.Outcome, error) {
	if len(c.Opts.Args) != 2 {
		return nil, errors.New("new <scenario> <dossier>")
	}
	iv, err := scenario.New(c.Opts.Args[1], c.Opts.Args[0], time.Now())
	if err != nil {
		return nil, err
	}
	iv.Technician, iv.User, iv.Ticket, iv.Symptom = c.Opts.String("technicien"), c.Opts.String("utilisateur"), c.Opts.String("ticket"), c.Opts.String("symptome")
	if c.Opts.Profile != "" {
		iv.Profile = c.Opts.Profile
	}
	if err := iv.Save(); err != nil {
		return nil, err
	}
	return &cli.Outcome{Text: statusText(iv, c.Lang), Data: iv}, nil
}

func statusText(iv *scenario.Intervention, lang string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s — %s (%s)\n", iv.Title.In(lang), iv.Ticket, iv.Dir)
	for _, s := range iv.Steps {
		fmt.Fprintf(&b, "  [%-7s] %-20s %-8s %s %s\n", s.Status, s.ID, s.Machine, s.Title.In(lang), s.Error)
	}
	return b.String()
}

func runStatus(c *cli.Context) (*cli.Outcome, error) {
	if len(c.Opts.Args) != 1 {
		return nil, errors.New("status <dossier>")
	}
	iv, err := scenario.Load(c.Opts.Args[0])
	if err != nil {
		return nil, err
	}
	return &cli.Outcome{Text: statusText(iv, c.Lang), Data: iv}, nil
}

func runStep(c *cli.Context) (*cli.Outcome, error) {
	if len(c.Opts.Args) != 2 {
		return nil, errors.New("step <dossier> <étape|next>")
	}
	iv, err := scenario.Load(c.Opts.Args[0])
	if err != nil {
		return nil, err
	}
	id := c.Opts.Args[1]
	if id == "next" {
		n := iv.Next()
		if n == nil {
			return &cli.Outcome{Text: "Toutes les étapes sont faites.\n", Data: iv}, nil
		}
		id = n.ID
	}
	in := scenario.Inputs{Profile: c.Opts.Profile, Confirm: c.Opts.Apply, AllowNoRP: c.Opts.Bool("no-restore-point"), Archive: c.Opts.String("archive"), Lang: c.Lang, Host: c.Host.Name}
	if f := c.Opts.String("passphrase-file"); f != "" {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		in.Passphrase = strings.TrimRight(string(b), "\r\n")
	} else {
		in.Passphrase = os.Getenv("BALUCHON_PASSPHRASE")
	}
	err = iv.Run(c, id, tools.Discover(c, toolsDir()), runner, in)
	if errors.Is(err, scenario.ErrNeedConfirm) {
		return &cli.Outcome{Status: suite.StatusOK, Text: "Simulation : l'étape " + id + " modifie le poste ; relancer avec --apply après lecture du plan.\n", Data: iv}, nil
	}
	if err != nil {
		return &cli.Outcome{Status: suite.StatusFail, Text: statusText(iv, c.Lang), Data: iv}, err
	}
	return &cli.Outcome{Text: statusText(iv, c.Lang), Data: iv}, nil
}

func runDeliver(c *cli.Context) (*cli.Outcome, error) {
	if len(c.Opts.Args) != 1 {
		return nil, errors.New("deliver <dossier>")
	}
	iv, err := scenario.Load(c.Opts.Args[0])
	if err != nil {
		return nil, err
	}
	files, err := deliver.Build(iv, c.Lang, Version)
	if err != nil {
		return nil, err
	}
	ticket, md := deliver.Ticket(iv, c.Lang)
	st := suite.StatusOK
	for _, s := range iv.Steps {
		if s.Status == scenario.Failed {
			st = suite.StatusFail
		} else if s.Status == scenario.Todo {
			st = cli.Worst(st, suite.StatusWarn)
		}
	}
	sum := []suite.Text{suite.T("Livrables écrits dans "+iv.Dir, "Deliverables written to "+iv.Dir)}
	return &cli.Outcome{Status: st, Summary: sum, Data: files, Report: ticket, Markdown: md}, nil
}

func runVerify(c *cli.Context) (*cli.Outcome, error) {
	if len(c.Opts.Args) != 1 {
		return nil, errors.New("verify <dossier>")
	}
	bad, err := deliver.Verify(c.Opts.Args[0])
	if err != nil {
		return nil, err
	}
	if len(bad) > 0 {
		return &cli.Outcome{Status: suite.StatusFail, Text: "Fichiers modifiés ou absents :\n  " + strings.Join(bad, "\n  ") + "\n", Data: bad}, nil
	}
	return &cli.Outcome{Text: "Dossier intègre (manifeste global vérifié).\n", Data: []string{}}, nil
}

// Main exécute les interventions guidées (args sans le mot « interventions »)
// et renvoie le code de sortie.
func Main(args []string) int { return newTool().Main(args) }
