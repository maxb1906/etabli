package collect

import (
	"encoding/json"

	"github.com/maxb1906/etabli/loupe/internal/rules"
	"github.com/maxb1906/etabli/pkg/contract"
)

// Diagnose lance tous les collecteurs puis le moteur de conclusions.
func Diagnose(env *Env, rs []rules.Rule) (*Diagnosis, error) {
	if env.Days <= 0 {
		env.Days = 90
	}
	d := &Diagnosis{PeriodeJours: env.Days}
	env.progress(5, "boot")
	d.Boot = CollectBoot(env)
	env.progress(20, "logon")
	d.Session = CollectLogon(env)
	env.progress(40, "bsod")
	d.BSOD = CollectBSOD(env)
	env.progress(55, "reliability")
	d.Fiabilite = CollectReliability(env)
	env.progress(65, "procs")
	d.Conso = CollectProcs(env)
	env.progress(90, "power")
	d.Energie = CollectPower(env)
	env.progress(97, "rules")
	facts, err := Facts(d)
	if err != nil {
		return nil, err
	}
	d.Conclusions = rules.Evaluate(rs, facts)
	if d.Conclusions == nil {
		d.Conclusions = []contract.Finding{}
	}
	d.Lacunes = dedupGaps(env.gaps)
	env.progress(100, "done")
	return d, nil
}

// Facts convertit le diagnostic en arbre générique pour les règles.
func Facts(d *Diagnosis) (map[string]any, error) {
	b, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	return m, json.Unmarshal(b, &m)
}

func dedupGaps(gs []contract.Gap) []contract.Gap {
	seen := map[string]bool{}
	out := []contract.Gap{}
	for _, g := range gs {
		k := g.Reason + "|" + g.Impact.FR
		if !seen[k] {
			seen[k] = true
			out = append(out, g)
		}
	}
	return out
}
