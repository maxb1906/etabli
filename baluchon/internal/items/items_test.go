package items

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pierrec/lz4/v4"

	"github.com/maxb1906/etabli/baluchon/internal/archive"
	"github.com/maxb1906/etabli/baluchon/internal/model"
	"github.com/maxb1906/etabli/pkg/winutil"
)

type fakeSys struct {
	wifi     []model.Wifi
	setWifi  []string
	drives   []string
	printers []string
	acl      []string
	running  []string
	closed   bool
	wall     string
}

func (f *fakeSys) Current() (model.User, error)            { return model.User{}, nil }
func (f *fakeSys) Users() ([]model.User, error)            { return nil, nil }
func (f *fakeSys) Open(string) (model.User, func(), error) { return model.User{}, func() {}, nil }
func (f *fakeSys) WifiProfiles() ([]model.Wifi, error)     { return f.wifi, nil }
func (f *fakeSys) WifiNames() ([]string, error) {
	var n []string
	for _, w := range f.wifi {
		n = append(n, w.Name)
	}
	return n, nil
}
func (f *fakeSys) SetWifi(x string) error { f.setWifi = append(f.setWifi, x); return nil }
func (f *fakeSys) MapDrive(l, r, _ string) error {
	f.drives = append(f.drives, l+"="+r)
	return nil
}
func (f *fakeSys) AddPrinter(n string) error { f.printers = append(f.printers, n); return nil }
func (f *fakeSys) SetDefaultPrinter(n string) error {
	f.printers = append(f.printers, "defaut="+n)
	return nil
}
func (f *fakeSys) Printers() ([]string, []string, error) {
	return nil, []string{"HP LaserJet USB"}, nil
}
func (f *fakeSys) Running(imgs []string) []string {
	if f.closed {
		return nil
	}
	var out []string
	for _, r := range f.running {
		for _, i := range imgs {
			if r == i {
				out = append(out, r)
			}
		}
	}
	return out
}
func (f *fakeSys) CloseApps([]string) error        { f.closed = true; return nil }
func (f *fakeSys) Reachable(h string) bool         { return h == "fs01" }
func (f *fakeSys) RestrictACL(p, sid string) error { f.acl = append(f.acl, p); return nil }
func (f *fakeSys) SetWallpaper(p string) error     { f.wall = p; return nil }
func (f *fakeSys) Placeholder(fs.FileInfo) bool    { return false }
func (f *fakeSys) Shadow(string) (func(string) string, func(), error) {
	return nil, nil, winutil.ErrNotWindows
}

