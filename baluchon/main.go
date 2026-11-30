// Baluchon — capture et restauration du profil d'un utilisateur dans une
// archive unique, chiffrée et vérifiable (.baluchon). La restauration est
// simulée par défaut et n'écrit qu'avec --apply (ou la confirmation de
// l'interface).
package main

import (
	"bufio"
	"embed"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/maxb1906/etabli/baluchon/internal/archive"
	"github.com/maxb1906/etabli/baluchon/internal/items"
	"github.com/maxb1906/etabli/baluchon/internal/model"
	"github.com/maxb1906/etabli/baluchon/internal/sys"
	"github.com/maxb1906/etabli/pkg/cli"
	"github.com/maxb1906/etabli/pkg/contract"
	"github.com/maxb1906/etabli/pkg/i18n"
	"github.com/maxb1906/etabli/pkg/safety"
	"github.com/maxb1906/etabli/pkg/winutil"
)

var version = "dev"

//go:embed locales/*.json
var locales embed.FS

// newSys est remplaçable dans les tests.
var newSys = sys.New

// guiPassphrase est renseignée par l'interface (jamais passée en argument
// de ligne de commande, jamais journalisée).
var guiPassphrase string

var passFlags = []contract.FlagSpec{
	{Name: "passphrase-file", Kind: "string", Desc: contract.T("fichier contenant la phrase de passe (sinon BALUCHON_PASSPHRASE ou --passphrase-stdin)", "file containing the passphrase (otherwise BALUCHON_PASSPHRASE or --passphrase-stdin)")},
	{Name: "passphrase-stdin", Kind: "bool", Desc: contract.T("lire la phrase de passe sur l'entrée standard", "read the passphrase from standard input")},
}

var userFlag = contract.FlagSpec{Name: "user", Kind: "string", Desc: contract.T("autre profil du poste (SID ou nom, administrateur requis)", "another profile on the computer (SID or name, administrator required)")}
var itemsFlag = contract.FlagSpec{Name: "items", Kind: "string", Desc: contract.T("catégories, séparées par des virgules (défaut : sélection recommandée)", "categories, comma-separated (default: recommended selection)")}

func newTool() *cli.Tool {
	t := &cli.Tool{
		Name: "baluchon", Title: contract.T("Baluchon", "Baluchon"), Version: version, Schema: "baluchon/1", Writes: true,
		Bundle: i18n.MustNew(i18n.Sub(locales, "locales")),
	}
	t.Commands = []*cli.Command{
		{Name: "detect", Output: true, Risk: contract.RiskNone, Admin: contract.AdminNo, Flags: []contract.FlagSpec{userFlag},
			Desc: contract.T("Détecte ce qui peut être capturé (catégories, tailles, applis ouvertes)", "Detects what can be captured (categories, sizes, open apps)"), Run: runDetect},
		{Name: "capture", Output: true, Risk: contract.RiskLow, Admin: contract.AdminRecommended,
			Desc: contract.T("Capture le profil dans une archive chiffrée (--dest)", "Captures the profile into an encrypted archive (--dest)"),
			Flags: append([]contract.FlagSpec{
				{Name: "dest", Kind: "string", Desc: contract.T("dossier de l'archive (clé USB, partage…) ; défaut : dossier de sortie", "archive folder (USB key, share…); default: output folder")},
				itemsFlag, userFlag,
				{Name: "folders", Kind: "string", Desc: contract.T("dossiers supplémentaires, séparés par des virgules", "extra folders, comma-separated")},
				{Name: "team-key", Kind: "string", Desc: contract.T("clé publique age de l'équipe (séquestre de la phrase de passe)", "team age public key (passphrase escrow)")},
				{Name: "split-go", Kind: "int", Desc: contract.T("scinder en morceaux de N Go (FAT32 : 3)", "split into N GB parts (FAT32: 3)")},
				{Name: "max-file-go", Kind: "int", Desc: contract.T("taille maximale d'un fichier copié (défaut 4 Go)", "maximum size of a copied file (default 4 GB)")},
				{Name: "include-onedrive", Kind: "bool", Desc: contract.T("copier aussi les dossiers synchronisés par OneDrive", "also copy folders synchronised by OneDrive")},
			}, passFlags...),
			Run: runCapture},
		{Name: "inspect", Risk: contract.RiskNone, Admin: contract.AdminNo, Args: "<archive>",
			Desc: contract.T("Affiche le résumé en clair d'une archive (sans phrase de passe)", "Shows the clear summary of an archive (no passphrase)"), Run: runInspect},
		{Name: "verify", Risk: contract.RiskNone, Admin: contract.AdminNo, Args: "<archive>", Flags: append([]contract.FlagSpec{{Name: "identity", Kind: "string", Desc: contract.T("fichier de clé age de l'équipe", "team age key file")}}, passFlags...),
			Desc: contract.T("Vérifie l'intégrité complète (SHA-256 de chaque fichier)", "Verifies full integrity (SHA-256 of every file)"), Run: runVerify},
		{Name: "restore", Output: true, Writes: true, Risk: contract.RiskMedium, Admin: contract.AdminRecommended, Args: "<archive>",
			Desc: contract.T("Restaure une archive (simulation sans --apply)", "Restores an archive (simulation without --apply)"),
			Flags: append([]contract.FlagSpec{itemsFlag, userFlag,
				{Name: "conflict", Kind: "string", Desc: contract.T("fichier déjà présent : rename (défaut), keep ou overwrite", "file already present: rename (default), keep or overwrite")},
				{Name: "close-apps", Kind: "bool", Desc: contract.T("fermer les navigateurs ouverts avant la fusion des favoris", "close open browsers before merging bookmarks")},
				{Name: "identity", Kind: "string", Desc: contract.T("fichier de clé age de l'équipe (au lieu de la phrase de passe)", "team age key file (instead of the passphrase)")},
			}, passFlags...),
			Run: runRestore},
	}
	t.GUI = func(lang string) int { return runGUI(t, lang) }
	return t
}

