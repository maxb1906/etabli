package collect

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/maxb1906/etabli/loupe/internal/minidump"
	"github.com/maxb1906/socle/v2/suite"
)

// maxCdbDumps borne l'analyse approfondie aux vidages les plus récents.
const maxCdbDumps = 5

// CollectBSOD lit écrans bleus, arrêts brutaux, erreurs WHEA et minidumps.
func CollectBSOD(env *Env) BSOD {
	b := BSOD{Plantages: []Crash{}, ArretsBrutaux: []Shutdown{}, Minidumps: []DumpInfo{}, Groupes: []Group{}, WHEA: WHEA{ParID: map[string]int{}}}
	since30 := env.Now.AddDate(0, 0, -30)
	sys := eventsSince(env, chSystem, nil, []int{1001, 41, 6008}, env.Since(), suite.T3("Journal Système illisible", "Systeemlogboek onleesbaar", "System log unreadable"))
	// 1001 d'abord : un 41 avec code d'arrêt au même moment est un doublon.
	for _, e := range sys {
		if e.ID == 1001 && strings.Contains(e.Provider, "WER-SystemErrorReporting") {
			if code, params, ok := minidump.ParseBugCheckString(e.Data["param1"]); ok {
				b.Plantages = append(b.Plantages, newCrash(e.Time, code, params[:], "1001", e.Data["param2"]))
			}
		}
	}
	for _, e := range sys {
		switch {
		case e.ID == 41 && strings.Contains(e.Provider, "Kernel-Power"):
			if code := e.Int("BugcheckCode"); code != 0 {
				params := []uint64{uint64(e.Int("BugcheckParameter1")), uint64(e.Int("BugcheckParameter2")), uint64(e.Int("BugcheckParameter3")), uint64(e.Int("BugcheckParameter4"))}
				if !hasCrashNear(b.Plantages, e.Time) {
					b.Plantages = append(b.Plantages, newCrash(e.Time, uint32(code), params, "41", ""))
				}
			} else if !hasShutdownNear(b.ArretsBrutaux, e.Time) {
				b.ArretsBrutaux = append(b.ArretsBrutaux, Shutdown{Date: e.Time, Source: "Kernel-Power 41"})
			}
		case e.ID == 6008:
			if !hasShutdownNear(b.ArretsBrutaux, e.Time) {
				b.ArretsBrutaux = append(b.ArretsBrutaux, Shutdown{Date: e.Time, Source: "EventLog 6008"})
			}
		}
	}
	for _, e := range eventsSince(env, chSystem, []string{"Microsoft-Windows-WHEA-Logger"}, []int{17, 18, 19, 47}, env.Since(), suite.T3("Événements WHEA illisibles", "WHEA-gebeurtenissen onleesbaar", "WHEA events unreadable")) {
		b.WHEA.Total++
		b.WHEA.ParID[fmt.Sprint(e.ID)]++
		if e.Time.After(b.WHEA.Derniere) {
			b.WHEA.Derniere = e.Time
		}
	}
	collectDumps(env, &b)
	sort.Slice(b.Plantages, func(i, j int) bool { return b.Plantages[i].Date.After(b.Plantages[j].Date) })
	for _, c := range b.Plantages {
		b.TotalPeriode++
		if c.Date.After(since30) {
			b.Total30j++
		}
	}
	for _, s := range b.ArretsBrutaux {
		if s.Date.After(since30) {
			b.Brutaux30j++
		}
	}
	b.Groupes = groupCrashes(b.Plantages, b.Minidumps)
	return b
}

func newCrash(t time.Time, code uint32, params []uint64, source, file string) Crash {
	bc, _ := minidump.Lookup(code)
	c := Crash{Date: t, Code: minidump.FormatCode(code), CodeNom: bc.Name, Source: source, Fichier: file}
	for _, p := range params {
		c.Params = append(c.Params, fmt.Sprintf("0x%X", p))
	}
	return c
}

func hasCrashNear(cs []Crash, t time.Time) bool {
	for _, c := range cs {
		if absDur(c.Date.Sub(t)) < 10*time.Minute {
			return true
		}
	}
	return false
}

func hasShutdownNear(ss []Shutdown, t time.Time) bool {
	for _, s := range ss {
		if absDur(s.Date.Sub(t)) < 10*time.Minute {
			return true
		}
	}
	return false
}

