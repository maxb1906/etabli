package actions

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maxb1906/etabli/purge/internal/sys"
	safety "github.com/maxb1906/socle/v2/safety/filet"
	"github.com/maxb1906/socle/v2/winutil"
)

type fakeSys struct {
	paths    sys.Paths
	accounts map[string]string
	deleted  []string
	tasks    []sys.Task
	removed  []string
	reg      []string
	filters  []string
	wfp      []string
	av       []sys.AVEntry
	runs     []string
	stopped  []string
}

func (f *fakeSys) Paths() sys.Paths       { return f.paths }
func (f *fakeSys) CurrentUserSID() string { return "S-1-5-21-1-1001" }
func (f *fakeSys) ResolveSID(s string) (string, bool) {
	n, ok := f.accounts[s]
	return n, ok
}
func (f *fakeSys) DeleteProfileWMI(sid string) error   { f.deleted = append(f.deleted, sid); return nil }
func (f *fakeSys) ServiceState(string) (string, error) { return "stopped", nil }
func (f *fakeSys) StopService(_ context.Context, n string) error {
	f.stopped = append(f.stopped, n)
	return nil
}
func (f *fakeSys) StartService(string) error                { return nil }
func (f *fakeSys) DeleteService(n string) error             { f.removed = append(f.removed, "svc:"+n); return nil }
func (f *fakeSys) KillProcess(string) (int, error)          { return 1, nil }
func (f *fakeSys) StartProcess(string, ...string) error     { return nil }
func (f *fakeSys) Tasks() ([]sys.Task, error)               { return f.tasks, nil }
func (f *fakeSys) TaskXML(p string) (string, error)         { return "<Task>" + p + "</Task>", nil }
func (f *fakeSys) DeleteTask(p string) error                { f.removed = append(f.removed, "task:"+p); return nil }
func (f *fakeSys) RegisterTask(p, xml string) error         { f.reg = append(f.reg, p+"="+xml); return nil }
func (f *fakeSys) MiniFilters() ([]string, error)           { return f.filters, nil }
func (f *fakeSys) WFPProviders() ([]string, error)          { return f.wfp, nil }
func (f *fakeSys) SecurityCenterAV() ([]sys.AVEntry, error) { return f.av, nil }
func (f *fakeSys) DeleteSecurityCenterAV(g string) error {
	f.removed = append(f.removed, "sc:"+g)
	return nil
}
func (f *fakeSys) FreeSpace(string) (uint64, error) { return 50 << 30, nil }
func (f *fakeSys) Run(_ context.Context, _ time.Duration, name string, args ...string) (winutil.CmdOutput, error) {
	f.runs = append(f.runs, filepath.Base(name)+" "+strings.Join(args, " "))
	if strings.Contains(strings.Join(args, " "), "/dstatus") {
		return winutil.CmdOutput{Stdout: []byte("Last 5 characters of installed product key: ABCDE\n")}, nil
	}
	return winutil.CmdOutput{}, nil
}

func mk(t *testing.T, p string, size int, age time.Duration) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, make([]byte, size), 0o644)
	if age > 0 {
		old := time.Now().Add(-age)
		os.Chtimes(p, old, old)
	}
}

func fileTime(t time.Time) (uint32, uint32) {
	v := uint64(t.UnixNano()/100) + 116444736000000000
	return uint32(v >> 32), uint32(v)
}