func write(t *testing.T, p, content string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mkUser(root, name string, reg *winutil.MemRegistry, prefix string, current bool) model.User {
	p := filepath.Join(root, "Users", name)
	u := model.User{Name: `PC\` + name, SID: "S-1-5-21-9-" + name, Profile: p, AppData: filepath.Join(p, "AppData", "Roaming"), LocalAppData: filepath.Join(p, "AppData", "Local"),
		Folders: map[string]string{}, Current: current, Reg: model.UserReg{Reg: reg, Root: winutil.HKU, Prefix: prefix}}
	for _, kf := range model.KnownFolders {
		u.Folders[kf.GUID] = filepath.Join(p, kf.Label)
		os.MkdirAll(u.Folders[kf.GUID], 0o755)
	}
	return u
}

const bookmarks = `{"checksum":"abc","roots":{"bookmark_bar":{"children":[{"id":"5","name":"Intranet","type":"url","url":"https://intranet.acme.local/"}],"id":"1","name":"Barre de favoris","type":"folder"},"other":{"children":[{"id":"6","name":"Dossier","type":"folder","children":[{"id":"7","name":"Doc","type":"url","url":"https://doc.example/"}]}],"id":"2","name":"Autres favoris","type":"folder"},"synced":{"children":[],"id":"3","name":"Mobile","type":"folder"}},"version":1}`

func mozlz4(t *testing.T, js string) []byte {
	buf := make([]byte, lz4.CompressBlockBound(len(js)))
	var c lz4.Compressor
	n, err := c.CompressBlock([]byte(js), buf)
	if err != nil {
		t.Fatal(err)
	}
	out := append([]byte("mozLz40\x00"), 0, 0, 0, 0)
	binary.LittleEndian.PutUint32(out[8:], uint32(len(js)))
	return append(out, buf[:n]...)
}

func TestCaptureRestore(t *testing.T) {
	root := t.TempDir()
	reg := winutil.NewMemRegistry()
	src := mkUser(root, "jdupont", reg, "SRC", true)
	dst := mkUser(root, "jean.dupont", reg, "DST", false)
	// Contenu source.
	write(t, filepath.Join(src.Folders[model.FolderDocuments], "Factures", "f1.pdf"), "facture")
	write(t, filepath.Join(src.Folders[model.FolderDocuments], "conflit.txt"), "source")
	write(t, filepath.Join(src.Folders[model.FolderDocuments], "outlook.ost"), "exclu")
	write(t, filepath.Join(src.Folders[model.FolderDocuments], "node_modules", "x.js"), "exclu")
	write(t, filepath.Join(src.Folders[model.FolderDesktop], "note.txt"), "bureau")
	write(t, filepath.Join(src.LocalAppData, "Google", "Chrome", "User Data", "Default", "Bookmarks"), bookmarks)
	ff := filepath.Join(src.AppData, "Mozilla", "Firefox", "Profiles", "abc.default", "bookmarkbackups", "bookmarks-2026-11-29_12.jsonlz4")
	os.MkdirAll(filepath.Dir(ff), 0o755)
	os.WriteFile(ff, mozlz4(t, `{"title":"","children":[{"title":"menu","children":[{"title":"Wiki","uri":"https://wiki.example/"},{"title":"q","uri":"place:sort=8"}]}]}`), 0o644)
	write(t, filepath.Join(src.AppData, "Microsoft", "Signatures", "Pro.htm"), "<p>Jean</p>")
	write(t, filepath.Join(src.AppData, "Microsoft", "Signatures", "Pro_fichiers", "logo.png"), "png")
	write(t, filepath.Join(src.Profile, ".ssh", "id_ed25519"), "-----BEGIN OPENSSH PRIVATE KEY-----\nb3BlbnNzaC1rZXktdjEAAAAABG5vbmUAAAAEbm9uZQ==\n-----END OPENSSH PRIVATE KEY-----\n")
	write(t, filepath.Join(src.Profile, ".ssh", "config"), "Host git\n  IdentityFile "+filepath.Join(src.Profile, ".ssh", "id_ed25519")+"\n")
	write(t, filepath.Join(src.AppData, "Microsoft", "Network", "Connections", "Pbk", "rasphone.pbk"), "[VPN ACME]\r\nType=2\r\n")
	write(t, filepath.Join(src.AppData, "Microsoft", "Templates", "Normal.dotm"), "dotm")
	wall := filepath.Join(src.Folders[model.FolderPictures], "fond.jpg")
	write(t, wall, "jpg")
	reg.Set(winutil.HKU, `SRC\Control Panel\Desktop`, winutil.SZ("WallPaper", wall))
	reg.Set(winutil.HKU, `SRC\`+mailSettings, winutil.SZ("NewSignature", "Pro"))
	reg.Set(winutil.HKU, `SRC\Network\S`, winutil.SZ("RemotePath", `\\fs01\service`))
	reg.Set(winutil.HKU, `SRC\Network\P`, winutil.SZ("RemotePath", `\\fs01\perso`))
	reg.Set(winutil.HKU, `SRC\Printers\Connections\,,print01,Copieur`, winutil.SZ("x", "y"))
	reg.Set(winutil.HKU, `SRC\Software\Microsoft\Windows NT\CurrentVersion\Windows`, winutil.SZ("Device", `\\print01\Copieur,winspool,Ne01:`))
	// Cible : un fichier en conflit, un lecteur P: déjà pris, des favoris Chrome existants.
	write(t, filepath.Join(dst.Folders[model.FolderDocuments], "conflit.txt"), "cible")
	reg.Set(winutil.HKU, `DST\Network\P`, winutil.SZ("RemotePath", `\\autre\p`))
	write(t, filepath.Join(dst.LocalAppData, "Google", "Chrome", "User Data", "Default", "Bookmarks"), bookmarks)

	fs := &fakeSys{wifi: []model.Wifi{{Name: "ACME-Bureau", XML: "<WLANProfile><keyMaterial>s3cret</keyMaterial></WLANProfile>", HasKey: true}}, running: []string{"chrome.exe"}}
	c := &Ctx{Context: context.Background(), Sys: fs, User: src, Admin: true, Host: "PC-ANCIEN"}
	ds := DetectAll(c)
	sel := DefaultSelection(ds)
	if len(sel) < 10 {
		t.Fatalf("sélection : %v", sel)
	}
	var sshNote bool
	for _, d := range ds {
		if d.ID == "ssh" && len(d.Notes) > 0 {
			sshNote = true
		}
		if d.ID == "browsers" && (d.Count != 2 || len(d.Running) != 1) {
			t.Errorf("chromium : %+v", d)
		}
		if d.ID == "firefox" && d.Count != 1 {
			t.Errorf("firefox : %+v", d)
		}
	}
	if !sshNote {
		t.Error("clé SSH non protégée non signalée")
	}
	res, err := Capture(c, filepath.Join(root, "usb"), sel, archive.Options{Passphrase: "phrase de passe"}, "Windows 10")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(res.Archive, "PC-ANCIEN_jdupont_"+res.Summary.Created.Format("2006-01-02")+".baluchon") {
		t.Fatal(res.Archive)
	}
	raw, _ := os.ReadFile(res.Archive)
	if strings.Contains(string(raw), "s3cret") {
		t.Fatal("clé Wi-Fi en clair dans l'archive")
	}
	for _, it := range res.Items {
		for _, s := range it.Skipped {
			t.Errorf("%s : ignoré %s", it.ID, s)
		}
	}

	fs.wifi = nil
	rc := &Ctx{Context: context.Background(), Sys: fs, User: dst, Admin: true, Host: "PC-NEUF", Opts: Options{CloseApps: true}}
	r, err := Open(rc, res.Archive, "phrase de passe", nil)
	if err != nil {
		t.Fatal(err)
	}
	ops := Plan(r)
	if Conflicts(ops) < 3 {
		t.Fatalf("conflits attendus (fichier, lecteur, navigateur ouvert) : %d", Conflicts(ops))
	}
	// Simulation : rien n'est écrit.
	if exists(filepath.Join(dst.Folders[model.FolderDesktop], "note.txt")) {
		t.Fatal("écriture pendant la simulation")
	}
	if err := Apply(r, res.Archive, "phrase de passe", ops); err != nil {
		t.Fatal(err)
	}
	for _, op := range ops {
		if op.Status == OpFailed {
			t.Errorf("%s : %s", op.ID, op.Error)
		}
	}
	check := func(p, want string) {
		t.Helper()
		b, err := os.ReadFile(p)
		if err != nil || (want != "" && string(b) != want) {
			t.Errorf("%s : %q %v", p, b, err)
		}
	}
	check(filepath.Join(dst.Folders[model.FolderDocuments], "Factures", "f1.pdf"), "facture")
	check(filepath.Join(dst.Folders[model.FolderDocuments], "conflit.txt"), "cible")
	check(filepath.Join(dst.Folders[model.FolderDocuments], "conflit (Baluchon).txt"), "source")
	check(filepath.Join(dst.Folders[model.FolderDesktop], "note.txt"), "bureau")
	check(filepath.Join(dst.AppData, "Microsoft", "Signatures", "Pro_fichiers", "logo.png"), "png")
	check(filepath.Join(dst.AppData, "Microsoft", "Templates", "Normal.dotm"), "dotm")
	if exists(filepath.Join(dst.Folders[model.FolderDocuments], "outlook.ost")) || exists(filepath.Join(dst.Folders[model.FolderDocuments], "node_modules")) {
		t.Error("exclusions non appliquées")
	}
	cfg, _ := os.ReadFile(filepath.Join(dst.Profile, ".ssh", "config"))
	if !strings.Contains(string(cfg), filepath.Join(dst.Profile, ".ssh", "id_ed25519")) {
		t.Errorf("chemins SSH non réécrits : %s", cfg)
	}
	if len(fs.acl) < 2 {
		t.Error("ACL SSH non posées")
	}
	bm, _ := os.ReadFile(filepath.Join(dst.LocalAppData, "Google", "Chrome", "User Data", "Default", "Bookmarks"))
	if !strings.Contains(string(bm), "Importés de PC-ANCIEN") || strings.Contains(string(bm), "checksum") || CountBookmarks(bm) != 4 || !fs.closed {
		t.Errorf("fusion Chrome : %d favoris", CountBookmarks(bm))
	}
	var doc map[string]any
	if json.Unmarshal(bm, &doc) != nil {
		t.Fatal("Bookmarks invalide")
	}
	html, _ := os.ReadFile(filepath.Join(dst.Folders[model.FolderDesktop], "Favoris Baluchon", "Firefox - abc.default.html"))
	if !strings.Contains(string(html), "https://wiki.example/") {
		t.Error("export Firefox")
	}
	if len(fs.setWifi) != 1 || !strings.Contains(fs.setWifi[0], "s3cret") {
		t.Error("Wi-Fi non restauré")
	}
	if v, _ := winutil.GetString(reg, winutil.HKU, `DST\Network\S`, "RemotePath"); v != `\\fs01\service` {
		t.Error("lecteur S: non écrit dans la ruche cible")
	}
	if v, _ := winutil.GetString(reg, winutil.HKU, `DST\Network\P`, "RemotePath"); v != `\\autre\p` {
		t.Error("lecteur P: écrasé")
	}
	if v, _ := winutil.GetString(reg, winutil.HKU, `DST\`+mailSettings, "NewSignature"); v != "Pro" {
		t.Error("signature par défaut")
	}
	if v, _ := winutil.GetString(reg, winutil.HKU, `DST\Control Panel\Desktop`, "WallPaper"); !strings.HasPrefix(v, dst.AppData) {
		t.Error("fond d'écran : " + v)
	}
	pbk, _ := os.ReadFile(filepath.Join(dst.AppData, "Microsoft", "Network", "Connections", "Pbk", "rasphone.pbk"))
	if !strings.Contains(string(pbk), "[VPN ACME]") {
		t.Error("VPN")
	}
	st := Stats(ops)
	if st[OpManual] == 0 || st[OpDone] < 10 {
		t.Errorf("statistiques : %v", st)
	}
	// Mauvaise phrase de passe.
	if _, err := Open(rc, res.Archive, "mauvaise phrase", nil); err == nil {
		t.Fatal("mauvaise phrase acceptée")
	}
}

func TestHelpers(t *testing.T) {
	if UnprotectedKey([]byte("-----BEGIN RSA PRIVATE KEY-----\nProc-Type: 4,ENCRYPTED\n")) || !UnprotectedKey([]byte("-----BEGIN RSA PRIVATE KEY-----\nMII\n")) {
		t.Fatal("UnprotectedKey RSA")
	}
	merged, added := MergePbk("[A]\r\nx=1\r\n", "[A]\r\nx=2\r\n[B]\r\ny=1\r\n")
	if len(added) != 1 || added[0] != "B" || !strings.Contains(merged, "x=1") || strings.Contains(merged, "x=2") {
		t.Fatal(merged, added)
	}
	m, err := MergeChromium(nil, []byte(bookmarks), "Import")
	if err != nil || CountBookmarks(m) != 2 {
		t.Fatal(err)
	}
	if _, err := MergeChromium([]byte("{pas du json"), []byte(bookmarks), "x"); err == nil {
		t.Fatal("cible invalide acceptée")
	}
	if !matchAny(excludedFiles, "~$rapport.docx") || matchAny(excludedFiles, "rapport.docx") {
		t.Fatal("exclusions")
	}
	if _, err := DecodeMozLz4([]byte("nope")); err == nil {
		t.Fatal("mozlz4 invalide accepté")
	}
}
