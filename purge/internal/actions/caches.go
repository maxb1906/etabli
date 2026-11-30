package actions

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/maxb1906/etabli/pkg/contract"
	"github.com/maxb1906/etabli/pkg/safety"
	"github.com/maxb1906/etabli/pkg/winutil"
	"github.com/maxb1906/etabli/purge/internal/sys"
)

type cachesFamily struct{}

func (cachesFamily) ID() string { return "cache" }

func (c *Ctx) win(p ...string) string {
	return filepath.Join(append([]string{c.Paths.Windows}, p...)...)
}

func (f cachesFamily) Plan(c *Ctx) []safety.Action {
	all := []string{ProfilePrudent, ProfileStandard, ProfileRecycle}
	var out []safety.Action
	add := func(a safety.Action, profiles ...string) {
		a.Category = "caches"
		a.Selected = selectedIn(c.Opts.Profile, profiles...)
		out = append(out, a)
	}
	// Fichiers temporaires.
	for _, tmp := range []struct {
		kind, dir string
		admin     bool
	}{{"cache.temp.user", c.Paths.UserTemp, false}, {"cache.temp.system", c.win("Temp"), true}} {
		size, n := olderSize(tmp.dir, c.Opts.TempDays, c.Now)
		if n == 0 {
			continue
		}
		add(safety.Action{ID: tmp.kind, Kind: tmp.kind, Risk: contract.RiskLow, Admin: tmp.admin, Size: size,
			Title:  t(fmt.Sprintf("Fichiers temporaires de plus de %d jours (%d fichiers) : %s", c.Opts.TempDays, n, tmp.dir), fmt.Sprintf("Temporary files older than %d days (%d files): %s", c.Opts.TempDays, n, tmp.dir)),
			Steps:  []safety.Step{{Kind: "delete", Target: tmp.dir, Detail: t("fichiers verrouillés ignorés", "locked files skipped")}},
			Params: map[string]string{"dir": tmp.dir, "days": fmt.Sprint(c.Opts.TempDays)}}, all...)
	}
	// Rapports WER anciens.
	for _, w := range []struct {
		kind, base string
		admin      bool
	}{{"cache.wer.user", filepath.Join(c.Paths.UserLocalApp, "Microsoft", "Windows", "WER"), false}, {"cache.wer.system", filepath.Join(c.Paths.ProgramData, "Microsoft", "Windows", "WER"), true}} {
		var size int64
		var n int
		for _, sub := range []string{"ReportArchive", "ReportQueue"} {
			s, k := olderSize(filepath.Join(w.base, sub), c.Opts.WERDays, c.Now)
			size, n = size+s, n+k
		}
		if n == 0 {
			continue
		}
		add(safety.Action{ID: w.kind, Kind: w.kind, Risk: contract.RiskLow, Admin: w.admin, Size: size,
			Title:  t(fmt.Sprintf("Rapports d'erreurs Windows de plus de %d jours (%d fichiers)", c.Opts.WERDays, n), fmt.Sprintf("Windows error reports older than %d days (%d files)", c.Opts.WERDays, n)),
			Steps:  []safety.Step{{Kind: "delete", Target: w.base + `\ReportArchive, ReportQueue`}},
			Params: map[string]string{"base": w.base, "days": fmt.Sprint(c.Opts.WERDays)}}, all...)
	}
	// Delivery Optimization.
	doDir := c.win("ServiceProfiles", "NetworkService", "AppData", "Local", "Microsoft", "Windows", "DeliveryOptimization", "Cache")
	if size, _ := safety.DirSize(doDir); size > 0 {
		add(safety.Action{ID: "cache.do", Kind: "cache.do", Risk: contract.RiskLow, Admin: true, Size: size,
			Title:  t("Cache de l'Optimisation de la distribution", "Delivery Optimization cache"),
			Steps:  []safety.Step{{Kind: "service-stop", Target: "DoSvc"}, {Kind: "delete", Target: doDir}, {Kind: "service-start", Target: "DoSvc"}},
			Params: map[string]string{"dir": doDir}}, all...)
	}
	// Icônes et miniatures (utilisateur courant).
	var iconSize int64
	for _, p := range iconFiles(c) {
		if st, err := os.Stat(p); err == nil {
			iconSize += st.Size()
		}
	}
	add(safety.Action{ID: "cache.icons", Kind: "cache.icons", Risk: contract.RiskLow, Size: iconSize,
		Title:    t("Reconstruire le cache des icônes et des miniatures", "Rebuild the icon and thumbnail cache"),
		Steps:    []safety.Step{{Kind: "process-stop", Target: "explorer.exe"}, {Kind: "delete", Target: `IconCache.db, iconcache_*.db, thumbcache_*.db`}, {Kind: "run", Target: "explorer.exe"}},
		Warnings: []contract.Text{t("Le bureau et la barre des tâches disparaissent quelques secondes.", "Desktop and taskbar disappear for a few seconds.")}})
	// Polices.
	fontDir := c.win("ServiceProfiles", "LocalService", "AppData", "Local", "FontCache")
	add(safety.Action{ID: "cache.fonts", Kind: "cache.fonts", Risk: contract.RiskLow, Admin: true, Reboot: true,
		Title:  t("Reconstruire le cache des polices", "Rebuild the font cache"),
		Steps:  []safety.Step{{Kind: "service-stop", Target: "FontCache, FontCache3.0.0.0"}, {Kind: "delete", Target: fontDir + `\*, FNTCACHE.DAT`}, {Kind: "service-start", Target: "FontCache"}},
		Params: map[string]string{"dir": fontDir}})
	// Windows Update (renommage réversible).
	sd := c.win("SoftwareDistribution")
	if exists(sd) {
		size, _ := safety.DirSize(filepath.Join(sd, "Download"))
		add(safety.Action{ID: "cache.wu", Kind: "cache.wu", Risk: contract.RiskMedium, Admin: true, Reversible: true, Size: size,
			Title: t("Réinitialiser le cache Windows Update", "Reset the Windows Update cache"),
			Steps: []safety.Step{
				{Kind: "service-stop", Target: "wuauserv, bits, cryptsvc, msiserver"},
				{Kind: "rename", Target: sd + " → SoftwareDistribution.purge-<date>"},
				{Kind: "rename", Target: c.win("System32", "catroot2") + " → catroot2.purge-<date>"},
				{Kind: "service-start", Target: "wuauserv, bits, cryptsvc"},
			}})
	}
	add(safety.Action{ID: "cache.store", Kind: "cache.store", Risk: contract.RiskLow,
		Title: t("Réinitialiser le cache du Microsoft Store (wsreset)", "Reset the Microsoft Store cache (wsreset)"),
		Steps: []safety.Step{{Kind: "run", Target: "wsreset.exe -i"}}})
	add(safety.Action{ID: "cache.store_register", Kind: "cache.store_register", Risk: contract.RiskLow,
		Title: t("Réenregistrer le paquet Microsoft Store pour l'utilisateur", "Re-register the Microsoft Store package for the user"),
		Steps: []safety.Step{{Kind: "run", Target: "Add-AppxPackage -Register …\\Microsoft.WindowsStore*\\AppxManifest.xml"}}})
	add(safety.Action{ID: "cache.integrity", Kind: "cache.integrity", Risk: contract.RiskMedium, Admin: true,
		Title:    t("Réparer l'intégrité système (DISM /RestoreHealth puis sfc /scannow)", "Repair system integrity (DISM /RestoreHealth then sfc /scannow)"),
		Steps:    []safety.Step{{Kind: "run", Target: "DISM /Online /Cleanup-Image /RestoreHealth"}, {Kind: "run", Target: "sfc /scannow"}},
		Warnings: []contract.Text{t("Durée : 10 à 40 minutes ; DISM peut contacter Windows Update.", "Duration: 10 to 40 minutes; DISM may contact Windows Update.")}})
	if wo := filepath.Join(c.Paths.SystemDrive+string(filepath.Separator), "Windows.old"); exists(wo) {
		size, _ := safety.DirSize(wo)
		add(safety.Action{ID: "cache.windowsold", Kind: "cache.windowsold", Risk: contract.RiskHigh, Admin: true, Size: size,
			Title:    t(fmt.Sprintf("Supprimer Windows.old (%s)", safety.HumanSize(size)), fmt.Sprintf("Delete Windows.old (%s)", safety.HumanSize(size))),
			Steps:    []safety.Step{{Kind: "run", Target: "cleanmgr /sagerun (Previous Installations)"}},
			Warnings: []contract.Text{t("Irréversible : plus de retour à la version précédente de Windows.", "Irreversible: no more rollback to the previous Windows version.")}},
			ProfileRecycle)
	}
	return out
}

