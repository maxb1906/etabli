package collect

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maxb1906/etabli/loupe/internal/rules"
	"github.com/maxb1906/etabli/pkg/winutil"
)

type fakeSys struct {
	dumpDir string
	snaps   [][]ProcSample
	i       int
}

func (f *fakeSys) LastBootTime() (time.Time, error) { return time.Now().Add(-20 * 24 * time.Hour), nil }
func (f *fakeSys) Uptime() time.Duration            { return 0 }
func (f *fakeSys) Processes() ([]ProcSample, error) {
	// Au-delà des instantanés prévus, l'échantillonnage s'arrête (erreur) :
	// le test ne dépend plus de la vitesse de la machine.
	if f.i >= len(f.snaps) {
		return nil, errors.New("plus d'instantané")
	}
	s := f.snaps[f.i]
	f.i++
	return s, nil
}
func (f *fakeSys) Memory() (MemInfo, error) {
	return MemInfo{TotalMo: 8000, EngagementPct: 95, EngagementMo: 11000, LimiteMo: 11600}, nil
}
func (f *fakeSys) StartupFolders() []StartupFile {
	return []StartupFile{{Name: "Teams.lnk", Target: `C:\x\Teams.lnk`}}
}
func (f *fakeSys) LogonTasks() ([]LogonTask, error) {
	return []LogonTask{{Path: `\Updater`, Command: `C:\u.exe`, Enabled: true}}, nil
}
func (f *fakeSys) Reliability(time.Time) ([]RelRecord, error) {
	now := time.Now()
	var out []RelRecord
	for i := 0; i < 4; i++ {
		out = append(out, RelRecord{Source: "Microsoft-Windows-WindowsUpdateClient", EventID: 20, Product: "KB5000001", Time: now.Add(-time.Duration(i) * 24 * time.Hour)})
	}
	for i := 0; i < 6; i++ {
		out = append(out, RelRecord{Source: "Application Error", EventID: 1000, Product: "OUTLOOK.EXE", Time: now.Add(-time.Hour)})
	}
	return out, nil
}
func (f *fakeSys) StabilityIndex() (float64, error) { return 3.2, nil }
func (f *fakeSys) DriverInfo(m string) (DriverInfo, error) {
	return DriverInfo{Company: "Intel Corporation", Version: "22.1.0.1", Date: time.Date(2023, 5, 1, 0, 0, 0, 0, time.UTC)}, nil
}
func (f *fakeSys) Reachable(h string) bool { return h != "ancien-nas" }
func (f *fakeSys) MinidumpDir() string     { return f.dumpDir }
func (f *fakeSys) NumCPU() int             { return 4 }

func ev(ch string, id int, ago time.Duration, provider string, kv ...string) winutil.Event {
	e := winutil.Event{Channel: ch, ID: id, Provider: provider, Time: time.Now().Add(-ago), Data: map[string]string{}}
	for i := 0; i+1 < len(kv); i += 2 {
		e.Data[kv[i]] = kv[i+1]
	}
	return e
}

