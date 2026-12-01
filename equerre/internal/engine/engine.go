// Package engine exécute les contrôles d'un profil Équerre : exécution en
// parallèle avec délai, statuts pass/warn/fail/skip/error selon la gravité,
// verdict global et relance des seuls contrôles en écart.
package engine

import (
	"context"
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/maxb1906/etabli/equerre/internal/probe"
	"github.com/maxb1906/etabli/equerre/profiles"
	"github.com/maxb1906/socle/v2/suite"
)

// Outcome est le résultat brut d'un contrôle.
type Outcome string

const (
	OK            Outcome = "ok"
	KO            Outcome = "ko"
	NotApplicable Outcome = "na"
	Undetermined  Outcome = "indetermine"
	Errored       Outcome = "erreur"
)

// Result est le résultat d'un contrôle avant application de la gravité.
type Result struct {
	Outcome     Outcome
	Expected    string
	Actual      string
	Evidence    suite.Text
	Remediation suite.Text
}

// Statuts finaux.
const (
	Pass  = "pass"
	Warn  = "warn"
	Fail  = "fail"
	Skip  = "skip"
	Error = "error"
	InfoS = "info"
)

// CheckResult est le résultat d'un contrôle dans result.json.
type CheckResult struct {
	ID         string         `json:"id"`
	Nom        string         `json:"nom"`
	Famille    string         `json:"famille"`
	Titre      suite.Text     `json:"titre"`
	Gravite    string         `json:"gravite"`
	Statut     string         `json:"statut"`
	Resultat   Outcome        `json:"resultat"`
	Attendu    string         `json:"attendu"`
	Constate   string         `json:"constate"`
	Preuve     suite.Text     `json:"preuve"`
	Correction suite.Text     `json:"correction"`
	DureeMs    int64          `json:"duree_ms"`
	Cle        string         `json:"cle"`
	Params     map[string]any `json:"params,omitempty"`
}

// Params sont les paramètres d'un contrôle (issus du YAML).
type Params map[string]any

// String lit un paramètre texte (y compris imbriqué : « regle.regex »).
func (p Params) String(key string) string {
	v, ok := p.lookup(key)
	if !ok || v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

func (p Params) lookup(key string) (any, bool) {
	parts := strings.Split(key, ".")
	var cur any = map[string]any(p)
	for _, k := range parts {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		cur, ok = m[k]
		if !ok {
			return nil, false
		}
	}
	return cur, true
}

// Has indique si le paramètre est présent.
func (p Params) Has(key string) bool { _, ok := p.lookup(key); return ok }

// Float lit un paramètre numérique.
func (p Params) Float(key string, def float64) float64 {
	v, ok := p.lookup(key)
	if !ok {
		return def
	}
	switch x := v.(type) {
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case float64:
		return x
	case string:
		if f, err := strconv.ParseFloat(strings.ReplaceAll(x, ",", "."), 64); err == nil {
			return f
		}
	}
	return def
}

// Int lit un paramètre entier.
func (p Params) Int(key string, def int) int { return int(p.Float(key, float64(def))) }

// Bool lit un paramètre booléen.
func (p Params) Bool(key string, def bool) bool {
	v, ok := p.lookup(key)
	if !ok {
		return def
	}
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return x == "true" || x == "oui" || x == "1"
	}
	return def
}

// Strings lit une liste de textes (une valeur seule devient une liste).
func (p Params) Strings(key string) []string {
	v, ok := p.lookup(key)
	if !ok || v == nil {
		return nil
	}
	if l, ok := v.([]any); ok {
		var out []string
		for _, x := range l {
			out = append(out, fmt.Sprint(x))
		}
		return out
	}
	return []string{fmt.Sprint(v)}
}

// Maps lit une liste d'objets.
func (p Params) Maps(key string) []Params {
	v, _ := p.lookup(key)
	l, _ := v.([]any)
	var out []Params
	for _, x := range l {
		switch m := x.(type) {
		case map[string]any:
			out = append(out, Params(m))
		case string:
			out = append(out, Params{"nom": m})
		}
	}
	return out
}

