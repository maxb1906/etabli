package scenario

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/maxb1906/etabli/interventions/internal/tools"
	"github.com/maxb1906/socle/v2/cli"
	"github.com/maxb1906/socle/v2/suite"
)

// Inputs sont les saisies de l'interface pour une étape.
type Inputs struct {
	Passphrase string // jamais enregistrée : transmise par variable d'environnement
	Profile    string
	Confirm    bool
	AllowNoRP  bool
	Archive    string
	Lang       string
	Host       string
}

// ErrNeedConfirm signale une étape qui modifie le poste sans confirmation.
var ErrNeedConfirm = errors.New("confirmation explicite requise pour cette étape")

// purgeSelect traduit un renvoi Loupe (« purge:cache.wu ») en sélection Purge.
func purgeSelect(link string) string {
	k := strings.TrimPrefix(link, "purge:")
	switch k {
	case "profiles.corrupt":
		return "profiles.repair_bak:*"
	case "residues.generic":
		return "generic.*"
	}
	return k
}

// Proposals renvoie les sélections Purge issues des conclusions Loupe.
func Proposals(res *cli.Result) []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range res.Findings {
		if strings.HasPrefix(f.Link, "purge:") {
			s := purgeSelect(f.Link)
			if !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
	}
	return out
}

func (iv *Intervention) outDir(st *Step) string {
	idx := 0
	for i := range iv.Steps {
		if &iv.Steps[i] == st {
			idx = i
		}
	}
	base := fmt.Sprintf("%02d-%s-%s", idx+1, st.Tool, st.ID)
	name := base
	for n := 2; ; n++ {
		if _, err := os.Stat(iv.Path(name)); err != nil {
			return name
		}
		name = fmt.Sprintf("%s-%d", base, n)
	}
}

// args construit la ligne de commande d'une étape.
func (iv *Intervention) args(st *Step, in Inputs) (args, env []string, elevated bool, err error) {
	needPass := func() error {
		if len(in.Passphrase) < 8 {
			return errors.New("phrase de passe requise (8 caractères minimum)")
		}
		env = []string{"BALUCHON_PASSPHRASE=" + in.Passphrase}
		return nil
	}
	switch st.Tool + "." + st.Action {
	case "baluchon.capture":
		if err := needPass(); err != nil {
			return nil, nil, false, err
		}
		return []string{"capture", "--dest", iv.Path("archive")}, env, false, nil
	case "baluchon.restore":
		if !in.Confirm {
			return nil, nil, false, ErrNeedConfirm
		}
		if err := needPass(); err != nil {
			return nil, nil, false, err
		}
		archive := in.Archive
		if archive == "" {
			m, _ := filepath.Glob(iv.Path("archive", "*.baluchon"))
			if len(m) == 0 {
				m, _ = filepath.Glob(iv.Path("archive", "*.baluchon.001"))
			}
			if len(m) == 0 {
				return nil, nil, false, errors.New("archive Baluchon introuvable dans le dossier d'intervention")
			}
			archive = m[len(m)-1]
		}
		return []string{"restore", archive, "--apply", "--close-apps"}, env, false, nil
	case "equerre.check":
		p := in.Profile
		if p == "" {
			p = iv.Profile
		}
		return []string{"check", "--profile", p, "--technicien", iv.Technician, "--utilisateur", iv.User, "--ticket", iv.Ticket}, nil, false, nil
	case "loupe.diagnose":
		return []string{"diagnose", "--days", "90"}, nil, false, nil
	case "loupe.compare":
		a, b := iv.FirstDone("loupe", "diagnose"), iv.LastDone("loupe", "diagnose")
		if a == nil || b == nil || a == b {
			return nil, nil, false, errors.New("deux diagnostics Loupe sont nécessaires")
		}
		return []string{"compare", iv.Path(a.Out, cli.ResultFile), iv.Path(b.Out, cli.ResultFile)}, nil, false, nil
	case "purge.proposals":
		l := iv.LastDone("loupe", "diagnose")
		if l == nil {
			return nil, nil, false, errors.New("diagnostic Loupe requis avant les propositions Purge")
		}
		res, err := tools.ReadResult(iv.Path(l.Out))
		if err != nil {
			return nil, nil, false, err
		}
		sel := Proposals(res)
		if len(sel) == 0 {
			sel = []string{"-aucune-"}
		}
		return []string{"plan", "--profile", "standard", "--select", strings.Join(sel, ",")}, nil, false, nil
	case "purge.plan":
		return []string{"plan", "--profile", "poste-recycle"}, nil, false, nil
	case "purge.apply":
		if !in.Confirm {
			return nil, nil, false, ErrNeedConfirm
		}
		var plan *Step
		for _, a := range []string{"proposals", "plan"} {
			if s := iv.LastDone("purge", a); s != nil {
				plan = s
			}
		}
		if plan == nil {
			return nil, nil, false, errors.New("simulation Purge requise avant l'exécution")
		}
		args = []string{"apply", "--plan", iv.Path(plan.Out, "plan.json"), "--apply"}
		if in.AllowNoRP {
			args = append(args, "--no-restore-point")
		}
		return args, nil, true, nil
	}
	return nil, nil, false, fmt.Errorf("étape non exécutable : %s.%s", st.Tool, st.Action)
}

// Run exécute une étape et met à jour l'état.
func (iv *Intervention) Run(ctx context.Context, id string, list []tools.Tool, runner tools.Runner, in Inputs) error {
	st := iv.Step(id)
	if st == nil {
		return fmt.Errorf("étape inconnue : %s", id)
	}
	if st.Kind == StepManual {
		st.Status, st.Ended, st.Host = Done, time.Now(), in.Host
		return iv.Save()
	}
	tool, ok := tools.Find(list, st.Tool)
	if !ok {
		return fmt.Errorf("outil %s absent ou incompatible (le poser à côté de etabli.exe)", st.Tool)
	}
	args, env, elevated, err := iv.args(st, in)
	if err != nil {
		return err
	}
	if in.Profile != "" && st.Tool == "equerre" {
		iv.Profile = in.Profile
	}
	rel := iv.outDir(st)
	st.Out, st.Started, st.Host, st.Error, st.Summary = rel, time.Now(), in.Host, "", nil
	if err := iv.Save(); err != nil {
		return err
	}
	lang := in.Lang
	if lang == "" {
		lang = "fr"
	}
	code, rerr := runner.Run(ctx, tools.Request{Tool: tool, Args: args, Out: iv.Path(rel), Lang: lang, Env: env, Elevated: elevated})
	st.Ended, st.ExitCode = time.Now(), code
	res, err := tools.ReadResult(iv.Path(rel))
	switch {
	case err == nil && code != suite.ExitError && code != suite.ExitInterrupted:
		st.Status, st.Summary = Done, []suite.Text{res.Summary}
	default:
		st.Status = Failed
		msg := fmt.Sprintf("code %d", code)
		if rerr != nil {
			msg += " : " + rerr.Error()
		} else if err == nil && len(res.Gaps) > 0 {
			msg += " : " + res.Gaps[len(res.Gaps)-1].Impact.FR
		}
		st.Error = msg
	}
	if serr := iv.Save(); serr != nil {
		return serr
	}
	if st.Status == Failed {
		return errors.New(st.Error)
	}
	return nil
}
