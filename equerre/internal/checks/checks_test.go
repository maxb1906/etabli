package checks

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/maxb1906/etabli/equerre/internal/engine"
	"github.com/maxb1906/etabli/equerre/internal/probe"
	"github.com/maxb1906/etabli/equerre/profiles"
	"github.com/maxb1906/etabli/pkg/winutil"
)

type fake struct {
	host     string
	ds       probe.DSReg
	dn       string
	enr      []probe.Enrollment
	sc       bool
	lic      probe.WinLicense
	office   probe.OfficeInfo
	svcs     []probe.Service
	apps     []probe.App
	files    map[string]string
	avs      []probe.AV
	def      probe.Defender
	server   bool
	dns      map[string]bool
	dc       string
	offset   time.Duration
	pUser    probe.Proxy
	pWin     probe.Proxy
	printers []probe.Printer
	build    [2]int
	lastUpd  time.Time
	reboot   []string
	missing  []string
	bl       probe.BitLocker
	sb       bool
	tpm      probe.TPM
	admins   []string
	laps     probe.LAPS
	fw       map[string]bool
	pnp      []probe.Device
	free     uint64
	ram      uint64
	reg      *winutil.MemRegistry
	script   int
	slow     bool
}

func (f *fake) Hostname() string                         { return f.host }
func (f *fake) Admin() bool                              { return true }
func (f *fake) DSReg() (probe.DSReg, error)              { return f.ds, nil }
func (f *fake) ComputerDN() (string, error)              { return f.dn, nil }
func (f *fake) Enrollments() ([]probe.Enrollment, error) { return f.enr, nil }
func (f *fake) SecureChannel(context.Context) (bool, string, error) {
	return f.sc, "Trusted DC Connection Status", nil
}
func (f *fake) WindowsLicense() (probe.WinLicense, error) { return f.lic, nil }
func (f *fake) Office() (probe.OfficeInfo, error)         { return f.office, nil }
func (f *fake) Services() ([]probe.Service, error)        { return f.svcs, nil }
func (f *fake) Apps() ([]probe.App, error)                { return f.apps, nil }
func (f *fake) FileVersion(p string) (string, bool)       { v, ok := f.files[p]; return v, ok && v != "" }
func (f *fake) FileExists(p string) bool                  { _, ok := f.files[p]; return ok }
func (f *fake) AntiVirus() ([]probe.AV, error)            { return f.avs, nil }
func (f *fake) Defender() (probe.Defender, error)         { return f.def, nil }
func (f *fake) IsServer() bool                            { return f.server }
func (f *fake) Resolve(_ context.Context, n string) ([]string, error) {
	if f.dns[n] {
		return []string{"10.0.0.1"}, nil
	}
	return nil, errors.New("NXDOMAIN")
}
func (f *fake) ResolveSRV(ctx context.Context, n string) ([]string, error) { return f.Resolve(ctx, n) }
func (f *fake) DomainController(string) (string, error) {
	if f.dc == "" {
		return "", errors.New("no DC")
	}
	return f.dc, nil
}
func (f *fake) TimeOffset(context.Context, string) (time.Duration, error) { return f.offset, nil }
func (f *fake) ProxyWinHTTP() (probe.Proxy, error)                        { return f.pWin, nil }
func (f *fake) ProxyUser() (probe.Proxy, error)                           { return f.pUser, nil }
func (f *fake) Printers() ([]probe.Printer, error)                        { return f.printers, nil }
func (f *fake) Build() (int, int)                                         { return f.build[0], f.build[1] }
func (f *fake) LastUpdate() (time.Time, error)                            { return f.lastUpd, nil }
func (f *fake) RebootPending() []string                                   { return f.reboot }
func (f *fake) MissingUpdates(context.Context) ([]string, error)          { return f.missing, nil }
func (f *fake) BitLocker(string) (probe.BitLocker, error)                 { return f.bl, nil }
func (f *fake) SecureBoot() (bool, error)                                 { return f.sb, nil }
func (f *fake) TPM() (probe.TPM, error)                                   { return f.tpm, nil }
func (f *fake) LocalAdmins() ([]string, error)                            { return f.admins, nil }
func (f *fake) LAPS() (probe.LAPS, error)                                 { return f.laps, nil }
func (f *fake) Firewall() (map[string]bool, error)                        { return f.fw, nil }
func (f *fake) PnPErrors() ([]probe.Device, error)                        { return f.pnp, nil }
func (f *fake) Disk(string) (uint64, uint64, error)                       { return f.free, 256 << 30, nil }
func (f *fake) RAM() (uint64, error)                                      { return f.ram, nil }
func (f *fake) Registry() winutil.Registry                                { return f.reg }
func (f *fake) RunScript(ctx context.Context, _ string, d time.Duration) (int, string, error) {
	if f.slow {
		select {
		case <-ctx.Done():
		case <-time.After(d):
		}
		return 0, "", context.DeadlineExceeded
	}
	return f.script, "sortie", nil
}

