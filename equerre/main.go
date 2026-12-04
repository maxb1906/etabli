// Équerre — vérification de conformité d'un poste avant sa remise à
// l'utilisateur (lecture seule), à partir d'un profil YAML de cahier des
// charges. Produit un PV de remise et un code 0/1/2 exploitable en fin de
// séquence MDT, SCCM, Autopilot ou RMM.
package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/maxb1906/etabli/equerre/internal/checks"
	"github.com/maxb1906/etabli/equerre/internal/engine"
	"github.com/maxb1906/etabli/equerre/internal/probe"
	"github.com/maxb1906/etabli/equerre/internal/pv"
	"github.com/maxb1906/etabli/equerre/profiles"
	"github.com/maxb1906/socle/v2/cli"
	i18n "github.com/maxb1906/socle/v2/i18n/named"
	"github.com/maxb1906/socle/v2/suite"
	"github.com/maxb1906/socle/v2/winutil"
)

var version = "dev"

//go:embed locales/*.json
var locales embed.FS

// newProbe est remplaçable dans les tests.
var newProbe = probe.New

var handoverFlags = []cli.FlagSpec{
	{Name: "technicien", Kind: "string", Desc: suite.T3("nom du technicien (PV)", "naam van de technicus (rapport)", "technician name (report)")},
	{Name: "utilisateur", Kind: "string", Desc: suite.T3("utilisateur destinataire (PV)", "ontvangende gebruiker (rapport)", "receiving user (report)")},
	{Name: "ticket", Kind: "string", Desc: suite.T3("numéro de ticket (PV)", "ticketnummer (rapport)", "ticket number (report)")},
}

func newTool() *cli.Tool {
	t := &cli.Tool{
		Name: "equerre", Title: suite.T3("Équerre", "Équerre", "Équerre"), Version: version, Schema: "equerre/1",
		Suite:  suiteSpec,
		Bundle: cli.NewBundle(i18n.Sub(locales, "locales")),
	}
	t.Commands = []*cli.Command{
		{
			Name: "check", Output: true, Risk: cli.RiskNone, Admin: suite.AdminRecommended,
			Desc: suite.T3("Vérifie le poste selon le profil (--profile) et produit le PV", "Controleert de pc aan de hand van het profiel (--profile) en maakt het rapport", "Checks the computer against the profile (--profile) and produces the report"),
			Flags: append([]cli.FlagSpec{
				{Name: "only", Kind: "string", Desc: suite.T3("contrôles à exécuter (identifiants ou motifs séparés par des virgules)", "uit te voeren controles (id's of patronen, gescheiden door komma's)", "checks to run (comma-separated ids or patterns)")},
				{Name: "retry", Kind: "string", Desc: suite.T3("result.json précédent : relance seulement les écarts", "vorige result.json: alleen de afwijkingen opnieuw controleren", "previous result.json: rerun failed checks only")},
			}, handoverFlags...),
			Run: runCheck,
		},
		{
			Name: "pv", Output: true, Risk: cli.RiskNone, Admin: suite.AdminNo,
			Desc:  suite.T3("Régénère le PV à partir d'un result.json (--from) avec les noms et le ticket", "Maakt het rapport opnieuw uit een result.json (--from) met namen en ticket", "Regenerates the report from a result.json (--from) with names and ticket"),
			Flags: append([]cli.FlagSpec{{Name: "from", Kind: "string", Desc: suite.T3("result.json d'Équerre", "result.json van Équerre", "Équerre result.json")}}, handoverFlags...),
			Run:   runPV,
		},
		{
			Name: "profiles", Risk: cli.RiskNone, Admin: suite.AdminNo,
			Desc: suite.T3("Liste les profils disponibles", "Toont de beschikbare profielen", "Lists available profiles"), Run: runProfiles,
		},
		{
			Name: "validate", Risk: cli.RiskNone, Admin: suite.AdminNo,
			Desc: suite.T3("Valide un profil (--profile) et affiche les contrôles résolus", "Valideert een profiel (--profile) en toont de opgeloste controles", "Validates a profile (--profile) and shows resolved checks"), Run: runValidate,
		},
		{
			Name: "fix", Output: true, Writes: true, Risk: cli.RiskMedium, Admin: suite.AdminRequired, Run: runFix,
			Desc: suite.T3("Corrige les écarts simples d'un result.json (--from) sous garde-fou (simulation sans --apply)", "Corrigeert eenvoudige afwijkingen uit een result.json (--from) met vangnet (simulatie zonder --apply)", "Fixes simple deviations from a result.json (--from) under safeguards (simulation without --apply)"),
			Flags: []cli.FlagSpec{
				{Name: "from", Kind: "string", Desc: suite.T3("result.json d'Équerre", "result.json van Équerre", "Équerre result.json")},
				{Name: "only", Kind: "string", Desc: suite.T3("clés des contrôles à corriger (virgules)", "sleutels van de te corrigeren controles (komma's)", "keys of checks to fix (commas)")},
				{Name: "no-restore-point", Kind: "bool", Desc: suite.T3("continuer sans point de restauration", "doorgaan zonder herstelpunt", "continue without a restore point")},
			},
		},
		{
			Name: "undo", Args: "<dossier d'une exécution fix>", Output: true, Writes: true, Risk: cli.RiskMedium, Admin: suite.AdminRequired, Run: runUndo,
			Desc: suite.T3("Remet l'état relevé par fix (simulation sans --apply)", "Herstelt de door fix vastgelegde toestand (simulatie zonder --apply)", "Restores the state recorded by fix (simulation without --apply)"),
		},
		{
			Name: "catalog", Risk: cli.RiskNone, Admin: suite.AdminNo,
			Desc: suite.T3("Catalogue des contrôles et de leurs paramètres", "Catalogus van de controles en hun parameters", "Catalogue of checks and their parameters"), Run: runCatalog,
		},
	}
	t.GUI = func(lang string) int { return runGUI(t, lang) }
	return t
}

