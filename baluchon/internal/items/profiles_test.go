package items

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maxb1906/etabli/baluchon/internal/archive"
	"github.com/maxb1906/socle/v2/winutil"
)

const prefs = `{"profile":{"name":"Travail"},"session":{"restore_on_startup":4,"startup_urls":["https://intranet.acme.local/"]},
"default_search_provider_data":{"template_url_data":{"short_name":"Qwant","url":"https://www.qwant.com/?q={searchTerms}"}},
"extensions":{"settings":{
 "cjpalhdlnbpafiamejdnhcphjbkeiagm":{"location":1,"from_webstore":true,"state":1,"manifest":{"name":"uBlock Origin","version":"1.60.0"}},
 "nmmhkkegccagdldgiimedpiccmgmieda":{"location":5,"manifest":{"name":"Chrome Web Store Payments","version":"1.0"}},
 "aaaabbbbccccddddeeeeffffgggghhhh":{"location":1,"from_webstore":true,"disable_reasons":1,"manifest":{"name":"__MSG_appName__","version":"2.0"}}}}}`

func TestBrowserProfiles(t *testing.T) {
	root := t.TempDir()
	reg := winutil.NewMemRegistry()
	src := mkUser(root, "jdupont", reg, "SRC", true)
	dst := mkUser(root, "jean.dupont", reg, "DST", false)
	chrome := filepath.Join(src.LocalAppData, "Google", "Chrome", "User Data", "Default")
	write(t, filepath.Join(chrome, "Preferences"), prefs)
	write(t, filepath.Join(chrome, "Extensions", "aaaabbbbccccddddeeeeffffgggghhhh", "2.0_0", "_locales", "fr", "messages.json"), `{"appName":{"message":"Traducteur"}}`)
	ffp := filepath.Join(src.AppData, "Mozilla", "Firefox", "Profiles", "abc.default-release")
	write(t, filepath.Join(ffp, "prefs.js"), `user_pref("browser.startup.page", 3);`)
	write(t, filepath.Join(ffp, "logins.json"), `{"logins":[]}`)
	write(t, filepath.Join(ffp, "key4.db"), "sqlite")
	write(t, filepath.Join(ffp, "extensions", "ublock@raymondhill.net.xpi"), "xpi")
	write(t, filepath.Join(ffp, "cache2", "entries", "x"), "cache")
	write(t, filepath.Join(ffp, "parent.lock"), "")
	write(t, filepath.Join(dst.AppData, "Mozilla", "Firefox", "profiles.ini"), "[General]\r\nStartWithLastProfile=1\r\n\r\n[Profile0]\r\nName=default\r\nIsRelative=1\r\nPath=Profiles/zzz.default\r\nDefault=1\r\n")

	fsys := &fakeSys{}
	c := &Ctx{Context: context.Background(), Sys: fsys, User: src, Admin: true, Host: "PC-ANCIEN"}
	var sel []string
	for _, d := range DetectAll(c) {
		switch d.ID {
		case "chromeext":
			if !d.Default || d.Count != 2 || len(d.Notes) == 0 {
				t.Errorf("chromeext : %+v", d)
			}
			sel = append(sel, d.ID)
		case "firefoxprofile":
			if d.Default || d.Count != 4 {
				t.Errorf("firefoxprofile : %+v", d)
			}
			sel = append(sel, d.ID)
		}
	}
	res, err := Capture(c, filepath.Join(root, "usb"), sel, archive.Options{Passphrase: "phrase de passe"}, "Windows 10")
	if err != nil {
		t.Fatal(err)
	}
	rc := &Ctx{Context: context.Background(), Sys: fsys, User: dst, Admin: true, Host: "PC-NEUF"}
	r, err := Open(rc, res.Archive, "phrase de passe", nil)
	if err != nil {
		t.Fatal(err)
	}
	ops := Plan(r)
	var manual []string
	for _, op := range ops {
		if op.Status == OpManual {
			manual = append(manual, op.Detail.FR)
		}
	}
	all := strings.Join(manual, "\n")
	for _, want := range []string{"uBlock Origin", "Traducteur", "désactivée", "chromewebstore.google.com/detail/cjpalhdlnbpafiamejdnhcphjbkeiagm", "intranet.acme.local", "Qwant", "about:profiles"} {
		if !strings.Contains(all, want) {
			t.Errorf("action manuelle manquante : %s\n%s", want, all)
		}
	}
	if strings.Contains(all, "Payments") {
		t.Error("composant intégré listé")
	}
	if err := Apply(r, res.Archive, "phrase de passe", ops); err != nil {
		t.Fatal(err)
	}
	for _, op := range ops {
		if op.Status == OpFailed {
			t.Errorf("%s : %s", op.ID, op.Error)
		}
	}
	np := filepath.Join(dst.AppData, "Mozilla", "Firefox", "Profiles", "abc.default-release.baluchon")
	for _, f := range []string{"prefs.js", "logins.json", "key4.db", filepath.Join("extensions", "ublock@raymondhill.net.xpi")} {
		if !exists(filepath.Join(np, f)) {
			t.Errorf("%s non restauré", f)
		}
	}
	if exists(filepath.Join(np, "cache2")) || exists(filepath.Join(np, "parent.lock")) {
		t.Error("cache ou verrou copié")
	}
	ini, _ := os.ReadFile(filepath.Join(dst.AppData, "Mozilla", "Firefox", "profiles.ini"))
	if !strings.Contains(string(ini), "[Profile1]\r\nName=Baluchon PC-ANCIEN (abc.default-release)\r\nIsRelative=1\r\nPath=Profiles/abc.default-release.baluchon") ||
		!strings.Contains(string(ini), "Path=Profiles/zzz.default\r\nDefault=1") {
		t.Errorf("profiles.ini :\n%s", ini)
	}
	if !exists(filepath.Join(dst.AppData, "Mozilla", "Firefox", "profiles.ini.baluchon.bak")) {
		t.Error("copie de profiles.ini")
	}
	// Idempotent.
	if err := AddFirefoxProfile(filepath.Join(dst.AppData, "Mozilla", "Firefox", "profiles.ini"), "x", "Profiles/abc.default-release.baluchon"); err != nil {
		t.Fatal(err)
	}
	ini2, _ := os.ReadFile(filepath.Join(dst.AppData, "Mozilla", "Firefox", "profiles.ini"))
	if string(ini2) != string(ini) {
		t.Error("profil ajouté deux fois")
	}
}