func good() *fake {
	activated := true
	reg := winutil.NewMemRegistry()
	reg.Set(winutil.HKLM, `SOFTWARE\Acme\Master`, winutil.SZ("Version", "2026.11"))
	return &fake{
		host: "PC-ACM-0042", ds: probe.DSReg{DomainJoined: true, AzureAdJoined: true, DomainName: "acme.local", MDMUrl: "https://enrollment.manage.microsoft.com"},
		dn: "CN=PC-ACM-0042,OU=Postes,DC=acme,DC=local", enr: []probe.Enrollment{{Provider: "MS DM Server", UPN: "x@acme.fr"}}, sc: true,
		lic:    probe.WinLicense{Name: "Windows(R), Enterprise edition", Status: 1},
		office: probe.OfficeInfo{Installed: true, Version: "16.0.18129.20158", Platform: "x64", Channel: "MonthlyEnterprise", LicenseMode: "subscription", Activated: &activated},
		svcs:   []probe.Service{{Name: "Advanced Monitoring Agent", State: "running", StartType: "auto", Path: `"C:\Agent\agent.exe" -s`}, {Name: "Spooler", State: "running", StartType: "auto"}},
		apps:   []probe.App{{Name: "7-Zip 24.08 (x64)", Version: "24.08"}, {Name: "Adobe Acrobat (64-bit)", Version: "24.1"}},
		files:  map[string]string{`C:\Agent\agent.exe`: "4.5.1.0", `C:\x.txt`: ""},
		avs:    []probe.AV{{Name: "Windows Defender", Enabled: true, UpToDate: true}},
		def:    probe.Defender{Available: true, AntivirusEnabled: true, RealTimeProtection: true, SignatureAgeDays: 1},
		dns:    map[string]bool{"intranet.acme.local": true, "_ldap._tcp.dc._msdcs.acme.local": true},
		dc:     "dc01.acme.local", offset: 2 * time.Second, pUser: probe.Proxy{Direct: true}, pWin: probe.Proxy{Direct: true},
		printers: []probe.Printer{{Name: `\\print01\Copieur-RDC`, Default: true}},
		build:    [2]int{26100, 2605}, lastUpd: time.Now().Add(-48 * time.Hour),
		bl: probe.BitLocker{Present: true, Protection: 1, Backups: []string{"entra"}}, sb: true,
		tpm:    probe.TPM{Present: true, Enabled: true, Activated: true, SpecVersion: "2.0, 0, 1.59"},
		admins: []string{`PC-ACM-0042\Administrateur`, `ACME\Admins du domaine`}, laps: probe.LAPS{Mode: "windows"},
		fw: map[string]bool{"domaine": true, "prive": true, "public": true}, free: 120 << 30, ram: 16 << 30, reg: reg,
	}
}

