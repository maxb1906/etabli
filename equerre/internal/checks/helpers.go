// Package checks contient le catalogue complet des contrôles d'Équerre, un
// fichier par famille (identité, licences, agents, réseau, impression, mises
// à jour, sécurité, matériel, applications, personnalisé). Chaque contrôle
// lit l'état du poste par la sonde (lecture seule) et propose une correction.
package checks

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/maxb1906/etabli/equerre/internal/engine"
	"github.com/maxb1906/etabli/pkg/contract"
	"github.com/maxb1906/etabli/pkg/winutil"
)

type (
	// R raccourcit engine.Result.
	R = engine.Result
	// P raccourcit engine.Params.
	P = engine.Params
	// C raccourcit engine.Ctx.
	C = engine.Ctx
)

var t = contract.T

func ok(exp, act string) R { return R{Outcome: engine.OK, Expected: exp, Actual: act} }

func ko(exp, act string, rem contract.Text) R {
	return R{Outcome: engine.KO, Expected: exp, Actual: act, Remediation: rem}
}

func na(ev contract.Text) R { return R{Outcome: engine.NotApplicable, Evidence: ev} }

func undet(ev contract.Text) R { return R{Outcome: engine.Undetermined, Evidence: ev} }

// fail transforme une erreur de lecture : droits insuffisants ou hors
// Windows → indéterminé (jamais un faux vert), autre → erreur.
func fail(err error, what string) R {
	if errors.Is(err, winutil.ErrNotWindows) {
		return R{Outcome: engine.Errored, Evidence: t(what+" : disponible uniquement sous Windows", what+": Windows only")}
	}
	s := strings.ToLower(err.Error())
	if strings.Contains(s, "access") || strings.Contains(s, "accès") || strings.Contains(s, "0x80041003") {
		return undet(t(what+" : droits administrateur requis ("+err.Error()+")", what+": administrator rights required ("+err.Error()+")"))
	}
	return R{Outcome: engine.Errored, Evidence: t(what+" : "+err.Error(), what+": "+err.Error())}
}

func with(r R, ev contract.Text) R { r.Evidence = ev; return r }

func missing(name string) R {
	return R{Outcome: engine.Errored, Evidence: t("paramètre « "+name+" » manquant dans le profil", "parameter \""+name+"\" missing in profile")}
}

// Glob compare un nom à un motif avec * et ? (insensible à la casse).
func Glob(pattern, s string) bool {
	var b strings.Builder
	b.WriteString("(?i)^")
	for _, r := range pattern {
		switch r {
		case '*':
			b.WriteString(".*")
		case '?':
			b.WriteString(".")
		default:
			b.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	b.WriteString("$")
	re, err := regexp.Compile(b.String())
	return err == nil && re.MatchString(s)
}

// CompareVersions compare deux versions numériques (« 4.2.10 » > « 4.2.9 »).
func CompareVersions(a, b string) int {
	pa, pb := versionParts(a), versionParts(b)
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

var digits = regexp.MustCompile(`\d+`)

func versionParts(v string) []int {
	var out []int
	for _, d := range digits.FindAllString(v, -1) {
		n, _ := strconv.Atoi(d)
		out = append(out, n)
	}
	return out
}

func gb(n uint64) string { return fmt.Sprintf("%.1f Go", float64(n)/(1<<30)) }

func list(s []string) string {
	if len(s) == 0 {
		return "—"
	}
	return strings.Join(s, ", ")
}

func def(id, family string, title contract.Text, params []engine.ParamDef, run func(*C, P) R) engine.Def {
	return engine.Def{ID: id, Family: family, Title: title, Params: params, Run: run}
}

func param(name, kind string, desc contract.Text, required bool, choices ...string) engine.ParamDef {
	return engine.ParamDef{Name: name, Kind: kind, Desc: desc, Required: required, Choices: choices}
}

// Catalog renvoie le catalogue complet.
func Catalog() engine.Catalog {
	cat := engine.Catalog{}
	for _, group := range [][]engine.Def{identity(), licensing(), agents(), network(), printing(), updates(), security(), hardware(), apps(), custom()} {
		for _, d := range group {
			cat[d.ID] = d
		}
	}
	return cat
}