func testEnv(t *testing.T) *Env {
	h := time.Hour
	d := 24 * h
	events := &winutil.FakeEvents{Events: []winutil.Event{
		ev(chDiagPerf, 100, 2*d, "", "BootTime", "130000", "MainPathBootTime", "60000", "BootPostBootTime", "70000"),
		ev(chDiagPerf, 100, 5*d, "", "BootTime", "50000"),
		ev(chDiagPerf, 103, 2*d, "", "Name", "Spooler", "FriendlyName", "Spouleur", "TotalTime", "9000", "DegradationTime", "8000"),
		ev(chDiagPerf, 102, 2*d, "", "Name", "netwtw10.sys", "FriendlyName", "Intel Wi-Fi", "DegradationTime", "4200"),
		ev(chSystem, 27, h, "Microsoft-Windows-Kernel-Boot", "BootType", "1"),
		ev(chGPO, 8001, 3*d, "", "PolicyElaspedTimeInSeconds", "45"),
		ev(chGPO, 5016, 3*d, "", "CSEExtensionName", "Drive Maps", "CSEElapsedTimeInMilliSeconds", "15000"),
		ev(chSystem, 7000, d, "Service Control Manager", "param1", "AcmeAgent"),
		ev(chSystem, 7000, 2*d, "Service Control Manager", "param1", "AcmeAgent"),
		ev(chSystem, 7031, 3*d, "Service Control Manager", "param1", "AcmeAgent"),
		ev(chApp, 1511, d, "Microsoft-Windows-User Profiles Service"),
		ev(chSystem, 1001, 2*d, "Microsoft-Windows-WER-SystemErrorReporting", "param1", "0x000000d1 (0x0000000000000010, 0x0000000000000002, 0x0000000000000000, 0xfffff80100001234)"),
		ev(chSystem, 41, 2*d, "Microsoft-Windows-Kernel-Power", "BugcheckCode", "209"),
		ev(chSystem, 1001, 10*d, "Microsoft-Windows-WER-SystemErrorReporting", "param1", "0x000000d1 (0x10, 0x2, 0x0, 0xfffff80100002000)"),
		ev(chSystem, 41, 4*d, "Microsoft-Windows-Kernel-Power", "BugcheckCode", "0"),
		ev(chSystem, 6008, 4*d, "EventLog"),
		ev(chSystem, 19, 6*d, "Microsoft-Windows-WHEA-Logger"),
	}}
	reg := winutil.NewMemRegistry()
	reg.Set(winutil.HKLM, `SYSTEM\CurrentControlSet\Control\Session Manager\Power`, winutil.DWORD("HiberbootEnabled", 1))
	reg.Set(winutil.HKCU, `Software\Microsoft\Windows\CurrentVersion\Run`, winutil.SZ("OneDrive", `"C:\od.exe" /background`))
	reg.Set(winutil.HKCU, `Software\Microsoft\Windows\CurrentVersion\Run`, winutil.SZ("Spotify", `C:\s.exe`))
	reg.Set(winutil.HKCU, approvedBase+"Run", winutil.Value{Name: "Spotify", Type: winutil.RegBinary, Bin: []byte{3, 0, 0, 0}})
	reg.Set(winutil.HKCU, `Network\S`, winutil.SZ("RemotePath", `\\ancien-nas\partage`))
	reg.Set(winutil.HKCU, `Network\P`, winutil.SZ("RemotePath", `\\fs01\perso`))
	dumps := t.TempDir()
	os.WriteFile(filepath.Join(dumps, "112026-01.dmp"), []byte("pas un vidage"), 0o600)
	mk := func(priv uint64, cpu time.Duration) []ProcSample {
		return []ProcSample{{PID: 10, Name: "leaky.exe", PrivateBytes: priv, CPU: cpu}, {PID: 11, Name: "calme.exe", PrivateBytes: 100 * mo}}
	}
	var snaps [][]ProcSample
	for i := 0; i < 8; i++ {
		snaps = append(snaps, mk(uint64(200+40*i)*mo, time.Duration(i)*2*time.Second))
	}
	return &Env{Ctx: context.Background(), Events: events, Reg: reg, Run: &winutil.FakeRunner{}, Sys: &fakeSys{dumpDir: dumps, snaps: snaps},
		Now: time.Now(), Admin: true, Days: 90}
}

func TestDiagnoseEndToEnd(t *testing.T) {
	env := testEnv(t)
	d, err := Diagnose(env, rules.Builtin())
	if err != nil {
		t.Fatal(err)
	}
	b := d.Boot
	if b.Source != "diagnostics-performance" || b.Dernier.TotalMs != 130000 || b.MoyenneMs != 90000 || !b.DemarrageRapide || b.TypeDernierDemarrage != "rapide" || b.UptimeJours < 19 {
		t.Fatalf("boot %+v", b)
	}
	if len(b.Degradations) != 2 || b.Degradations[0].Type != "service" {
		t.Fatalf("%+v", b.Degradations)
	}
	s := d.Session
	if s.GPO.UtilisateurMs != 45000 || len(s.GPO.CSE) != 1 || s.GPO.CSE[0].TempsMs != 15000 {
		t.Fatalf("gpo %+v", s.GPO)
	}
	if len(s.Services) != 1 || s.Services[0].Occurrences != 3 || s.Profil.Temporaire != 1 {
		t.Fatalf("%+v %+v", s.Services, s.Profil)
	}
	if s.Demarrage.Total != 4 || s.Demarrage.Actives != 3 {
		t.Fatalf("démarrage %+v", s.Demarrage)
	}
	if len(s.Lecteurs) != 2 || !s.Lecteurs[0].Joignable || s.Lecteurs[1].Joignable {
		t.Fatalf("%+v", s.Lecteurs)
	}
	bs := d.BSOD
	if bs.Total30j != 2 || bs.Brutaux30j != 1 || bs.WHEA.Total != 1 || len(bs.Minidumps) != 1 || bs.Minidumps[0].Erreur == "" {
		t.Fatalf("bsod %+v", bs)
	}
	if len(bs.Groupes) != 1 || bs.Groupes[0].Occurrences != 2 || bs.Groupes[0].CodeNom != "DRIVER_IRQL_NOT_LESS_OR_EQUAL" {
		t.Fatalf("groupes %+v", bs.Groupes)
	}
	if d.Fiabilite.MajEchec30j != 4 || *d.Fiabilite.Indice != 3.2 || d.Fiabilite.Applis[0].Plantages != 6 {
		t.Fatalf("%+v", d.Fiabilite)
	}
	ids := map[string]bool{}
	for _, c := range d.Conclusions {
		ids[strings.SplitN(c.ID, ":", 2)[0]] = true
	}
	for _, want := range []string{"boot.tres_lent", "boot.lent", "boot.slow.service", "boot.slow.driver", "uptime.demarrage_rapide", "gpo.utilisateur.lent",
		"gpo.cse.lente", "services.echecs", "profil.temporaire", "lecteur.injoignable", "bsod.recurrent", "whea.erreurs", "wu.echecs.repetes",
		"appli.plantages", "stabilite.faible", "memoire.engagee"} {
		if !ids[want] {
			t.Errorf("conclusion %s absente", want)
		}
	}
	if d.Conclusions[0].Severity != "high" && d.Conclusions[0].Severity != "critical" {
		t.Fatal("tri par gravité")
	}
	for _, c := range d.Conclusions {
		if c.ID == "wu.echecs.repetes" && c.Link != "purge:cache.wu" {
			t.Fatal("renvoi")
		}
		if strings.Contains(c.Title.FR, "{") || strings.Contains(c.Title.EN, "{") {
			t.Errorf("gabarit non résolu : %s", c.Title.FR)
		}
	}
}

