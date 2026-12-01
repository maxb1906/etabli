package collect

import (
	"sort"
	"strings"
	"time"

	"github.com/maxb1906/socle/v2/suite"
	"github.com/maxb1906/socle/v2/winutil"
)

// Journaux et fournisseurs utilisés.
const (
	chDiagPerf = "Microsoft-Windows-Diagnostics-Performance/Operational"
	chSystem   = "System"
	chApp      = "Application"
	chGPO      = "Microsoft-Windows-GroupPolicy/Operational"
)

func degradationType(id int) string {
	switch id {
	case 101, 107, 201:
		return "application"
	case 102, 109, 202:
		return "pilote"
	case 103, 203:
		return "service"
	}
	return "systeme"
}

// CollectBoot lit les événements de démarrage et d'arrêt.
func CollectBoot(env *Env) Boot {
	b := Boot{Source: "aucune", Historique: []BootRun{}, Degradations: []Degradation{}, Arrets: []BootRun{}, ArretsLents: []Degradation{}}
	evs, err := env.Events.Query(winutil.EventQuery{Channel: chDiagPerf, IDs: []int{100, 101, 102, 103, 104, 105, 106, 107, 108, 109, 110, 200, 201, 202, 203}, Since: env.Since(), Max: 2000})
	if err != nil {
		env.Gap(gapReason(err, env.Admin), suite.T("Journal Diagnostics-Performance illisible : "+err.Error(), "Diagnostics-Performance log unreadable: "+err.Error()))
	}
	deg := map[string]*Degradation{}
	shut := map[string]*Degradation{}
	for _, e := range evs {
		switch {
		case e.ID == 100:
			b.Historique = append(b.Historique, BootRun{Date: e.Time, TotalMs: e.Int("BootTime"), PrincipalMs: e.Int("MainPathBootTime"), PostMs: e.Int("BootPostBootTime")})
		case e.ID == 200:
			b.Arrets = append(b.Arrets, BootRun{Date: e.Time, TotalMs: e.Int("ShutdownTime")})
		case e.ID >= 101 && e.ID <= 110:
			addDegradation(deg, e)
		case e.ID >= 201 && e.ID <= 203:
			addDegradation(shut, e)
		}
	}
	if len(b.Historique) > 0 {
		b.Source = "diagnostics-performance"
	} else {
		b.Historique = fallbackBoots(env)
		if len(b.Historique) > 0 {
			b.Source = "kernel-general"
			env.Gap("unavailable", suite.T3("Journal Diagnostics-Performance vide ou désactivé : durées de démarrage non mesurées, dates estimées par les événements 12/13 et 6005/6006.", "Logboek Diagnostics-Performance leeg of uitgeschakeld: opstartduur niet gemeten, data geschat op basis van gebeurtenissen 12/13 en 6005/6006.", "Diagnostics-Performance log empty or disabled: boot durations not measured, dates estimated from events 12/13 and 6005/6006."))
		}
	}
	sort.Slice(b.Historique, func(i, j int) bool { return b.Historique[i].Date.Before(b.Historique[j].Date) })
	sort.Slice(b.Arrets, func(i, j int) bool { return b.Arrets[i].Date.Before(b.Arrets[j].Date) })
	var sum, n int64
	for _, r := range b.Historique {
		if r.TotalMs > 0 {
			sum += r.TotalMs
			n++
		}
	}
	if n > 0 {
		b.MoyenneMs = sum / n
	}
	if len(b.Historique) > 0 {
		last := b.Historique[len(b.Historique)-1]
		b.Dernier = &last
	}
	b.Degradations = sortedDegradations(deg)
	b.ArretsLents = sortedDegradations(shut)

	if v, ok := winutil.GetInt(env.Reg, winutil.HKLM, `SYSTEM\CurrentControlSet\Control\Session Manager\Power`, "HiberbootEnabled"); ok {
		b.DemarrageRapide = v == 1
	}
	if t, err := env.Sys.LastBootTime(); err == nil {
		b.DernierDemarrage = t
		b.UptimeJours = round1(env.Now.Sub(t).Hours() / 24)
	} else if up := env.Sys.Uptime(); up > 0 {
		b.DernierDemarrage = env.Now.Add(-up)
		b.UptimeJours = round1(up.Hours() / 24)
	}
	if kb, err := env.Events.Query(winutil.EventQuery{Channel: chSystem, Providers: []string{"Microsoft-Windows-Kernel-Boot"}, IDs: []int{27}, Max: 1}); err == nil && len(kb) > 0 {
		switch kb[0].Data["BootType"] {
		case "0":
			b.TypeDernierDemarrage = "froid"
		case "1":
			b.TypeDernierDemarrage = "rapide"
		case "2":
			b.TypeDernierDemarrage = "reprise"
		}
	}
	return b
}

func addDegradation(m map[string]*Degradation, e winutil.Event) {
	file := e.Data["Name"]
	name := e.Data["FriendlyName"]
	if name == "" {
		name = file
	}
	if name == "" {
		return
	}
	key := strings.ToLower(degradationType(e.ID) + "|" + file + "|" + name)
	d := m[key]
	if d == nil {
		d = &Degradation{Type: degradationType(e.ID), EventID: e.ID, Nom: name, Fichier: file}
		m[key] = d
	}
	d.Occurrences++
	if t := e.Int("DegradationTime"); t > d.DegradationMs {
		d.DegradationMs = t
	}
	if t := e.Int("TotalTime"); t > d.TotalMs {
		d.TotalMs = t
	}
	if e.Time.After(d.Derniere) {
		d.Derniere = e.Time
	}
}

func sortedDegradations(m map[string]*Degradation) []Degradation {
	out := make([]Degradation, 0, len(m))
	for _, d := range m {
		out = append(out, *d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DegradationMs > out[j].DegradationMs })
	return out
}

// fallbackBoots estime les dates de démarrage par Kernel-General 12 ou
// EventLog 6005 quand Diagnostics-Performance est vide.
func fallbackBoots(env *Env) []BootRun {
	var out []BootRun
	evs, err := env.Events.Query(winutil.EventQuery{Channel: chSystem, Providers: []string{"Microsoft-Windows-Kernel-General"}, IDs: []int{12}, Since: env.Since(), Max: 500})
	if err != nil || len(evs) == 0 {
		evs, _ = env.Events.Query(winutil.EventQuery{Channel: chSystem, Providers: []string{"EventLog"}, IDs: []int{6005}, Since: env.Since(), Max: 500})
	}
	for _, e := range evs {
		out = append(out, BootRun{Date: e.Time})
	}
	return out
}

func round1(f float64) float64 { return float64(int64(f*10+0.5)) / 10 }

// gapReason classe une erreur d'accès en lacune.
func gapReason(err error, admin bool) string {
	switch {
	case err == winutil.ErrNotWindows:
		return "not_windows"
	case !admin && isAccessDenied(err):
		return "not_admin"
	}
	return "unavailable"
}

func isAccessDenied(err error) bool {
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "access is denied") || strings.Contains(s, "accès refusé") || strings.Contains(s, "access denied")
}

// eventsSince est un raccourci de requête (erreurs → lacune).
func eventsSince(env *Env, ch string, providers []string, ids []int, since time.Time, label suite.Text) []winutil.Event {
	evs, err := env.Events.Query(winutil.EventQuery{Channel: ch, Providers: providers, IDs: ids, Since: since, Max: 2000})
	if err != nil {
		env.Gap(gapReason(err, env.Admin), suite.T(label.FR+" : "+err.Error(), label.EN+": "+err.Error()))
	}
	return evs
}