// Ctx est le contexte d'exécution d'un contrôle.
type Ctx struct {
	context.Context
	Probe probe.Probe
}

// ParamDef décrit un paramètre (éditeur de profils de la GUI).
type ParamDef struct {
	Name     string     `json:"name"`
	Kind     string     `json:"kind"` // string | int | bool | list | choice
	Choices  []string   `json:"choices,omitempty"`
	Desc     suite.Text `json:"desc"`
	Required bool       `json:"required,omitempty"`
}

// Def est la définition d'un contrôle du catalogue.
type Def struct {
	ID      string                        `json:"id"`
	Family  string                        `json:"family"`
	Title   suite.Text                    `json:"title"`
	Params  []ParamDef                    `json:"params"`
	Admin   bool                          `json:"admin"` // donne un résultat fiable seulement en administrateur
	Timeout time.Duration                 `json:"-"`
	Run     func(c *Ctx, p Params) Result `json:"-"`
}

// Catalog est l'ensemble des contrôles connus, par identifiant.
type Catalog map[string]Def

// Validate vérifie que chaque contrôle du profil existe et que ses
// paramètres obligatoires sont présents.
func (cat Catalog) Validate(p *profiles.Profile) []string {
	var problems []string
	for _, c := range p.Controls {
		d, ok := cat[c.ID]
		if !ok {
			problems = append(problems, fmt.Sprintf("%s : contrôle inconnu", c.ID))
			continue
		}
		for _, pd := range d.Params {
			if pd.Required && !Params(c.Params).Has(pd.Name) {
				problems = append(problems, fmt.Sprintf("%s (%s) : paramètre « %s » manquant", c.ID, c.Label(), pd.Name))
			}
		}
	}
	return problems
}

// Options d'exécution.
type Options struct {
	Only     []string // clés ou identifiants à relancer (vide = tout)
	Parallel int
	Progress func(done, total int, label string)
}

// Status applique la gravité au résultat brut.
func Status(o Outcome, gravite string) string {
	switch o {
	case OK:
		return Pass
	case NotApplicable:
		return Skip
	case Undetermined:
		return Warn
	case Errored:
		if gravite == profiles.Bloquant {
			return Fail
		}
		return Error
	case KO:
		switch gravite {
		case profiles.Bloquant:
			return Fail
		case profiles.Info:
			return InfoS
		}
		return Warn
	}
	return Error
}

func selected(only []string, c profiles.Control) bool {
	if len(only) == 0 {
		return true
	}
	for _, o := range only {
		if o == c.Key() || o == c.ID {
			return true
		}
		if ok, _ := path.Match(o, c.ID); ok {
			return true
		}
	}
	return false
}

// Run exécute les contrôles du profil.
func Run(ctx context.Context, cat Catalog, p *profiles.Profile, pr probe.Probe, o Options) []CheckResult {
	var todo []profiles.Control
	for _, c := range p.Controls {
		if selected(o.Only, c) {
			todo = append(todo, c)
		}
	}
	n := o.Parallel
	if n <= 0 {
		n = 6
	}
	results := make([]CheckResult, len(todo))
	var wg sync.WaitGroup
	var mu sync.Mutex
	done := 0
	sem := make(chan struct{}, n)
	for i, c := range todo {
		wg.Add(1)
		go func(i int, c profiles.Control) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[i] = runOne(ctx, cat, c, pr)
			mu.Lock()
			done++
			if o.Progress != nil {
				o.Progress(done, len(todo), c.Label())
			}
			mu.Unlock()
		}(i, c)
	}
	wg.Wait()
	return results
}