func handover(c *cli.Context) pv.Handover {
	return pv.Handover{Technicien: c.Opts.String("technicien"), Utilisateur: c.Opts.String("utilisateur"), Ticket: c.Opts.String("ticket"), Date: time.Now()}
}

// profileDirs sont les dossiers où chercher des profils.
func profileDirs() []string {
	exe, suite := winutil.ExeDir(), winutil.SuiteDir()
	return []string{filepath.Join(suite, "profils"), filepath.Join(exe, "profils"), filepath.Join(suite, "profiles"), exe}
}

func loadProfile(ref string) (*profiles.Profile, error) {
	if ref == "" {
		return nil, fmt.Errorf("--profile requis (fichier YAML ou nom d'un exemple : %s)", strings.Join(exampleNames(), ", "))
	}
	if _, err := os.Stat(ref); err != nil {
		for _, d := range profileDirs() {
			for _, cand := range []string{filepath.Join(d, ref), filepath.Join(d, ref+".yaml")} {
				if _, err := os.Stat(cand); err == nil {
					ref = cand
				}
			}
		}
	}
	return profiles.Load(ref)
}

func exampleNames() []string {
	var out []string
	for _, e := range profiles.List() {
		if e.Builtin {
			out = append(out, e.Ref)
		}
	}
	return out
}

func readData(path string) (*pv.Data, error) {
	res, ex, err := cli.ReadResult(path)
	if err != nil {
		return nil, err
	}
	if res.Tool != "equerre" {
		return nil, fmt.Errorf("%s n'est pas un résultat d'Équerre", path)
	}
	var d pv.Data
	return &d, json.Unmarshal(ex.Data, &d)
}