// passphrase obtient la phrase de passe sans jamais la journaliser.
func passphrase(c *cli.Context, summary *archive.Summary) (string, error) {
	if id := c.Opts.String("identity"); id != "" && summary != nil {
		b, err := os.ReadFile(id)
		if err != nil {
			return "", err
		}
		return archive.RecoverPassphrase(*summary, string(b))
	}
	if guiPassphrase != "" {
		return guiPassphrase, nil
	}
	if f := c.Opts.String("passphrase-file"); f != "" {
		b, err := os.ReadFile(f)
		if err != nil {
			return "", err
		}
		return strings.TrimRight(string(b), "\r\n"), nil
	}
	if v := os.Getenv("BALUCHON_PASSPHRASE"); v != "" {
		return v, nil
	}
	if c.Opts.Bool("passphrase-stdin") {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && line == "" {
			return "", err
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	return "", errors.New("phrase de passe requise : --passphrase-file, BALUCHON_PASSPHRASE ou --passphrase-stdin")
}

func userCtx(c *cli.Context) (*items.Ctx, func(), error) {
	s := newSys()
	ctx := &items.Ctx{Context: c, Sys: s, Admin: winutil.IsAdmin(), Host: c.Host.Name, Logf: c.Logf, Progress: c.Progress}
	release := func() {}
	if u := c.Opts.String("user"); u != "" {
		user, rel, err := s.Open(u)
		if err != nil {
			return nil, nil, err
		}
		ctx.User, release = user, rel
	} else {
		user, err := s.Current()
		if err != nil {
			return nil, nil, err
		}
		ctx.User = user
	}
	return ctx, release, nil
}

func selection(c *cli.Context, ds []items.Detection) []string {
	if s := c.Opts.String("items"); s != "" {
		return strings.Split(s, ",")
	}
	return items.DefaultSelection(ds)
}

// DetectData est le contenu de result.json → data pour « detect ».
type DetectData struct {
	User       model.User        `json:"utilisateur"`
	Detections []items.Detection `json:"detections"`
	Selection  []string          `json:"selection"`
}

func runDetect(c *cli.Context) (*cli.Outcome, error) {
	ctx, release, err := userCtx(c)
	if err != nil {
		return nil, err
	}
	defer release()
	ds := items.DetectAll(ctx)
	d := DetectData{User: ctx.User, Detections: ds, Selection: items.DefaultSelection(ds)}
	var size int64
	for _, x := range ds {
		if x.Default && x.Available {
			size += x.Size
		}
	}
	sum := []contract.Text{contract.T(fmt.Sprintf("Profil %s : %d catégorie(s) recommandée(s), %s estimés", ctx.User.Name, len(d.Selection), safety.HumanSize(size)),
		fmt.Sprintf("Profile %s: %d recommended categorie(s), %s estimated", ctx.User.Name, len(d.Selection), safety.HumanSize(size)))}
	return &cli.Outcome{Summary: sum, Findings: detectFindings(ds), Data: d, Report: detectReport(c.Lang, d)}, nil
}

func detectFindings(ds []items.Detection) []contract.Finding {
	var out []contract.Finding
	for _, d := range ds {
		for _, n := range d.Notes {
			out = append(out, contract.Finding{ID: "baluchon." + d.ID, Severity: contract.SevInfo, Title: n})
		}
	}
	return out
}

func runCapture(c *cli.Context) (*cli.Outcome, error) {
	ctx, release, err := userCtx(c)
	if err != nil {
		return nil, err
	}
	defer release()
	pass, err := passphrase(c, nil)
	if err != nil {
		return nil, err
	}
	ctx.Opts = items.Options{MaxFileSize: int64(c.Opts.Int("max-file-go", 4)) << 30, IncludeOneDrive: c.Opts.Bool("include-onedrive")}
	if f := c.Opts.String("folders"); f != "" {
		ctx.Opts.ExtraFolders = strings.Split(f, ",")
	}
	ds := items.DetectAll(ctx)
	sel := selection(c, ds)
	dest := c.Opts.String("dest")
	if dest == "" {
		dest = c.Out.Root
	}
	res, err := items.Capture(ctx, dest, sel, archive.Options{Passphrase: pass, TeamKey: c.Opts.String("team-key"), SplitSize: int64(c.Opts.Int("split-go", 0)) << 30}, c.Host.OS)
	if err != nil {
		return nil, err
	}
	st := contract.StatusOK
	var findings []contract.Finding
	for _, it := range res.Items {
		for _, s := range it.Skipped {
			st = contract.StatusWarn
			findings = append(findings, contract.Finding{ID: "baluchon.ignore." + it.ID, Severity: contract.SevLow, Title: contract.T(it.ID+" : ignoré "+s, it.ID+": skipped "+s)})
		}
		for _, n := range it.Notes {
			findings = append(findings, contract.Finding{ID: "baluchon.note." + it.ID, Severity: contract.SevInfo, Title: n})
		}
	}
	sum := []contract.Text{
		contract.T(fmt.Sprintf("Archive : %s (%d fichiers, %s)", res.Archive, res.Summary.Files, safety.HumanSize(res.Summary.TotalSize)), fmt.Sprintf("Archive: %s (%d files, %s)", res.Archive, res.Summary.Files, safety.HumanSize(res.Summary.TotalSize))),
		contract.T(fmt.Sprintf("%d catégorie(s) capturée(s) pour %s", len(res.Items), ctx.User.Name), fmt.Sprintf("%d categorie(s) captured for %s", len(res.Items), ctx.User.Name)),
		contract.T("Chiffrement age (phrase de passe obligatoire) ; ne pas noter la phrase de passe sur la clé USB.", "age encryption (mandatory passphrase); do not write the passphrase on the USB key."),
	}
	return &cli.Outcome{Status: st, Summary: sum, Findings: findings, Data: res, Report: captureReport(c.Lang, res)}, nil
}

func runInspect(c *cli.Context) (*cli.Outcome, error) {
	if len(c.Opts.Args) != 1 {
		return nil, errors.New("inspect <archive>")
	}
	s, err := archive.ReadSummary(c.Opts.Args[0])
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s — %s (%s), %s\n", s.Host, s.User, s.OS, s.Created.Local().Format("02/01/2006 15:04"))
	for _, cat := range s.Categories {
		fmt.Fprintf(&b, "  %-22s %6d  %s\n", cat.ID, cat.Count, safety.HumanSize(cat.Size))
	}
	fmt.Fprintf(&b, "Total : %d fichiers, %s ; séquestre d'équipe : %v\n", s.Files, safety.HumanSize(s.TotalSize), s.Escrow != "")
	return &cli.Outcome{Text: b.String(), Data: s}, nil
}

func runVerify(c *cli.Context) (*cli.Outcome, error) {
	if len(c.Opts.Args) != 1 {
		return nil, errors.New("verify <archive>")
	}
	s, err := archive.ReadSummary(c.Opts.Args[0])
	if err != nil {
		return nil, err
	}
	pass, err := passphrase(c, &s)
	if err != nil {
		return nil, err
	}
	idx, err := archive.Walk(c.Opts.Args[0], pass, func(archive.Entry) error { return nil })
	if err != nil {
		return nil, err
	}
	return &cli.Outcome{Text: fmt.Sprintf("Archive intègre : %d fichiers vérifiés (SHA-256).\n", len(idx.Files)), Data: idx.Summary}, nil
}

// RestoreData est le contenu de result.json → data pour « restore ».
type RestoreData struct {
	Summary archive.Summary `json:"archive"`
	Source  string          `json:"source"`
	Target  model.User      `json:"cible"`
	Ops     []*items.Op     `json:"operations"`
	Stats   map[string]int  `json:"statistiques"`
	Applied bool            `json:"applique"`
}

func runRestore(c *cli.Context) (*cli.Outcome, error) {
	if len(c.Opts.Args) != 1 {
		return nil, errors.New("restore <archive>")
	}
	path := c.Opts.Args[0]
	s, err := archive.ReadSummary(path)
	if err != nil {
		return nil, err
	}
	pass, err := passphrase(c, &s)
	if err != nil {
		return nil, err
	}
	ctx, release, err := userCtx(c)
	if err != nil {
		return nil, err
	}
	defer release()
	ctx.Opts = items.Options{Conflict: c.Opts.String("conflict"), CloseApps: c.Opts.Bool("close-apps")}
	switch ctx.Opts.Conflict {
	case "", "rename", "keep", "overwrite":
	default:
		return nil, errors.New("--conflict : rename, keep ou overwrite")
	}
	var sel []string
	if v := c.Opts.String("items"); v != "" {
		sel = strings.Split(v, ",")
	}
	c.Progress(2, "vérification")
	r, err := items.Open(ctx, path, pass, sel)
	if err != nil {
		return nil, err
	}
	ops := items.Plan(r)
	items.SortOps(ops)
	d := &RestoreData{Summary: r.Summary, Source: r.Summary.User, Target: ctx.User, Ops: ops}
	if c.Apply() {
		if err := items.Apply(r, path, pass, ops); err != nil {
			return nil, err
		}
		d.Applied = true
	}
	d.Stats = items.Stats(ops)
	return restoreOutcome(c, d), nil
}

func restoreOutcome(c *cli.Context, d *RestoreData) *cli.Outcome {
	st := contract.StatusOK
	var findings []contract.Finding
	for _, op := range d.Ops {
		switch {
		case op.Status == items.OpFailed:
			st = contract.StatusFail
			findings = append(findings, contract.Finding{ID: "baluchon.echec." + op.ID, Severity: contract.SevHigh, Title: contract.T(op.Item+" : "+op.Target+" — "+op.Error, op.Item+": "+op.Target+" — "+op.Error)})
		case op.Status == items.OpManual:
			findings = append(findings, contract.Finding{ID: "baluchon.manuel." + op.ID, Severity: contract.SevLow, Title: op.Detail})
		}
	}
	verb := contract.T("Simulation", "Simulation")
	if d.Applied {
		verb = contract.T("Restauration", "Restore")
	}
	files := 0
	for _, op := range d.Ops {
		if op.Kind == "file" {
			files++
		}
	}
	sum := []contract.Text{
		contract.T(fmt.Sprintf("%s : %s (%s) → %s", verb.FR, d.Source, d.Summary.Host, d.Target.Name), fmt.Sprintf("%s: %s (%s) → %s", verb.EN, d.Source, d.Summary.Host, d.Target.Name)),
		contract.T(fmt.Sprintf("%d opération(s), dont %d fichier(s) ; %d conflit(s) ; %d action(s) manuelle(s)", len(d.Ops), files, items.Conflicts(d.Ops), d.Stats[items.OpManual]),
			fmt.Sprintf("%d operation(s), %d file(s); %d conflict(s); %d manual action(s)", len(d.Ops), files, items.Conflicts(d.Ops), d.Stats[items.OpManual])),
	}
	if d.Applied {
		sum = append(sum, contract.T(fmt.Sprintf("Faites : %d, ignorées : %d, en échec : %d", d.Stats[items.OpDone], d.Stats[items.OpSkipped], d.Stats[items.OpFailed]),
			fmt.Sprintf("Done: %d, skipped: %d, failed: %d", d.Stats[items.OpDone], d.Stats[items.OpSkipped], d.Stats[items.OpFailed])))
	}
	return &cli.Outcome{Status: st, Summary: sum, Findings: findings, Data: d, Report: restoreReport(c.Lang, d)}
}

func main() {
	os.Exit(newTool().Main(os.Args[1:]))
}