const fullProfile = `
profil: "Test complet"
version: 2
controles:
  - {id: identite.hostname, regle: {regex: "^PC-[A-Z]{3}-\\d{4}$"}, gravite: bloquant}
  - {id: identite.jonction, attendu: hybride, gravite: bloquant}
  - {id: identite.ou, attendu: "OU=Postes,DC=acme,DC=local"}
  - {id: identite.mdm}
  - {id: identite.canal_securise, gravite: bloquant}
  - {id: licences.windows, editions: [Enterprise], gravite: bloquant}
  - {id: licences.office, canal: MonthlyEnterprise, architecture: x64}
  - {id: agents.service, nom: "Agent RMM", agent: nable-nsight, version_min: "4.2", gravite: bloquant}
  - {id: agents.antivirus, gravite: bloquant}
  - {id: reseau.dns, noms: [intranet.acme.local]}
  - {id: reseau.dc}
  - {id: reseau.heure, ecart_max_s: 120}
  - {id: reseau.proxy, mode: aucun, portee: les_deux}
  - {id: impression.imprimantes, noms: ["\\\\print01\\*"], defaut: "\\\\print01\\Copieur-RDC"}
  - {id: maj.build_min, build: 26100, ubr_min: 2605}
  - {id: maj.recentes, jours_max: 35}
  - {id: maj.redemarrage}
  - {id: maj.manquantes}
  - {id: securite.bitlocker, sauvegarde: ad_ou_entra, gravite: bloquant}
  - {id: securite.secureboot}
  - {id: securite.tpm}
  - {id: securite.admins, autorises: ["Administrateur", "Admins du domaine"]}
  - {id: securite.laps, mode: windows}
  - {id: securite.parefeu, gravite: bloquant}
  - {id: materiel.peripheriques}
  - {id: materiel.disque, libre_go_min: 50}
  - {id: materiel.ram, go_min: 16}
  - {id: apps.presentes, logiciels: [{nom: "7-Zip*", version_min: "23"}, {nom: "*Acrobat*"}]}
  - {id: apps.interdites, logiciels: ["*CCleaner*"]}
  - {id: perso.registre, cle: 'HKLM\SOFTWARE\Acme\Master', valeur: Version, attendu: "2026.11"}
  - {id: perso.fichier, chemin: 'C:\Agent\agent.exe', version_min: "4"}
  - {id: perso.service, service: Spooler, etat: running, demarrage: auto}
  - {id: perso.script, commande: "exit 0"}
`

func loadProfile(t *testing.T, y string) *profiles.Profile {
	t.Helper()
	f, err := profiles.Parse([]byte(y))
	if err != nil {
		t.Fatal(err)
	}
	p := &profiles.Profile{Name: f.Profil}
	for _, c := range f.Controles {
		if c.Gravite == "" {
			c.Gravite = profiles.Avertissement
		}
		p.Controls = append(p.Controls, c)
	}
	return p
}

func TestAllPass(t *testing.T) {
	cat := Catalog()
	p := loadProfile(t, fullProfile)
	if probs := cat.Validate(p); len(probs) > 0 {
		t.Fatal(probs)
	}
	rs := engine.Run(context.Background(), cat, p, good(), engine.Options{})
	for _, r := range rs {
		if r.Statut != engine.Pass {
			t.Errorf("%s : %s %s (%s) attendu=%s constaté=%s", r.ID, r.Statut, r.Resultat, r.Preuve.FR, r.Attendu, r.Constate)
		}
	}
	if v, st := engine.Verdict(rs); v != engine.Conforme || st != "ok" {
		t.Fatal(v)
	}
	// Toutes les familles du catalogue sont couvertes par le profil de test.
	covered := map[string]bool{}
	for _, c := range p.Controls {
		covered[c.ID] = true
	}
	for id := range cat {
		if !covered[id] {
			t.Errorf("contrôle %s non testé", id)
		}
	}
}

func TestFailures(t *testing.T) {
	f := good()
	f.host = "desktop-123"
	f.ds.AzureAdJoined = false
	f.lic.Status = 5
	f.svcs[0].State = "stopped"
	f.avs[0].UpToDate = false
	f.offset = -10 * time.Minute
	f.pUser = probe.Proxy{Server: "proxy:3128"}
	f.printers = nil
	f.build = [2]int{22631, 4000}
	f.lastUpd = time.Now().AddDate(0, -3, 0)
	f.reboot = []string{"RebootRequired"}
	f.missing = []string{"KB1"}
	f.bl.Protection = 0
	f.sb = false
	f.tpm.SpecVersion = "1.2"
	f.admins = append(f.admins, `PC\stagiaire`)
	f.laps.Mode = "none"
	f.fw["public"] = false
	f.pnp = []probe.Device{{Name: "Contrôleur Ethernet", Code: 28}}
	f.free = 5 << 30
	f.ram = 8 << 30
	f.apps = append(f.apps, probe.App{Name: "CCleaner", Source: "HKLM"})
	f.apps[0].Version = "19.0"
	f.reg.Set(winutil.HKLM, `SOFTWARE\Acme\Master`, winutil.SZ("Version", "2025.01"))
	f.script = 3
	f.office.Platform = "x86"
	f.dn = "CN=X,CN=Computers,DC=acme,DC=local"
	f.enr = nil
	f.sc = false
	f.dns = map[string]bool{}
	f.dc = ""
	delete(f.files, `C:\Agent\agent.exe`)
	f.svcs = f.svcs[:1]
	p := loadProfile(t, fullProfile)
	rs := engine.Run(context.Background(), Catalog(), p, f, engine.Options{Parallel: 3})
	for _, r := range rs {
		if r.Statut == engine.Pass {
			t.Errorf("%s devrait échouer : %s / %s", r.ID, r.Attendu, r.Constate)
		}
		if r.Resultat == engine.KO && r.Correction.FR == "" {
			t.Errorf("%s : correction manquante", r.ID)
		}
	}
	if v, st := engine.Verdict(rs); v != engine.NonConforme || st != "fail" {
		t.Fatal(v)
	}
	failed := engine.FailedKeys(rs)
	if len(failed) != len(rs) {
		t.Fatal(len(failed), len(rs))
	}
}

