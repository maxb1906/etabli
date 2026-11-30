package collect

import (
	"sort"
	"strings"

	"github.com/maxb1906/etabli/pkg/contract"
)

// CollectReliability lit le moniteur de fiabilité (Win32_ReliabilityRecords).
func CollectReliability(env *Env) Reliability {
	r := Reliability{Applis: []AppCrash{}, Echecs: []RelEvent{}}
	recs, err := env.Sys.Reliability(env.Since())
	if err != nil {
		env.Gap(gapReason(err, env.Admin), contract.T("Moniteur de fiabilité indisponible : "+err.Error(), "Reliability monitor unavailable: "+err.Error()))
		return r
	}
	r.Disponible = true
	if idx, err := env.Sys.StabilityIndex(); err == nil {
		v := round1(idx)
		r.Indice = &v
	}
	since30 := env.Now.AddDate(0, 0, -30)
	apps := map[string]*AppCrash{}
	for _, rec := range recs {
		src := strings.ToLower(rec.Source)
		switch {
		case strings.Contains(src, "windowsupdateclient") && rec.EventID == 20:
			r.Echecs = append(r.Echecs, RelEvent{Date: rec.Time, Produit: rec.Product, Message: rec.Message})
			if rec.Time.After(since30) {
				r.MajEchec30j++
			}
		case (src == "application error" && rec.EventID == 1000) || (src == "application hang" && rec.EventID == 1002):
			name := rec.Product
			if name == "" {
				continue
			}
			a := apps[strings.ToLower(name)]
			if a == nil {
				a = &AppCrash{Nom: name}
				apps[strings.ToLower(name)] = a
			}
			if rec.EventID == 1000 {
				a.Plantages++
				if rec.Time.After(since30) {
					r.PlantagesApplis30j++
				}
			} else {
				a.Blocages++
			}
			if rec.Time.After(a.Derniere) {
				a.Derniere = rec.Time
			}
		}
	}
	for _, a := range apps {
		r.Applis = append(r.Applis, *a)
	}
	sort.Slice(r.Applis, func(i, j int) bool {
		return r.Applis[i].Plantages+r.Applis[i].Blocages > r.Applis[j].Plantages+r.Applis[j].Blocages
	})
	sort.Slice(r.Echecs, func(i, j int) bool { return r.Echecs[i].Date.After(r.Echecs[j].Date) })
	return r
}
