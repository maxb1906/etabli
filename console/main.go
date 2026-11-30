// Établi — console de la suite « Poste Utilisateur, Dépannage Support &
// Migration ». Détecte les outils posés à côté d'elle, lit leur --contract,
// déroule les scénarios (état repris depuis le dossier d'intervention) et
// produit fiche ticket, PV de remise et dossier d'intervention.
package main

import (
	"embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/maxb1906/etabli/console/internal/deliver"
	"github.com/maxb1906/etabli/console/internal/scenario"
	"github.com/maxb1906/etabli/console/internal/tools"
	"github.com/maxb1906/etabli/pkg/cli"
	"github.com/maxb1906/etabli/pkg/contract"
	"github.com/maxb1906/etabli/pkg/i18n"
	"github.com/maxb1906/etabli/pkg/winutil"
)

var version = "dev"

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
	if st, err := os.Stat(dir); err == nil && st.IsDir() {
		return dir
	}
	return winutil.ExeDir()
}

func newTool() *cli.Tool {
	t := &cli.Tool{
		Name: "etabli", Title: contract.T("Établi", "Établi"), Version: version, Schema: "etabli/1", Writes: true,
		Bundle: i18n.MustNew(i18n.Sub(locales, "locales")),
	}
	str := func(name, fr, en string) contract.FlagSpec {
		return contract.FlagSpec{Name: name, Kind: "string", Desc: contract.T(fr, en)}
	}
	t.Commands = []*cli.Command{
		{Name: "tools", Risk: contract.RiskNone, Admin: contract.AdminNo, Desc: contract.T("Outils détectés et leur contrat", "Detected tools and their contract"), Run: runTools},
		{Name: "scenarios", Risk: contract.RiskNone, Admin: contract.AdminNo, Desc: contract.T("Scénarios disponibles", "Available scenarios"), Run: runScenarios},
		{Name: "new", Risk: contract.RiskNone, Admin: contract.AdminNo, Args: "<scenario> <dossier>",
			Desc: contract.T("Ouvre une intervention dans un dossier (clé USB, partage)", "Opens an intervention in a folder (USB key, share)"),
			Flags: []contract.FlagSpec{str("technicien", "technicien", "technician"), str("utilisateur", "utilisateur", "user"), str("ticket", "n° de ticket", "ticket #"),
				str("symptome", "symptôme décrit par l'utilisateur", "symptom described by the user")},
			Run: runNew},
		{Name: "status", Risk: contract.RiskNone, Admin: contract.AdminNo, Args: "<dossier>", Desc: contract.T("État d'une intervention", "Intervention status"), Run: runStatus},
		{Name: "step", Writes: true, Risk: contract.RiskHigh, Admin: contract.AdminRecommended, Args: "<dossier> <étape|next>",
			Desc: contract.T("Exécute une étape (les étapes qui modifient le poste exigent --apply)", "Runs a step (steps that change the computer require --apply)"),
			Flags: []contract.FlagSpec{str("archive", "archive Baluchon à restaurer", "Baluchon archive to restore"),
				str("passphrase-file", "fichier de la phrase de passe Baluchon", "Baluchon passphrase file"),
				{Name: "no-restore-point", Kind: "bool", Desc: contract.T("Purge : continuer sans point de restauration", "Purge: continue without restore point")}},
			Run: runStep},
		{Name: "deliver", Output: true, Risk: contract.RiskNone, Admin: contract.AdminNo, Args: "<dossier>",
			Desc: contract.T("Produit fiche ticket, PV de remise, index et manifeste global SHA-256", "Produces ticket sheet, handover report, index and global SHA-256 manifest"), Run: runDeliver},
		{Name: "verify", Risk: contract.RiskNone, Admin: contract.AdminNo, Args: "<dossier>", Desc: contract.T("Vérifie le manifeste global d'un dossier", "Verifies the global manifest of a folder"), Run: runVerify},
	}
	t.GUI = func(lang string) int { return runGUI(t, lang) }
	return t
}

func runTools(c *cli.Context) (*cli.Outcome, error) {
	list := tools.Discover(c, toolsDir())
	var b strings.Builder
	st := contract.StatusOK
	for _, x := range list {
		state := "OK " + x.Info.Version
		if !x.Present || !x.Compatible {
			state = x.Error
			st = contract.StatusWarn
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
		return &cli.Outcome{Status: contract.StatusOK, Text: "Simulation : l'étape " + id + " modifie le poste ; relancer avec --apply après lecture du plan.\n", Data: iv}, nil
	}
	if err != nil {
		return &cli.Outcome{Status: contract.StatusFail, Text: statusText(iv, c.Lang), Data: iv}, err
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
	files, err := deliver.Build(iv, c.Lang, version)
	if err != nil {
		return nil, err
	}
	ticket, md := deliver.Ticket(iv, c.Lang)
	st := contract.StatusOK
	for _, s := range iv.Steps {
		if s.Status == scenario.Failed {
			st = contract.StatusFail
		} else if s.Status == scenario.Todo {
			st = contract.Worst(st, contract.StatusWarn)
		}
	}
	sum := []contract.Text{contract.T("Livrables écrits dans "+iv.Dir, "Deliverables written to "+iv.Dir)}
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
		return &cli.Outcome{Status: contract.StatusFail, Text: "Fichiers modifiés ou absents :\n  " + strings.Join(bad, "\n  ") + "\n", Data: bad}, nil
	}
	return &cli.Outcome{Text: "Dossier intègre (manifeste global vérifié).\n", Data: []string{}}, nil
}

func main() {
	os.Exit(newTool().Main(os.Args[1:]))
}