func TestSamplingAndLeak(t *testing.T) {
	env := testEnv(t)
	env.SampleMinutes = 1
	env.SampleInterval = time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	env.Ctx = ctx
	p := CollectProcs(env)
	if p.Echantillon == nil || p.Echantillon.Echantillons < 5 {
		t.Fatalf("%+v", p.Echantillon)
	}
	if len(p.Fuites) != 1 || p.Fuites[0].Nom != "leaky.exe" {
		t.Fatalf("%+v", p.Fuites)
	}
}

func TestAnalyzeSamplesCPU(t *testing.T) {
	t0 := time.Now()
	samples := [][]ProcSample{
		{{PID: 1, Name: "a", CPU: 0}},
		{{PID: 1, Name: "a", CPU: 4 * time.Second}},
	}
	sp, _ := AnalyzeSamples(samples, []time.Time{t0, t0.Add(2 * time.Second)}, 4)
	if sp.TopCPU[0].CPUMoyen != 50 {
		t.Fatal(sp.TopCPU[0])
	}
}

func TestFallbackBoots(t *testing.T) {
	env := testEnv(t)
	env.Events = &winutil.FakeEvents{Events: []winutil.Event{ev(chSystem, 12, time.Hour, "Microsoft-Windows-Kernel-General")}}
	b := CollectBoot(env)
	if b.Source != "kernel-general" || len(b.Historique) != 1 || len(env.gaps) == 0 {
		t.Fatalf("%+v", b)
	}
}

func TestParsers(t *testing.T) {
	bat, err := ParseBatteryXML([]byte(`<?xml version="1.0"?><BatteryReport xmlns="http://schemas.microsoft.com/battery/2012"><Batteries><Battery><Id>DELL 1</Id><Manufacturer>SMP</Manufacturer><DesignCapacity>60000</DesignCapacity><FullChargeCapacity>33000</FullChargeCapacity><CycleCount>420</CycleCount></Battery></Batteries></BatteryReport>`))
	if err != nil || len(bat) != 1 || bat[0].SantePct != 55 || bat[0].Cycles != 420 {
		t.Fatal(bat, err)
	}
	srum := "AppId,UserId,TimeStamp,CPU Energy Consumption,Display Energy,Foreground CPU Time,Background CPU Time\n" +
		`\Device\HarddiskVolume3\Program Files\Teams\ms-teams.exe,S-1,x,100,50,2000,3000` + "\n" +
		`\Device\HarddiskVolume3\Program Files\Teams\ms-teams.exe,S-1,x,10,0,0,0` + "\n" +
		`C:\x\calc.exe,S-1,x,1,1,0,0` + "\n"
	apps, err := ParseSRUM(strings.NewReader(srum))
	if err != nil || len(apps) != 2 || apps[0].Nom != "ms-teams.exe" || apps[0].Energie != 160 || apps[0].CPUSec != 5 {
		t.Fatal(apps, err)
	}
	if _, err := ParseSRUM(strings.NewReader("a,b\n1,2\n")); err == nil {
		t.Fatal("CSV sans colonnes reconnues accepté")
	}
	if decodeOEM([]byte{0x82}) != "é" {
		t.Fatal(decodeOEM([]byte{0x82}))
	}
	mod, img, bucket := ParseAnalyze("blah\nMODULE_NAME: netwtw10\nIMAGE_NAME:  netwtw10.sys\nFAILURE_BUCKET_ID:  AV_netwtw10!foo\n")
	if mod != "netwtw10" || img != "netwtw10.sys" || bucket != "AV_netwtw10!foo" {
		t.Fatal(mod, img, bucket)
	}
	if UNCHost(`\\srv\share\x`) != "srv" {
		t.Fatal("UNCHost")
	}
}
