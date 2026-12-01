package actions

import (
	"errors"
	"fmt"

	"github.com/maxb1906/socle/v2/cli"
	safety "github.com/maxb1906/socle/v2/safety/filet"
	"github.com/maxb1906/socle/v2/suite"
)

// BuildPlan détecte et simule toutes les actions (aucune écriture).
func BuildPlan(c *Ctx) *safety.Plan {
	p := &safety.Plan{Tool: "purge", Created: c.Now, Profile: c.Opts.Profile}
	for _, f := range Families() {
		p.Actions = append(p.Actions, f.Plan(c)...)
	}
	return p
}

// Select applique une sélection explicite (identifiants ou motifs, ou
// familles « cache.wu ») sur le plan.
func Select(p *safety.Plan, patterns []string) {
	for i := range p.Actions {
		a := &p.Actions[i]
		a.Selected = false
		for _, pat := range patterns {
			if pat == a.ID || pat == a.Kind || glob(pat, a.ID) {
				a.Selected = true
			}
		}
	}
}

// Scope filtre les actions selon les droits : user (sans élévation),
// admin, all.
func Scope(p *safety.Plan, scope string) {
	if scope == "" || scope == "all" {
		return
	}
	for i := range p.Actions {
		if p.Actions[i].Admin != (scope == "admin") {
			p.Actions[i].Selected = false
		}
	}
}

// Statuts d'exécution d'une action.
const (
	Done    = "done"
	Failed  = "failed"
	Skipped = "skipped"
)

// Result est le résultat d'exécution d'une action.
type Result struct {
	ID     string     `json:"id"`
	Kind   string     `json:"kind"`
	Title  suite.Text `json:"title"`
	Status string     `json:"statut"`
	Error  string     `json:"erreur,omitempty"`
	Freed  int64      `json:"libere"`
	Reboot bool       `json:"redemarrage"`
	Detail string     `json:"detail,omitempty"`
}

// Report est le rapport avant/après d'une exécution.
type Report struct {
	RestorePoint safety.RestorePoint `json:"point_de_restauration"`
	FreeBefore   uint64              `json:"libre_avant"`
	FreeAfter    uint64              `json:"libre_apres"`
	Results      []Result            `json:"actions"`
	Reboot       bool                `json:"redemarrage"`
	Journal      []safety.Entry      `json:"journal"`
}

// ErrNoRestorePoint signale qu'aucun point de restauration n'a pu être créé.
var ErrNoRestorePoint = errors.New("point de restauration impossible")

// Execute exécute les actions cochées du plan. Un point de restauration est
// tenté si une action de risque moyen ou élevé est cochée ; sans point et
// sans allowNoRP, rien n'est exécuté.
func Execute(c *Ctx, p *safety.Plan, allowNoRP bool) (*Report, error) {
	r := &Report{}
	sel := p.SelectedActions()
	tot := p.Totals()
	if tot.RestorePoint {
		r.RestorePoint = safety.CreateRestorePoint("Purge — " + c.Now.Format("2006-01-02 15:04"))
		if !r.RestorePoint.OK() && !allowNoRP {
			reason := r.RestorePoint.Error
			if r.RestorePoint.Disabled {
				reason = "protection système désactivée"
			}
			return r, fmt.Errorf("%w (%s) : relancer avec --no-restore-point pour continuer sans, en connaissance de cause", ErrNoRestorePoint, reason)
		}
	}
	r.FreeBefore, _ = c.Sys.FreeSpace(c.Paths.SystemDrive)
	for i, a := range sel {
		if c.Err() != nil {
			r.Results = append(r.Results, Result{ID: a.ID, Kind: a.Kind, Title: a.Title, Status: Skipped, Error: "annulé"})
			continue
		}
		c.logf("[%d/%d] %s", i+1, len(sel), a.Title.FR)
		res := Result{ID: a.ID, Kind: a.Kind, Title: a.Title, Status: Done}
		f := familyOf(a.Kind)
		if f == nil {
			res.Status, res.Error = Failed, "famille inconnue"
		} else if a.Admin && !c.Admin {
			res.Status, res.Error = Skipped, "droits administrateur requis"
		} else {
			app, err := safeApply(f, c, a)
			res.Freed, res.Reboot, res.Detail = app.Freed, app.Reboot, app.Detail
			if err != nil {
				res.Status, res.Error = Failed, err.Error()
			}
		}
		r.Reboot = r.Reboot || res.Reboot
		r.Results = append(r.Results, res)
	}
	r.FreeAfter, _ = c.Sys.FreeSpace(c.Paths.SystemDrive)
	if c.Journal != nil {
		r.Journal = c.Journal.Entries()
	}
	return r, nil
}

func safeApply(f Family, c *Ctx, a safety.Action) (app Applied, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			err = fmt.Errorf("erreur interne : %v", rec)
		}
	}()
	return f.Apply(c, a)
}

// Undo annule une entrée de l'historique.
func Undo(c *Ctx, e safety.Entry) error {
	f := familyOf(e.Action)
	if f == nil {
		return safety.UndoCommon(e, c.Reg, c.Trash)
	}
	return f.Undo(c, e)
}

// Status calcule le statut d'une exécution.
func (r *Report) Status() suite.Status {
	st := suite.StatusOK
	for _, x := range r.Results {
		switch x.Status {
		case Failed:
			st = suite.StatusFail
		case Skipped:
			st = cli.Worst(st, suite.StatusWarn)
		}
	}
	return st
}

// Freed renvoie le total libéré déclaré par les actions.
func (r *Report) Freed() int64 {
	var n int64
	for _, x := range r.Results {
		n += x.Freed
	}
	return n
}

// Summary résume l'exécution.
func (r *Report) Summary() []suite.Text {
	var done, failed, skipped int
	for _, x := range r.Results {
		switch x.Status {
		case Done:
			done++
		case Failed:
			failed++
		default:
			skipped++
		}
	}
	out := []suite.Text{
		suite.T3(fmt.Sprintf("%d action(s) exécutée(s), %d en échec, %d ignorée(s)", done, failed, skipped), fmt.Sprintf("%d actie(s) uitgevoerd, %d mislukt, %d overgeslagen", done, failed, skipped), fmt.Sprintf("%d action(s) done, %d failed, %d skipped", done, failed, skipped)),
		suite.T("Espace récupéré : "+safety.HumanSize(r.Freed()), "Space recovered: "+safety.HumanSize(r.Freed())),
	}
	switch {
	case r.RestorePoint.Created:
		out = append(out, suite.T3("Point de restauration créé", "Herstelpunt gemaakt", "Restore point created"))
	case !r.RestorePoint.Existing.IsZero():
		out = append(out, suite.T("Point de restauration récent réutilisé ("+r.RestorePoint.Existing.Local().Format("02/01 15:04")+")", "Recent restore point reused ("+r.RestorePoint.Existing.Local().Format("02/01 15:04")+")"))
	}
	if r.Reboot {
		out = append(out, suite.T3("Redémarrage requis", "Herstart vereist", "Reboot required"))
	}
	return out
}