func absDur(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

func collectDumps(env *Env, b *BSOD) {
	dir := env.Sys.MinidumpDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			b.MinidumpsLus = true
			return
		}
		reason := "unavailable"
		if !env.Admin {
			reason = "not_admin"
		}
		env.Gap(reason, suite.T("Minidumps non lus ("+dir+") : droits administrateur requis.", "Minidumps not read ("+dir+"): administrator rights required."))
		return
	}
	b.MinidumpsLus = true
	type df struct {
		path string
		mod  time.Time
	}
	var files []df
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".dmp") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, df{filepath.Join(dir, e.Name()), info.ModTime()})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.After(files[j].mod) })
	b.MinidumpsTotal = len(files)
	if len(files) > 50 {
		files = files[:50]
	}
	b.Debogueur = env.Debugger
	for i, f := range files {
		info := DumpInfo{Fichier: filepath.Base(f.path), Date: f.mod}
		d, err := minidump.ParseFile(f.path)
		if err != nil {
			info.Erreur = err.Error()
			b.Minidumps = append(b.Minidumps, info)
			continue
		}
		if !d.Time.IsZero() {
			info.Date = d.Time
		}
		bc, _ := minidump.Lookup(d.Code)
		info.Code, info.CodeNom, info.Modules = minidump.FormatCode(d.Code), bc.Name, len(d.Modules)
		if m, conf := d.Suspect(); m.Name != "" {
			info.Suspect, info.Confiance = m.Name, conf
		}
		if env.Debugger != "" && env.Admin && i < maxCdbDumps {
			if mod, img, text := analyze(env, f.path); mod != "" || img != "" {
				suspect := img
				if !strings.Contains(suspect, ".") {
					suspect = mod
				}
				info.Suspect, info.Confiance, info.Analyse = suspect, "haute", text
			}
		}
		if info.Suspect != "" {
			if di, err := env.Sys.DriverInfo(info.Suspect); err == nil {
				info.Editeur, info.Version = di.Company, di.Version
				if !di.Date.IsZero() {
					info.DatePilote = di.Date.Format("2006-01-02")
				}
				info.Microsoft = strings.Contains(strings.ToLower(di.Company), "microsoft")
			}
		}
		b.Minidumps = append(b.Minidumps, info)
		if !hasCrashNear(b.Plantages, info.Date) {
			b.Plantages = append(b.Plantages, newCrash(info.Date, d.Code, d.Params[:], "minidump", info.Fichier))
		}
	}
}

var (
	reModule = regexp.MustCompile(`(?m)^MODULE_NAME:\s*(\S+)`)
	reImage  = regexp.MustCompile(`(?m)^IMAGE_NAME:\s*(\S+)`)
	reBucket = regexp.MustCompile(`(?m)^FAILURE_BUCKET_ID:\s*(\S+)`)
)

// analyze lance « cdb -z <dump> -c "!analyze -v; q" » si les Debugging Tools
// sont posés à côté de l'outil (aucun téléchargement, symboles locaux).
func analyze(env *Env, dump string) (module, image, summary string) {
	out, err := env.Run.Run(env.Ctx, 3*time.Minute, env.Debugger, "-z", dump, "-c", "!analyze -v; q")
	if err != nil {
		return "", "", ""
	}
	return ParseAnalyze(string(out.Stdout))
}

// ParseAnalyze extrait MODULE_NAME, IMAGE_NAME et FAILURE_BUCKET_ID.
func ParseAnalyze(s string) (module, image, summary string) {
	if m := reModule.FindStringSubmatch(s); m != nil {
		module = m[1]
	}
	if m := reImage.FindStringSubmatch(s); m != nil {
		image = m[1]
	}
	if m := reBucket.FindStringSubmatch(s); m != nil {
		summary = m[1]
	}
	return
}

// groupCrashes regroupe par module suspect (minidump) ou, à défaut, par code.
func groupCrashes(crashes []Crash, dumps []DumpInfo) []Group {
	groups := map[string]*Group{}
	var order []string
	for _, c := range crashes {
		var dump *DumpInfo
		for _, d := range dumps {
			if d.Suspect != "" && absDur(d.Date.Sub(c.Date)) < 10*time.Minute {
				dd := d
				dump = &dd
				break
			}
		}
		key := "code:" + c.Code
		g := Group{Nom: c.CodeNom, Code: c.Code, CodeNom: c.CodeNom}
		if g.Nom == "" {
			g.Nom = c.Code
		}
		if dump != nil {
			key = "mod:" + strings.ToLower(dump.Suspect)
			g = Group{Nom: dump.Suspect, Module: dump.Suspect, Code: c.Code, CodeNom: c.CodeNom, Editeur: dump.Editeur, Version: dump.Version, DatePilote: dump.DatePilote, Confiance: dump.Confiance, Microsoft: dump.Microsoft}
		}
		cur := groups[key]
		if cur == nil {
			cur = &g
			groups[key] = cur
			order = append(order, key)
		}
		cur.Occurrences++
		if c.Date.After(cur.Derniere) {
			cur.Derniere = c.Date
		}
	}
	out := make([]Group, 0, len(order))
	for _, k := range order {
		out = append(out, *groups[k])
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Occurrences > out[j].Occurrences })
	return out
}

// readLines est utilisé pour les sorties texte de powercfg.
func readLines(s string) []string {
	var out []string
	sc := bufio.NewScanner(strings.NewReader(s))
	for sc.Scan() {
		if t := strings.TrimSpace(sc.Text()); t != "" {
			out = append(out, t)
		}
	}
	return out
}