func iconFiles(c *Ctx) []string {
	out := []string{filepath.Join(c.Paths.UserLocalApp, "IconCache.db")}
	for _, pat := range []string{"iconcache_*.db", "thumbcache_*.db"} {
		m, _ := filepath.Glob(filepath.Join(c.Paths.UserLocalApp, "Microsoft", "Windows", "Explorer", pat))
		out = append(out, m...)
	}
	return out
}

func deleteContents(dir string) int64 {
	var freed int64
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		size, _ := safety.DirSize(p)
		if os.RemoveAll(p) == nil {
			freed += size
		}
	}
	return freed
}

func tail(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.TrimSpace(strings.Join(lines, " | "))
}

func (f cachesFamily) Apply(c *Ctx, a safety.Action) (Applied, error) {
	done := func(target, detail string, freed int64, err error) (Applied, error) {
		c.record(a, target, safety.EntryDone, detail, nil, err)
		return Applied{Freed: freed, Reboot: a.Reboot && err == nil, Detail: detail}, err
	}
	switch a.Kind {
	case "cache.temp.user", "cache.temp.system":
		var days int
		fmt.Sscan(a.Params["days"], &days)
		freed, n := removeOlder(a.Params["dir"], days, c.Now)
		return done(a.Params["dir"], fmt.Sprintf("%d fichiers supprimés", n), freed, nil)
	case "cache.wer.user", "cache.wer.system":
		var days int
		fmt.Sscan(a.Params["days"], &days)
		var freed int64
		var n int
		for _, sub := range []string{"ReportArchive", "ReportQueue"} {
			fr, k := removeOlder(filepath.Join(a.Params["base"], sub), days, c.Now)
			freed, n = freed+fr, n+k
		}
		return done(a.Params["base"], fmt.Sprintf("%d fichiers supprimés", n), freed, nil)
	case "cache.do":
		if err := c.Sys.StopService(c, "DoSvc"); err != nil {
			c.logf("DoSvc : %v", err)
		}
		freed := deleteContents(a.Params["dir"])
		c.Sys.StartService("DoSvc")
		return done(a.Params["dir"], "cache vidé", freed, nil)
	case "cache.icons":
		c.Sys.KillProcess("explorer.exe")
		time.Sleep(time.Second)
		var freed int64
		for _, p := range iconFiles(c) {
			if st, err := os.Stat(p); err == nil && os.Remove(p) == nil {
				freed += st.Size()
			}
		}
		err := c.Sys.StartProcess(c.win("explorer.exe"))
		return done("IconCache", "cache des icônes supprimé, Explorateur relancé", freed, err)
	case "cache.fonts":
		for _, s := range []string{"FontCache", "FontCache3.0.0.0"} {
			c.Sys.StopService(c, s)
		}
		freed := deleteContents(a.Params["dir"])
		if st, err := os.Stat(c.win("System32", "FNTCACHE.DAT")); err == nil && os.Remove(c.win("System32", "FNTCACHE.DAT")) == nil {
			freed += st.Size()
		}
		err := c.Sys.StartService("FontCache")
		return done(a.Params["dir"], "cache des polices vidé (redémarrage recommandé)", freed, err)
	case "cache.wu":
		return f.resetWU(c, a)
	case "cache.store":
		out, err := c.Sys.Run(c, 3*time.Minute, c.win("System32", "wsreset.exe"), "-i")
		return done("wsreset", fmt.Sprintf("code %d", out.Code), 0, err)
	case "cache.store_register":
		ps := `Get-AppxPackage -Name Microsoft.WindowsStore | ForEach-Object { Add-AppxPackage -DisableDevelopmentMode -Register "$($_.InstallLocation)\AppxManifest.xml" }`
		out, err := c.Sys.Run(c, 5*time.Minute, c.win("System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", ps)
		if err == nil && out.Code != 0 {
			err = fmt.Errorf("powershell : code %d : %s", out.Code, tail(string(out.Stderr), 3))
		}
		return done("Microsoft.WindowsStore", fmt.Sprintf("code %d", out.Code), 0, err)
	case "cache.integrity":
		dism, err := c.Sys.Run(c, time.Hour, c.win("System32", "Dism.exe"), "/Online", "/Cleanup-Image", "/RestoreHealth")
		c.record(a, "DISM", safety.EntryDone, fmt.Sprintf("code %d : %s", dism.Code, tail(decode(dism.Stdout), 3)), nil, err)
		if err != nil {
			return Applied{}, err
		}
		sfc, err := c.Sys.Run(c, time.Hour, c.win("System32", "sfc.exe"), "/scannow")
		detail := fmt.Sprintf("DISM code %d, sfc code %d : %s", dism.Code, sfc.Code, tail(decode(sfc.Stdout), 3))
		c.record(a, "sfc", safety.EntryDone, detail, nil, err)
		return Applied{Detail: detail, Reboot: sfc.Code != 0}, err
	case "cache.windowsold":
		return f.windowsOld(c, a)
	}
	return Applied{}, fmt.Errorf("action inconnue : %s", a.Kind)
}

// decode convertit la sortie UTF-16 de sfc (ou laisse le texte tel quel).
func decode(b []byte) string {
	if len(b) > 2 && b[1] == 0 {
		var s strings.Builder
		for i := 0; i+1 < len(b); i += 2 {
			if r := rune(b[i]) | rune(b[i+1])<<8; r != 0 {
				s.WriteRune(r)
			}
		}
		return s.String()
	}
	return string(b)
}

func (cachesFamily) resetWU(c *Ctx, a safety.Action) (Applied, error) {
	services := []string{"wuauserv", "bits", "cryptsvc", "msiserver"}
	for _, s := range services {
		if err := c.Sys.StopService(c, s); err != nil && !errors.Is(err, sys.ErrAbsent) {
			c.logf("arrêt %s : %v", s, err)
		}
	}
	suffix := ".purge-" + c.Now.Format("20060102-150405")
	var freed int64
	var firstErr error
	for _, d := range []string{c.win("SoftwareDistribution"), c.win("System32", "catroot2")} {
		if !exists(d) {
			continue
		}
		size, _ := safety.DirSize(d)
		if err := c.renamePath(a, d, d+suffix); err != nil && firstErr == nil {
			firstErr = err
		} else if err == nil {
			freed += size
		}
	}
	for _, s := range services[:3] {
		c.Sys.StartService(s)
	}
	return Applied{Detail: "dossiers renommés en *" + suffix + " (supprimables après vérification)"}, firstErr
}

const volumeCaches = `SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\VolumeCaches\Previous Installations`

func (cachesFamily) windowsOld(c *Ctx, a safety.Action) (Applied, error) {
	wo := filepath.Join(c.Paths.SystemDrive+string(filepath.Separator), "Windows.old")
	before, _ := safety.DirSize(wo)
	file, err := c.exportKeys("volumecaches", safety.KeyRef{Root: winutil.HKLM, Path: volumeCaches})
	if err != nil {
		return Applied{}, err
	}
	const flag = "StateFlags0042"
	if err := c.Reg.Set(winutil.HKLM, volumeCaches, winutil.DWORD(flag, 2)); err != nil {
		return Applied{}, err
	}
	out, err := c.Sys.Run(c, 2*time.Hour, c.win("System32", "cleanmgr.exe"), "/sagerun:42")
	c.Reg.DeleteValue(winutil.HKLM, volumeCaches, flag)
	after, _ := safety.DirSize(wo)
	detail := fmt.Sprintf("cleanmgr code %d (export : %s)", out.Code, filepath.Base(file))
	c.record(a, wo, safety.EntryDone, detail, nil, err)
	return Applied{Freed: before - after, Detail: detail}, err
}

func (cachesFamily) Undo(c *Ctx, e safety.Entry) error { return safety.UndoCommon(e, c.Reg, c.Trash) }
