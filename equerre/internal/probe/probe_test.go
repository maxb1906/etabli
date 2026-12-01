package probe

import (
	"testing"
	"time"

	"github.com/maxb1906/releve/inventory"
	"github.com/maxb1906/socle/v2/winutil"
)

func TestParseDSReg(t *testing.T) {
	out := `+----------------------------------------------------------------------+
| Device State                                                         |
+----------------------------------------------------------------------+
             AzureAdJoined : YES
          EnterpriseJoined : NO
              DomainJoined : YES
                DomainName : ACME
                TenantName : Acme SA
                    MdmUrl : https://enrollment.manage.microsoft.com/enrollmentserver/discovery.svc
`
	d := ParseDSReg(out)
	if !d.AzureAdJoined || !d.DomainJoined || d.EnterpriseJoined || d.DomainName != "ACME" || d.TenantName != "Acme SA" || d.MDMUrl == "" {
		t.Fatalf("%+v", d)
	}
}

func TestParseWinHTTP(t *testing.T) {
	direct := []byte{0x28, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	if p := ParseWinHTTP(direct); !p.Direct {
		t.Fatal(p)
	}
	srv := "proxy:8080"
	byp := "<local>"
	b := []byte{0x28, 0, 0, 0, 0, 0, 0, 0, 3, 0, 0, 0, byte(len(srv)), 0, 0, 0}
	b = append(b, srv...)
	b = append(b, byte(len(byp)), 0, 0, 0)
	b = append(b, byp...)
	if p := ParseWinHTTP(b); p.Direct || p.Server != srv || p.Bypass != byp {
		t.Fatalf("%+v", p)
	}
	if p := ParseWinHTTP(nil); !p.Direct {
		t.Fatal("vide")
	}
}

func TestStripchartAndAV(t *testing.T) {
	d, ok := ParseStripchart("Suivi de dc01 [10.0.0.1:123].\n10:15:02, +00.0123456s\n10:15:04, -01.5000000s\n")
	if !ok || d != -1500*time.Millisecond {
		t.Fatal(d, ok)
	}
	if _, ok := ParseStripchart("erreur 0x800705B4"); ok {
		t.Fatal("erreur acceptée")
	}
	if en, up := DecodeAVState(397568); !en || !up { // 0x61100 : Defender actif à jour
		t.Fatal(en, up)
	}
	if en, _ := DecodeAVState(393472); en { // 0x60100 : désactivé
		t.Fatal("désactivé")
	}
}

func TestReadApps(t *testing.T) {
	r := winutil.NewMemRegistry()
	r.Set(winutil.HKLM, UninstallKeys[0].Path+`\7zip`, winutil.SZ("DisplayName", "7-Zip 24.08"))
	r.Set(winutil.HKLM, UninstallKeys[0].Path+`\7zip`, winutil.SZ("DisplayVersion", "24.08"))
	r.Set(winutil.HKLM, UninstallKeys[0].Path+`\noname`, winutil.SZ("X", "y"))
	r.Set(winutil.HKCU, appxRepo+`\Microsoft.WindowsCalculator_11.2405.2.0_x64__8wekyb3d8bbwe`, winutil.SZ("x", "y"))
	apps, err := ReadApps(r)
	if err != nil || len(apps) != 2 || apps[0].Name != "7-Zip 24.08" || apps[1].Version != "11.2405.2.0" || apps[1].Source != "Appx" {
		t.Fatalf("%+v %v", apps, err)
	}
	if _, err := ReadApps(winutil.NewMemRegistry()); err == nil {
		t.Fatal("registre vide accepté")
	}
}

func TestFromInventory(t *testing.T) {
	apps := FromInventory([]inventory.Software{{Name: "Zoom", Version: "6", Kind: "exe"}, {Name: "Composant", Hidden: true}, {Name: "agent", Kind: "msi"}})
	if len(apps) != 2 || apps[0].Name != "agent" || apps[1].Source != "Relevé:exe" {
		t.Fatalf("%+v", apps)
	}
}
