// Package rules transforme les constats de Loupe en conclusions lisibles,
// à partir de règles déclaratives YAML :
//
//   - id: boot.slow.service
//     si: "boot.degradations[type=service].degradation_ms > 5000"
//     gravite: haute
//     titre: {fr: "Le service {nom} retarde le démarrage de {degradation_s} s", en: "…"}
//     pistes: {fr: ["…"], en: ["…"]}
//     renvoi: "purge:cache.wu"
//
// Syntaxe de « si » : <chemin> <op> <valeur>, ou count(<chemin>) <op> <n>.
// Le chemin parcourt les données (noms JSON) ; quand il traverse une liste,
// la règle est évaluée pour chaque élément et produit une conclusion par
// élément retenu. Un segment peut filtrer une liste : [champ=valeur,…] ou
// [champ!=valeur] (valeur vide = champ absent ou vide).
// Opérateurs : > >= < <= == !=. Valeur : nombre, true/false ou "texte".
// Les gabarits {champ} reçoivent les champs de l'élément, {valeur}, et pour
// chaque champ *_ms son équivalent *_s en secondes.
package rules

import (
	_ "embed"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/maxb1906/socle/v2/cli"
	i18n "github.com/maxb1906/socle/v2/i18n/named"
	"github.com/maxb1906/socle/v2/suite"
	"gopkg.in/yaml.v3"
)

//go:embed rules.yaml
var builtin []byte

// Rule est une règle déclarative.
type Rule struct {
	ID      string              `yaml:"id"`
	Si      string              `yaml:"si"`
	Gravite string              `yaml:"gravite"`
	Titre   map[string]string   `yaml:"titre"`
	Pistes  map[string][]string `yaml:"pistes"`
	Renvoi  string              `yaml:"renvoi"`
	// Cle : champ de l'élément qui distingue les conclusions d'une même
	// règle (par défaut « nom »).
	Cle string `yaml:"cle"`

	cond *condition
	sev  suite.Severity
}

type segment struct {
	name    string
	filters []filter
}

// filter retient les éléments dont le champ vaut (ou, si neg, ne vaut pas)
// la valeur ; un champ absent vaut "".
type filter struct {
	key string
	neg bool
	val string
}

type condition struct {
	count bool
	path  []segment
	op    string
	val   any
}

// Load analyse et valide un jeu de règles.
func Load(data []byte) ([]Rule, error) {
	var rs []Rule
	if err := yaml.Unmarshal(data, &rs); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for i := range rs {
		r := &rs[i]
		if r.ID == "" || seen[r.ID] {
			return nil, fmt.Errorf("règle %d : identifiant vide ou en double (%q)", i+1, r.ID)
		}
		seen[r.ID] = true
		c, err := parseCondition(r.Si)
		if err != nil {
			return nil, fmt.Errorf("règle %s : %w", r.ID, err)
		}
		r.cond = c
		sev, ok := cli.ParseSeverity(r.Gravite)
		if !ok {
			return nil, fmt.Errorf("règle %s : gravité inconnue %q", r.ID, r.Gravite)
		}
		r.sev = sev
		if r.Titre["fr"] == "" || r.Titre["en"] == "" {
			return nil, fmt.Errorf("règle %s : titre fr/en requis", r.ID)
		}
		if r.Cle == "" {
			r.Cle = "nom"
		}
	}
	return rs, nil
}

// Builtin renvoie les règles embarquées.
func Builtin() []Rule {
	rs, err := Load(builtin)
	if err != nil {
		panic(err)
	}
	return rs
}

var condRe = regexp.MustCompile(`^\s*(count\(\s*([^)]+?)\s*\)|(?:[^\s\[<>=!]+|\[[^\]]*\])+)\s*(>=|<=|==|!=|>|<)\s*(.+?)\s*$`)

func parseCondition(s string) (*condition, error) {
	m := condRe.FindStringSubmatch(s)
	if m == nil {
		return nil, fmt.Errorf("condition invalide : %q", s)
	}
	c := &condition{op: m[3]}
	p := m[1]
	if m[2] != "" {
		c.count = true
		p = m[2]
	}
	segs, err := parsePath(p)
	if err != nil {
		return nil, err
	}
	c.path = segs
	lit := m[4]
	switch {
	case lit == "true" || lit == "false":
		c.val = lit == "true"
	case strings.HasPrefix(lit, `"`) && strings.HasSuffix(lit, `"`) && len(lit) >= 2:
		c.val = lit[1 : len(lit)-1]
	default:
		f, err := strconv.ParseFloat(lit, 64)
		if err != nil {
			return nil, fmt.Errorf("valeur invalide : %q", lit)
		}
		c.val = f
	}
	return c, nil
}

func parsePath(p string) ([]segment, error) {
	var segs []segment
	for _, part := range splitPath(p) {
		s := segment{name: part}
		if i := strings.Index(part, "["); i >= 0 {
			if !strings.HasSuffix(part, "]") {
				return nil, fmt.Errorf("filtre mal fermé : %q", part)
			}
			s.name = part[:i]
			for _, f := range strings.Split(part[i+1:len(part)-1], ",") {
				op := "="
				if strings.Contains(f, "!=") {
					op = "!="
				}
				k, v, ok := strings.Cut(f, op)
				if !ok {
					return nil, fmt.Errorf("filtre invalide : %q", f)
				}
				s.filters = append(s.filters, filter{key: strings.TrimSpace(k), neg: op == "!=", val: strings.Trim(strings.TrimSpace(v), `"`)})
			}
		}
		if s.name == "" {
			return nil, fmt.Errorf("chemin invalide : %q", p)
		}
		segs = append(segs, s)
	}
	return segs, nil
}