func TestSpecialCases(t *testing.T) {
	cat := Catalog()
	f := good()
	f.ds = probe.DSReg{}
	f.slow = true
	p := loadProfile(t, `
profil: x
controles:
  - {id: identite.canal_securise, gravite: bloquant}
  - {id: reseau.dc}
  - {id: perso.script, commande: "Start-Sleep 99", delai_s: 1}
  - {id: inconnu.controle}
  - {id: identite.hostname}
  - {id: securite.bitlocker, sauvegarde: ad}
  - {id: maj.redemarrage, gravite: info}
`)
	f.reboot = []string{"x"}
	if probs := cat.Validate(p); len(probs) != 1 {
		t.Fatal(probs)
	}
	rs := engine.Run(context.Background(), cat, p, f, engine.Options{})
	want := map[string]string{"identite.canal_securise": engine.Skip, "reseau.dc": engine.Skip, "inconnu.controle": engine.Error,
		"identite.hostname": engine.Error, "securite.bitlocker": engine.Warn, "maj.redemarrage": engine.InfoS}
	for _, r := range rs {
		if w, ok := want[r.ID]; ok && r.Statut != w {
			t.Errorf("%s : %s, attendu %s (%s)", r.ID, r.Statut, w, r.Preuve.FR)
		}
		if r.ID == "perso.script" && r.Resultat != engine.Undetermined && r.Resultat != engine.Errored {
			t.Errorf("script : %s", r.Resultat)
		}
	}
	if v, _ := engine.Verdict(rs); v != engine.AvecReserves {
		t.Fatal(v)
	}
	// relance ciblée
	only := engine.Run(context.Background(), cat, p, f, engine.Options{Only: []string{"reseau.*"}})
	if len(only) != 1 {
		t.Fatal(len(only))
	}
	merged := engine.Merge(rs, only)
	if len(merged) != len(rs) {
		t.Fatal("merge")
	}
}

func TestServerAntivirusAndOffice(t *testing.T) {
	f := good()
	f.server = true
	f.def = probe.Defender{}
	p := loadProfile(t, "profil: x\ncontroles:\n  - {id: agents.antivirus}\n  - {id: licences.office, requis: false}\n")
	f.office = probe.OfficeInfo{}
	rs := engine.Run(context.Background(), Catalog(), p, f, engine.Options{})
	if rs[0].Statut != engine.Skip || rs[1].Statut != engine.Skip {
		t.Fatal(rs[0].Statut, rs[1].Statut)
	}
	f.office = probe.OfficeInfo{Installed: true, Version: "16", Platform: "x64", LicenseMode: "volume"}
	rs = engine.Run(context.Background(), Catalog(), p, f, engine.Options{Only: []string{"licences.office"}})
	if rs[0].Resultat != engine.Undetermined {
		t.Fatal("Office indéterminé attendu : jamais de faux vert")
	}
}

func TestHelpers(t *testing.T) {
	if !Glob(`*\Global Administrator*`, `AzureAD\Global Administrator Role`) || Glob("a*", "ba") || !Glob("7-zip*", "7-Zip 24") {
		t.Fatal("Glob")
	}
	if CompareVersions("4.10", "4.9") != 1 || CompareVersions("1.0", "1.0.0") != 0 || CompareVersions("2", "10") != -1 {
		t.Fatal("CompareVersions")
	}
	if JoinState(true, true) != "hybride" || JoinState(false, false) != "workgroup" {
		t.Fatal("JoinState")
	}
	for id, d := range Catalog() {
		if d.Title.FR == "" || d.Title.EN == "" || d.Family == "" {
			t.Errorf("%s : titre ou famille manquant", id)
		}
	}
}