func runOne(ctx context.Context, cat Catalog, c profiles.Control, pr probe.Probe) (cr CheckResult) {
	start := time.Now()
	cr = CheckResult{ID: c.ID, Nom: c.Label(), Gravite: c.Gravite, Cle: c.Key(), Params: c.Params}
	d, ok := cat[c.ID]
	defer func() {
		if r := recover(); r != nil {
			cr.Resultat = Errored
			cr.Preuve = suite.T3(fmt.Sprintf("erreur interne : %v", r), fmt.Sprintf("interne fout: %v", r), fmt.Sprintf("internal error: %v", r))
		}
		cr.Statut = Status(cr.Resultat, cr.Gravite)
		cr.DureeMs = time.Since(start).Milliseconds()
	}()
	if !ok {
		cr.Resultat = Errored
		cr.Preuve = suite.T3("contrôle inconnu dans ce catalogue", "onbekende controle in deze catalogus", "unknown check in this catalogue")
		return cr
	}
	cr.Famille, cr.Titre = d.Family, d.Title
	if c.Nom == "" {
		cr.Nom = d.Title.FR
	}
	timeout := d.Timeout
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	ch := make(chan Result, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				ch <- Result{Outcome: Errored, Evidence: suite.T3(fmt.Sprintf("erreur interne : %v", r), fmt.Sprintf("interne fout: %v", r), fmt.Sprintf("internal error: %v", r))}
			}
		}()
		ch <- d.Run(&Ctx{Context: cctx, Probe: pr}, Params(c.Params))
	}()
	var r Result
	select {
	case r = <-ch:
	case <-cctx.Done():
		r = Result{Outcome: Undetermined, Evidence: suite.T3("délai dépassé", "tijdslimiet overschreden", "timed out")}
	}
	cr.Resultat, cr.Attendu, cr.Constate, cr.Preuve, cr.Correction = r.Outcome, r.Expected, r.Actual, r.Evidence, r.Remediation
	return cr
}

// Verdicts.
const (
	Conforme     = "conforme"
	AvecReserves = "conforme_avec_reserves"
	NonConforme  = "non_conforme"
)

// Verdict calcule le verdict global et le statut du contrat.
func Verdict(rs []CheckResult) (string, suite.Status) {
	v, st := Conforme, suite.StatusOK
	for _, r := range rs {
		switch r.Statut {
		case Fail:
			return NonConforme, suite.StatusFail
		case Warn, Error:
			v, st = AvecReserves, suite.StatusWarn
		}
	}
	return v, st
}

// VerdictText rend le verdict lisible.
func VerdictText(v string) suite.Text {
	switch v {
	case Conforme:
		return suite.T3("CONFORME", "CONFORM", "COMPLIANT")
	case AvecReserves:
		return suite.T3("CONFORME AVEC RÉSERVES", "CONFORM MET VOORBEHOUD", "COMPLIANT WITH RESERVATIONS")
	}
	return suite.T3("NON CONFORME", "NIET CONFORM", "NOT COMPLIANT")
}

// Merge remplace dans base les résultats relancés (même clé).
func Merge(base, rerun []CheckResult) []CheckResult {
	idx := map[string]int{}
	out := append([]CheckResult(nil), base...)
	for i, r := range out {
		idx[r.Cle] = i
	}
	for _, r := range rerun {
		if i, ok := idx[r.Cle]; ok {
			out[i] = r
		} else {
			out = append(out, r)
		}
	}
	return out
}

// FailedKeys renvoie les clés des contrôles qui ne sont pas « pass/skip ».
func FailedKeys(rs []CheckResult) []string {
	var out []string
	for _, r := range rs {
		if r.Statut != Pass && r.Statut != Skip {
			out = append(out, r.Cle)
		}
	}
	return out
}

// Families renvoie les familles triées du catalogue.
func (cat Catalog) Families() []string {
	set := map[string]bool{}
	for _, d := range cat {
		set[d.Family] = true
	}
	var out []string
	for f := range set {
		out = append(out, f)
	}
	sort.Strings(out)
	return out
}