func setup(t *testing.T) (*Ctx, *fakeSys, *winutil.MemRegistry) {
	root := t.TempDir()
	j := func(p ...string) string { return filepath.Join(append([]string{root}, p...)...) }
	paths := sys.Paths{Windows: j("Windows"), SystemDrive: root, ProgramData: j("ProgramData"), ProgramFiles: []string{j("Program Files"), j("Program Files (x86)")},
		UsersDir: j("Users"), UserTemp: j("Users", "tech", "Temp"), UserLocalApp: j("Users", "tech", "AppData", "Local"), UserRoamApp: j("Users", "tech", "AppData", "Roaming"),
		UserProfile: j("Users", "tech"), DataDir: j("ProgramData", "Purge")}
	reg := winutil.NewMemRegistry()
	pl := func(sid, path string, last time.Time) {
		k := profileList + `\` + sid
		reg.Set(winutil.HKLM, k, winutil.Value{Name: "ProfileImagePath", Type: winutil.RegExpandSZ, Str: path})
		reg.Set(winutil.HKLM, k, winutil.DWORD("State", 0))
		if !last.IsZero() {
			hi, lo := fileTime(last)
			reg.Set(winutil.HKLM, k, winutil.DWORD("LocalProfileUnloadTimeHigh", hi))
			reg.Set(winutil.HKLM, k, winutil.DWORD("LocalProfileUnloadTimeLow", lo))
		}
	}
	now := time.Now()
	pl("S-1-5-18", j("Windows", "system32", "config", "systemprofile"), time.Time{})
	pl("S-1-5-21-1-1001", j("Users", "tech"), now)                         // courant
	pl("S-1-5-21-1-1002", j("Users", "ancien"), now.AddDate(0, 0, -200))   // inactif
	pl("S-1-5-21-1-1003", j("Users", "actif"), now.AddDate(0, 0, -3))      // actif
	pl("S-1-5-21-1-1004", j("Users", "connecte"), now.AddDate(0, 0, -300)) // chargé
	pl("S-1-5-21-1-1005", j("Users", "disparu"), now.AddDate(0, 0, -10))   // sans dossier
	pl("S-1-5-21-1-1006", j("Users", "TEMP"), now)                         // .bak
	pl("S-1-5-21-1-1006.bak", j("Users", "marie"), now.AddDate(0, 0, -1))
	pl("S-1-5-21-1-1007", j("Users", "parti"), now.AddDate(0, 0, -5)) // SID inconnu
	reg.Set(winutil.HKLM, profileGuid+`\{AAA}`, winutil.SZ("SidString", "S-1-5-21-1-1002"))
	reg.CreateKey(winutil.HKU, "S-1-5-21-1-1004")
	for _, u := range []string{"tech", "ancien", "actif", "connecte", "TEMP", "marie", "parti", "orphelin", "Public", "Default"} {
		mk(t, j("Users", u, "NTUSER.DAT"), 1000, 0)
	}
	mk(t, j("Users", "ancien", "Documents", "a.docx"), 5000, 0)
	mk(t, j("Users", "ancien", "Desktop", "PC_ancien_2026.baluchon"), 300, 0)
	// Résidus McAfee (produit désinstallé) + entrée orpheline générique.
	mk(t, j("Program Files", "McAfee", "x.dll"), 2000, 0)
	reg.Set(winutil.HKLM, servicesKey+`\mfehidk`, winutil.DWORD("Type", 1))
	reg.Set(winutil.HKLM, servicesKey+`\McAfeeFramework`, winutil.DWORD("Type", 0x10))
	reg.Set(winutil.HKLM, servicesKey+`\McAfeeFramework`, winutil.SZ("ImagePath", `"`+j("Program Files", "McAfee", "absent.exe")+`"`))
	reg.Set(winutil.HKLM, `SOFTWARE\McAfee\Agent`, winutil.SZ("v", "1"))
	un := uninstallKeys[0].Path
	reg.Set(winutil.HKLM, un+`\McAfeeLive`, winutil.SZ("DisplayName", "McAfee LiveSafe"))
	reg.Set(winutil.HKLM, un+`\McAfeeLive`, winutil.SZ("UninstallString", `"`+j("Program Files", "McAfee", "uninst.exe")+`" /x`))
	reg.Set(winutil.HKLM, un+`\Vieux`, winutil.SZ("DisplayName", "Vieux logiciel"))
	reg.Set(winutil.HKLM, un+`\Vieux`, winutil.SZ("UninstallString", j("Program Files", "Vieux", "unins000.exe")))
	reg.Set(winutil.HKLM, un+`\Msi`, winutil.SZ("DisplayName", "Paquet MSI"))
	reg.Set(winutil.HKLM, un+`\Msi`, winutil.SZ("UninstallString", "MsiExec.exe /X{123}"))
	os.MkdirAll(j("Program Files", "Editeur", "Vide", "Sous"), 0o755)
	// Caches.
	mk(t, j("Users", "tech", "Temp", "vieux.tmp"), 4000, 30*24*time.Hour)
	mk(t, j("Users", "tech", "Temp", "recent.tmp"), 4000, 0)
	mk(t, j("Windows", "SoftwareDistribution", "Download", "kb.cab"), 9000, 0)
	mk(t, j("Windows", "System32", "catroot2", "edb.log"), 100, 0)
	mk(t, j("Users", "tech", "AppData", "Local", "IconCache.db"), 700, 0)
	mk(t, j("ProgramData", "Microsoft", "Windows", "WER", "ReportArchive", "r1", "Report.wer"), 1500, 60*24*time.Hour)
	fs := &fakeSys{paths: paths, accounts: map[string]string{"S-1-5-21-1-1001": `PC\tech`, "S-1-5-21-1-1002": `PC\ancien`, "S-1-5-21-1-1003": `PC\actif`,
		"S-1-5-21-1-1004": `PC\connecte`, "S-1-5-21-1-1005": `PC\disparu`, "S-1-5-21-1-1006": `PC\marie`},
		tasks:   []sys.Task{{Path: `\McAfee\Update`, Command: j("Program Files", "McAfee", "upd.exe")}, {Path: `\Autre`, Command: j("absent.exe")}, {Path: `\OK`, Command: j("Users", "tech", "NTUSER.DAT")}},
		filters: []string{"mfehidk", "WdFilter"}, av: []sys.AVEntry{{Name: "McAfee VirusScan", Path: j("absent", "mc.exe"), GUID: "{G1}"}, {Name: "Windows Defender", Path: "", GUID: "{D}"}}}
	out := t.TempDir()
	jn, _ := safety.NewJournal("purge", filepath.Join(out, "journal.jsonl"), filepath.Join(paths.DataDir, "history.jsonl"))
	c := &Ctx{Context: context.Background(), Reg: reg, Sys: fs, Paths: paths, Now: now, Admin: true, Vendors: BuiltinVendors(),
		Trash: &safety.Trash{Root: filepath.Join(paths.DataDir, "Corbeille")}, Journal: jn, RegDir: filepath.Join(out, "artefacts", "reg"),
		Opts: Options{Profile: ProfileStandard}}
	c.Opts.Defaults()
	return c, fs, reg
}

func byID(p *safety.Plan) map[string]safety.Action {
	m := map[string]safety.Action{}
	for _, a := range p.Actions {
		m[a.ID] = a
	}
	return m
}

func TestPlanDetection(t *testing.T) {
	c, _, _ := setup(t)
	p := BuildPlan(c)
	m := byID(p)
	expect := map[string]bool{ // id → coché en profil standard
		"profiles.delete:S-1-5-21-1-1002":     true,
		"profiles.delete:S-1-5-21-1-1007":     true,
		"profiles.orphan_key:S-1-5-21-1-1005": true,
		"profiles.repair_bak:S-1-5-21-1-1006": false,
		"profiles.orphan_folder:orphelin":     true,
		"residues.tool:mcafee":                false,
		"residues.clean:mcafee":               false,
		"generic.task:\\Autre":                true,
		"cache.temp.user":                     true,
		"cache.wer.system":                    true,
		"cache.wu":                            false,
		"cache.icons":                         false,
		"profiles.baluchon_archives":          false,
	}
	for id, sel := range expect {
		a, ok := m[id]
		if !ok {
			t.Errorf("action %s absente", id)
			continue
		}
		if a.Selected != sel {
			t.Errorf("%s : coché=%v, attendu %v", id, a.Selected, sel)
		}
	}
	for _, forbidden := range []string{"profiles.delete:S-1-5-21-1-1001", "profiles.delete:S-1-5-21-1-1003", "profiles.delete:S-1-5-21-1-1004", "profiles.orphan_folder:Public", "generic.uninstall:HKEY_LOCAL_MACHINE\\" + uninstallKeys[0].Path + "\\Msi"} {
		if _, ok := m[forbidden]; ok {
			t.Errorf("%s ne doit pas être proposé", forbidden)
		}
	}
	if _, ok := m["generic.uninstall:HKEY_LOCAL_MACHINE\\"+uninstallKeys[0].Path+"\\Vieux"]; !ok {
		t.Error("entrée orpheline générique absente")
	}
	if a := m["residues.tool:mcafee"]; a.Params["missing"] != "1" || a.Risk != "high" {
		t.Errorf("%+v", a)
	}
	if a := m["residues.clean:mcafee"]; len(a.Warnings) == 0 || !strings.Contains(a.Params["sc"], "{G1}") || strings.Contains(a.Params["sc"], "{D}") {
		t.Errorf("%+v", a)
	}
	if m["profiles.delete:S-1-5-21-1-1002"].Size < 6000 {
		t.Error("taille du profil")
	}
	// Poste recyclé : tous les profils non protégés et les archives Baluchon.
	c.Opts.Profile = ProfileRecycle
	m = byID(BuildPlan(c))
	if !m["profiles.baluchon_archives"].Selected {
		t.Error("archives Baluchon non cochées en poste recyclé")
	}
	if _, ok := m["profiles.delete:S-1-5-21-1-1003"]; !ok {
		t.Error("profil actif non proposé en poste recyclé")
	}
	if _, ok := m["profiles.delete:S-1-5-21-1-1004"]; ok {
		t.Error("profil chargé proposé")
	}
}

func TestExecuteUndo(t *testing.T) {
	c, fs, reg := setup(t)
	p := BuildPlan(c)
	Select(p, []string{"profiles.delete:S-1-5-21-1-1002", "profiles.repair_bak:*", "cache.temp.user", "cache.wu", "residues.clean:mcafee", "generic.task:*", "cache.icons", "profiles.orphan_key:*"})
	rep, err := Execute(c, p, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rep.Results {
		if r.Status != Done {
			t.Errorf("%s : %s %s", r.ID, r.Status, r.Error)
		}
	}
	if !rep.Reboot || rep.Freed() == 0 || rep.Status() != "ok" {
		t.Fatalf("%+v", rep)
	}
	j := func(p ...string) string { return filepath.Join(append([]string{c.Paths.SystemDrive}, p...)...) }
	if exists(j("Users", "ancien")) || reg.Exists(winutil.HKLM, profileList+`\S-1-5-21-1-1002`) || reg.Exists(winutil.HKLM, profileGuid+`\{AAA}`) {
		t.Fatal("profil non supprimé")
	}
	if exists(j("Users", "tech", "Temp", "vieux.tmp")) || !exists(j("Users", "tech", "Temp", "recent.tmp")) {
		t.Fatal("temp")
	}
	if exists(j("Windows", "SoftwareDistribution")) {
		t.Fatal("WU non renommé")
	}
	if v, _ := winutil.GetString(reg, winutil.HKLM, profileList+`\S-1-5-21-1-1006`, "ProfileImagePath"); !strings.HasSuffix(v, "marie") || reg.Exists(winutil.HKLM, profileList+`\S-1-5-21-1-1006.bak`) {
		t.Fatal("réparation .bak : " + v)
	}
	if exists(j("Program Files", "McAfee")) || reg.Exists(winutil.HKLM, `SOFTWARE\McAfee`) || !contains(fs.removed, "sc:{G1}") || !contains(fs.removed, "svc:McAfeeFramework") || !contains(fs.removed, `task:\McAfee\Update`) {
		t.Fatalf("résidus : %v", fs.removed)
	}
	if !reg.Exists(winutil.HKLM, servicesKey+`\mfehidk`) {
		t.Fatal("pilote noyau supprimé à la main !")
	}
	// Annulation de chaque entrée réversible, de la plus récente à la plus ancienne.
	hist, _ := safety.History(filepath.Join(c.Paths.DataDir, "history.jsonl"))
	undone := 0
	for _, h := range hist {
		if !h.Reversible {
			continue
		}
		if err := Undo(c, h.Entry); err != nil {
			t.Errorf("annulation %s (%s) : %v", h.Action, h.Target, err)
			continue
		}
		undone++
	}
	if undone < 6 {
		t.Fatalf("seulement %d annulations", undone)
	}
	if !exists(j("Users", "ancien", "Documents", "a.docx")) || !reg.Exists(winutil.HKLM, profileList+`\S-1-5-21-1-1002`) || !reg.Exists(winutil.HKLM, profileGuid+`\{AAA}`) {
		t.Fatal("profil non restauré")
	}
	if !exists(j("Windows", "SoftwareDistribution", "Download", "kb.cab")) || !exists(j("Program Files", "McAfee", "x.dll")) {
		t.Fatal("WU / résidus non restaurés")
	}
	if !reg.Exists(winutil.HKLM, profileList+`\S-1-5-21-1-1006.bak`) || !reg.Exists(winutil.HKLM, servicesKey+`\McAfeeFramework`) || len(fs.reg) == 0 {
		t.Fatal("réparation, service ou tâche non restaurés")
	}
}

func TestSafetyGuards(t *testing.T) {
	c, _, _ := setup(t)
	p := BuildPlan(c)
	Select(p, []string{"profiles.delete:S-1-5-21-1-1002"})
	// Hors Windows, le point de restauration échoue : refus sans --no-restore-point.
	if _, err := Execute(c, p, false); err == nil {
		t.Fatal("exécution sans point de restauration acceptée")
	}
	if !exists(filepath.Join(c.Paths.UsersDir, "ancien")) {
		t.Fatal("modification malgré le refus")
	}
	// Action admin sans droits : ignorée.
	c.Admin = false
	Select(p, []string{"profiles.delete:S-1-5-21-1-1002", "cache.temp.user"})
	Scope(p, "user")
	if len(p.SelectedActions()) != 1 {
		t.Fatal("scope user")
	}
	// Profil chargé entre la simulation et l'exécution : refusé.
	c.Admin = true
	c.Reg.CreateKey(winutil.HKU, "S-1-5-21-1-1002")
	Select(p, []string{"profiles.delete:S-1-5-21-1-1002"})
	rep, _ := Execute(c, p, true)
	if rep.Results[0].Status != Failed || rep.Status() != "fail" {
		t.Fatalf("%+v", rep.Results)
	}
	// Outil officiel absent : échec explicite.
	Select(p, []string{"residues.tool:mcafee"})
	rep, _ = Execute(c, p, true)
	if rep.Results[0].Status != Failed || !strings.Contains(rep.Results[0].Error, "absent") {
		t.Fatal(rep.Results)
	}
}

func TestNoTrashUsesWMI(t *testing.T) {
	c, fs, _ := setup(t)
	c.Opts.NoTrash = true
	p := BuildPlan(c)
	Select(p, []string{"profiles.delete:S-1-5-21-1-1002"})
	if p.Totals().Irreversible != 1 {
		t.Fatal("doit être irréversible")
	}
	if _, err := Execute(c, p, true); err != nil || !contains(fs.deleted, "S-1-5-21-1-1002") {
		t.Fatal(err, fs.deleted)
	}
}

func TestIsTempProfile(t *testing.T) {
	for p, want := range map[string]bool{
		`C:\Users\TEMP`: true, `C:\Users\TEMP.ACME.000`: true, `C:\Users\temp`: true,
		`C:\Users\jdupont`: false, `C:\Users\tempo`: false, `C:\Users\RUNNER~1\AppData\Local\Temp\x\Users\ancien`: false,
	} {
		if IsTempProfile(p) != want {
			t.Errorf("%s : %v", p, !want)
		}
	}
}

func TestHelpers(t *testing.T) {
	if exePath(`"C:\Program Files\X\u.exe" /S`) != `C:\Program Files\X\u.exe` || exePath(`C:\X\unins000.exe /SILENT`) != `C:\X\unins000.exe` {
		t.Fatal("exePath")
	}
	if k := ParseOSPPKeys("---\nLast 5 characters of installed product key: 6MWKP\nLast 5 characters of installed product key: X\n"); len(k) != 1 || k[0] != "6MWKP" {
		t.Fatal(k)
	}
	if _, err := LoadVendors([]byte("- {nom: x}")); err == nil {
		t.Fatal("signature sans id acceptée")
	}
	if len(BuiltinVendors()) < 10 {
		t.Fatal("base de signatures")
	}
	if decode([]byte{'o', 0, 'k', 0}) != "ok" {
		t.Fatal("decode")
	}
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
