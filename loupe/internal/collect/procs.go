package collect

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/maxb1906/socle/v2/suite"
)

const mo = 1024 * 1024

// CollectProcs prend un instantané des processus et, si demandé, échantillonne
// pendant SampleMinutes.
func CollectProcs(env *Env) Procs {
	p := Procs{Instantane: []ProcInfo{}, Fuites: []Leak{}}
	if m, err := env.Sys.Memory(); err == nil {
		p.Memoire = m
	}
	snap, err := env.Sys.Processes()
	if err != nil {
		env.Gap(gapReason(err, env.Admin), suite.T("Processus non lus : "+err.Error(), "Processes not read: "+err.Error()))
		return p
	}
	for _, s := range snap {
		p.Instantane = append(p.Instantane, ProcInfo{Nom: s.Name, PID: s.PID, RamMo: round1(float64(s.PrivateBytes) / mo), WSMo: round1(float64(s.WorkingSet) / mo), CPUSec: round1(s.CPU.Seconds()), Handles: s.Handles})
	}
	sort.Slice(p.Instantane, func(i, j int) bool { return p.Instantane[i].RamMo > p.Instantane[j].RamMo })
	if len(p.Instantane) > 25 {
		p.Instantane = p.Instantane[:25]
	}
	if !env.Admin {
		env.Gap("not_admin", suite.T3("Processus des autres utilisateurs et services partiellement visibles (utilisateur standard).", "Processen van andere gebruikers en diensten gedeeltelijk zichtbaar (standaardgebruiker).", "Other users' and services' processes partially visible (standard user)."))
	}
	if env.SampleMinutes > 0 {
		samples := [][]ProcSample{snap}
		interval := env.SampleInterval
		if interval <= 0 {
			interval = 2 * time.Second
		}
		total := time.Duration(env.SampleMinutes) * time.Minute
		start := time.Now()
		times := []time.Time{start}
		for time.Since(start) < total {
			select {
			case <-env.Ctx.Done():
				total = 0
				continue
			case <-time.After(interval):
			}
			s, err := env.Sys.Processes()
			if err != nil {
				break
			}
			samples = append(samples, s)
			times = append(times, time.Now())
			env.progress(70+int(20*time.Since(start)/total), "")
		}
		sp, leaks := AnalyzeSamples(samples, times, env.Sys.NumCPU())
		sp.Minutes = env.SampleMinutes
		p.Echantillon = &sp
		p.Fuites = leaks
	}
	return p
}

type series struct {
	name string
	pid  uint32
	cpu  []float64 // % moyen sur l'intervalle (tous cœurs = 100 %)
	ram  []float64 // Mo privés
}

// AnalyzeSamples calcule, à partir de relevés successifs, la CPU moyenne et
// de pointe, la mémoire, et repère les fuites probables : mémoire privée qui
// croît sur au moins 80 % des intervalles, de plus de 50 Mo et de 20 %.
func AnalyzeSamples(samples [][]ProcSample, times []time.Time, ncpu int) (Sampling, []Leak) {
	if ncpu <= 0 {
		ncpu = 1
	}
	all := map[uint32]*series{}
	var order []uint32
	for i, snap := range samples {
		for _, s := range snap {
			se := all[s.PID]
			if se == nil {
				se = &series{name: s.Name, pid: s.PID}
				all[s.PID] = se
				order = append(order, s.PID)
			}
			se.ram = append(se.ram, float64(s.PrivateBytes)/mo)
			if i > 0 {
				if prev, ok := find(samples[i-1], s.PID); ok {
					wall := times[i].Sub(times[i-1]).Seconds()
					if wall > 0 {
						pct := (s.CPU - prev.CPU).Seconds() / wall / float64(ncpu) * 100
						se.cpu = append(se.cpu, math.Max(0, pct))
					}
				}
			}
		}
	}
	sp := Sampling{Echantillons: len(samples), TopCPU: []ProcStat{}, TopRAM: []ProcStat{}}
	var stats []ProcStat
	var leaks []Leak
	for _, pid := range order {
		se := all[pid]
		st := ProcStat{Nom: se.name, PID: pid}
		st.CPUMoyen, st.CPUPic = round1(mean(se.cpu)), round1(maxOf(se.cpu))
		st.RamMoyenMo, st.RamPicMo = round1(mean(se.ram)), round1(maxOf(se.ram))
		stats = append(stats, st)
		if l, ok := detectLeak(se); ok {
			leaks = append(leaks, l)
		}
	}
	sort.Slice(stats, func(i, j int) bool { return stats[i].CPUMoyen > stats[j].CPUMoyen })
	sp.TopCPU = append(sp.TopCPU, head(stats, 10)...)
	sort.Slice(stats, func(i, j int) bool { return stats[i].RamPicMo > stats[j].RamPicMo })
	sp.TopRAM = append(sp.TopRAM, head(stats, 10)...)
	sort.Slice(leaks, func(i, j int) bool { return leaks[i].CroissanceMo > leaks[j].CroissanceMo })
	if leaks == nil {
		leaks = []Leak{}
	}
	return sp, leaks
}

func detectLeak(se *series) (Leak, bool) {
	n := len(se.ram)
	if n < 5 || strings.EqualFold(se.name, "System") {
		return Leak{}, false
	}
	up := 0
	for i := 1; i < n; i++ {
		if se.ram[i] > se.ram[i-1] {
			up++
		}
	}
	first, last := se.ram[0], se.ram[n-1]
	growth := last - first
	if float64(up) >= 0.8*float64(n-1) && growth > 50 && first > 0 && growth/first > 0.2 {
		return Leak{Nom: se.name, PID: se.pid, DebutMo: round1(first), FinMo: round1(last), CroissanceMo: round1(growth)}, true
	}
	return Leak{}, false
}

func find(snap []ProcSample, pid uint32) (ProcSample, bool) {
	for _, s := range snap {
		if s.PID == pid {
			return s, true
		}
	}
	return ProcSample{}, false
}

func mean(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	var s float64
	for _, x := range v {
		s += x
	}
	return s / float64(len(v))
}

func maxOf(v []float64) float64 {
	var m float64
	for _, x := range v {
		m = math.Max(m, x)
	}
	return m
}

func head(s []ProcStat, n int) []ProcStat {
	if len(s) > n {
		return s[:n]
	}
	return s
}