func runCheck(c *cli.Context) (*cli.Outcome, error) {
	p, err := loadProfile(c.Opts.Profile)
	if err != nil {
		return nil, err
	}
	cat := checks.Catalog()
	if probs := cat.Validate(p); len(probs) > 0 {
		return nil, fmt.Errorf("profil invalide :\n  %s", strings.Join(probs, "\n  "))
	}
	opts := engine.Options{Progress: func(done, total int, label string) {
		c.Progress(done*100/total, label)
		c.Logf("[%d/%d] %s", done, total, label)
	}}
	if only := c.Opts.String("only"); only != "" {
		opts.Only = strings.Split(only, ",")
	}
	var previous *pv.Data
	if r := c.Opts.String("retry"); r != "" {
		previous, err = readData(r)
		if err != nil {
			return nil, err
		}
		opts.Only = engine.FailedKeys(previous.Controles)
	}
	var rs []engine.CheckResult
	if previous == nil || len(opts.Only) > 0 { // rien à relancer si tout était conforme
		rs = engine.Run(c, cat, p, newProbe(), opts)
	}
	h := handover(c)
	if previous != nil {
		rs = engine.Merge(previous.Controles, rs)
		if h.Technicien == "" {
			h.Technicien, h.Utilisateur, h.Ticket = previous.Remise.Technicien, previous.Remise.Utilisateur, previous.Remise.Ticket
		}
	}
	return pv.Outcome(pv.NewData(p, rs, h, previous != nil), c.Lang), nil
}

func runPV(c *cli.Context) (*cli.Outcome, error) {
	from := c.Opts.String("from")
	if from == "" {
		return nil, fmt.Errorf("--from <result.json> requis")
	}
	d, err := readData(from)
	if err != nil {
		return nil, err
	}
	h := handover(c)
	if h.Technicien != "" {
		d.Remise.Technicien = h.Technicien
	}
	if h.Utilisateur != "" {
		d.Remise.Utilisateur = h.Utilisateur
	}
	if h.Ticket != "" {
		d.Remise.Ticket = h.Ticket
	}
	d.Remise.Date = time.Now()
	return pv.Outcome(d, c.Lang), nil
}

func runProfiles(c *cli.Context) (*cli.Outcome, error) {
	list := profiles.List(profileDirs()...)
	var b strings.Builder
	for _, e := range list {
		src := e.Ref
		if e.Builtin {
			src += " (embarqué)"
		}
		fmt.Fprintf(&b, "%-40s v%-3d %s\n", e.Profil, e.Version, src)
	}
	return &cli.Outcome{Text: b.String(), Data: list}, nil
}

func runValidate(c *cli.Context) (*cli.Outcome, error) {
	p, err := loadProfile(c.Opts.Profile)
	if err != nil {
		return nil, err
	}
	probs := checks.Catalog().Validate(p)
	var b strings.Builder
	fmt.Fprintf(&b, "%s v%d — signature : %s\n", p.Name, p.Version, p.Signature)
	for _, s := range p.Chain {
		fmt.Fprintf(&b, "  %s  %s\n", s.SHA256, s.Path)
	}
	for _, ctl := range p.Controls {
		fmt.Fprintf(&b, "  [%-13s] %s %s\n", ctl.Gravite, ctl.ID, ctl.Nom)
	}
	st := suite.StatusOK
	for _, pr := range probs {
		fmt.Fprintf(&b, "ERREUR : %s\n", pr)
		st = suite.StatusError
	}
	return &cli.Outcome{Status: st, Text: b.String(), Data: map[string]any{"profil": p, "problemes": probs}}, nil
}

// CatalogEntry décrit un contrôle pour la GUI et --json.
type CatalogEntry struct {
	ID     string            `json:"id"`
	Family string            `json:"family"`
	Title  suite.Text        `json:"title"`
	Params []engine.ParamDef `json:"params"`
}

func catalogEntries() []CatalogEntry {
	cat := checks.Catalog()
	var out []CatalogEntry
	for _, d := range cat {
		out = append(out, CatalogEntry{ID: d.ID, Family: d.Family, Title: d.Title, Params: d.Params})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func runCatalog(c *cli.Context) (*cli.Outcome, error) {
	entries := catalogEntries()
	var b strings.Builder
	for _, e := range entries {
		fmt.Fprintf(&b, "%-26s %s\n", e.ID, e.Title.In(c.Lang))
		for _, p := range e.Params {
			req := ""
			if p.Required {
				req = " *"
			}
			fmt.Fprintf(&b, "    %-16s %-7s %s%s\n", p.Name, p.Kind, p.Desc.In(c.Lang), req)
		}
	}
	return &cli.Outcome{Text: b.String(), Data: entries}, nil
}

func main() {
	os.Exit(newTool().Main(os.Args[1:]))
}