// splitPath coupe sur les points hors crochets.
func splitPath(p string) []string {
	var out []string
	depth, start := 0, 0
	for i, c := range p {
		switch c {
		case '[':
			depth++
		case ']':
			depth--
		case '.':
			if depth == 0 {
				out = append(out, p[start:i])
				start = i + 1
			}
		}
	}
	return append(out, p[start:])
}

// match est un élément retenu : la valeur testée et le contexte (dernier
// objet traversé) pour les gabarits.
type match struct {
	value any
	ctx   map[string]any
}

func walk(node any, segs []segment, ctx map[string]any, out *[]match) {
	if len(segs) == 0 {
		if list, ok := node.([]any); ok {
			for _, it := range list {
				walk(it, nil, ctx, out)
			}
			return
		}
		*out = append(*out, match{value: node, ctx: ctx})
		return
	}
	switch n := node.(type) {
	case []any:
		for _, it := range n {
			walk(it, segs, ctx, out)
		}
	case map[string]any:
		child, ok := n[segs[0].name]
		if !ok {
			return
		}
		if list, ok := child.([]any); ok {
			for _, it := range list {
				m, isMap := it.(map[string]any)
				if isMap && !filterOK(m, segs[0].filters) {
					continue
				}
				c := ctx
				if isMap {
					c = m
				}
				walk(it, segs[1:], c, out)
			}
			return
		}
		if len(segs[0].filters) > 0 {
			return
		}
		next := ctx
		if m, ok := child.(map[string]any); ok {
			next = m
		}
		walk(child, segs[1:], next, out)
	}
}

func filterOK(m map[string]any, filters []filter) bool {
	for _, f := range filters {
		v, ok := m[f.key]
		s := ""
		if ok && v != nil {
			s = fmt.Sprint(v)
		}
		if (s == f.val) == f.neg {
			return false
		}
	}
	return true
}

func toFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case bool:
		if x {
			return 1, true
		}
		return 0, true
	}
	return 0, false
}

func compare(v any, op string, want any) bool {
	if wf, ok := want.(float64); ok {
		vf, ok := toFloat(v)
		if !ok {
			return false
		}
		switch op {
		case ">":
			return vf > wf
		case ">=":
			return vf >= wf
		case "<":
			return vf < wf
		case "<=":
			return vf <= wf
		case "==":
			return vf == wf
		case "!=":
			return vf != wf
		}
		return false
	}
	eq := fmt.Sprint(v) == fmt.Sprint(want)
	if v == nil {
		eq = false
	}
	switch op {
	case "==":
		return eq
	case "!=":
		return !eq
	}
	return false
}

// Evaluate applique les règles aux données (déjà converties en
// map[string]any via JSON) et renvoie les conclusions triées par gravité.
func Evaluate(rs []Rule, data map[string]any) []suite.Finding {
	var out []suite.Finding
	for _, r := range rs {
		var ms []match
		walk(data, r.cond.path, data, &ms)
		if r.cond.count {
			if compare(float64(len(ms)), r.cond.op, r.cond.val) {
				out = append(out, r.finding("", map[string]string{"n": strconv.Itoa(len(ms)), "valeur": strconv.Itoa(len(ms))}))
			}
			continue
		}
		seen := map[string]bool{}
		for _, m := range ms {
			if !compare(m.value, r.cond.op, r.cond.val) {
				continue
			}
			vars := templateVars(m.ctx)
			vars["valeur"] = formatValue(m.value)
			vars["n"] = vars["valeur"]
			key := vars[r.Cle]
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, r.finding(key, vars))
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Severity.Rank() < out[j].Severity.Rank() })
	return out
}

func (r Rule) finding(key string, vars map[string]string) suite.Finding {
	id := r.ID
	if key != "" {
		id += ":" + key
	}
	f := suite.Finding{
		ID: id, Severity: r.sev, Link: r.Renvoi, Params: vars,
		Title: suite.T(i18n.Format(r.Titre["fr"], vars), i18n.Format(r.Titre["en"], vars)),
	}
	var fr, en []string
	for _, p := range r.Pistes["fr"] {
		fr = append(fr, i18n.Format(p, vars))
	}
	for _, p := range r.Pistes["en"] {
		en = append(en, i18n.Format(p, vars))
	}
	f.Hint = suite.T(strings.Join(fr, "\n"), strings.Join(en, "\n"))
	return f
}

func formatValue(v any) string {
	if f, ok := v.(float64); ok {
		if f == math.Trunc(f) && math.Abs(f) < 1e15 {
			return strconv.FormatInt(int64(f), 10)
		}
		return strconv.FormatFloat(f, 'f', 1, 64)
	}
	return fmt.Sprint(v)
}

func templateVars(ctx map[string]any) map[string]string {
	vars := map[string]string{}
	for k, v := range ctx {
		switch v.(type) {
		case map[string]any, []any:
			continue
		}
		vars[k] = formatValue(v)
		if strings.HasSuffix(k, "_ms") {
			if f, ok := toFloat(v); ok {
				vars[strings.TrimSuffix(k, "_ms")+"_s"] = strconv.FormatFloat(math.Round(f/100)/10, 'f', -1, 64)
			}
		}
	}
	return vars
}
