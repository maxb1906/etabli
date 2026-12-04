package items

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/maxb1906/etabli/baluchon/internal/model"
	"github.com/maxb1906/socle/v2/suite"
)

// Profils de navigateurs au-delà des favoris :
//   - chromeext : extensions, pages de démarrage et moteur de recherche des
//     profils Chromium, restitués en actions manuelles (mots de passe et
//     cookies sont chiffrés avec une clé propre au poste : non portables) ;
//   - firefoxprofile : copie facultative du profil Firefox complet hors
//     caches, restauré comme NOUVEAU profil ajouté à profiles.ini.

// ChromeExtension est une extension installée.
type ChromeExtension struct {
	ID      string `json:"id"`
	Name    string `json:"nom"`
	Version string `json:"version,omitempty"`
	Enabled bool   `json:"active"`
	Store   string `json:"lien,omitempty"`
}

// ChromeProfileInfo résume un profil Chromium.
type ChromeProfileInfo struct {
	Browser    string            `json:"navigateur"`
	Profile    string            `json:"profil"`
	Name       string            `json:"nom,omitempty"`
	Extensions []ChromeExtension `json:"extensions,omitempty"`
	Startup    []string          `json:"demarrage,omitempty"`
	Search     string            `json:"recherche,omitempty"`
}

var msgKey = regexp.MustCompile(`^__MSG_(.+)__$`)

// extName résout un nom localisé (__MSG_x__) depuis le dossier de l'extension.
func extName(extDir, name string) string {
	m := msgKey.FindStringSubmatch(name)
	if m == nil {
		return name
	}
	vers, _ := filepath.Glob(filepath.Join(extDir, "*"))
	for _, v := range vers {
		for _, loc := range []string{"fr", "en", "en_US", "nl"} {
			b, err := os.ReadFile(filepath.Join(v, "_locales", loc, "messages.json"))
			if err != nil {
				continue
			}
			var msgs map[string]struct {
				Message string `json:"message"`
			}
			if json.Unmarshal(b, &msgs) != nil {
				continue
			}
			for k, x := range msgs {
				if strings.EqualFold(k, m[1]) && x.Message != "" {
					return x.Message
				}
			}
		}
	}
	return name
}

// ParseChromePreferences lit Preferences (et Secure Preferences) d'un profil.
func ParseChromePreferences(browserID, profileDir string, prefs ...[]byte) ChromeProfileInfo {
	info := ChromeProfileInfo{Browser: browserID, Profile: filepath.Base(profileDir)}
	seen := map[string]bool{}
	for _, raw := range prefs {
		var p struct {
			Profile struct {
				Name string `json:"name"`
			} `json:"profile"`
			Extensions struct {
				Settings map[string]struct {
					Location     int  `json:"location"`
					State        *int `json:"state"`
					FromWebstore bool `json:"from_webstore"`
					DisableReas  int  `json:"disable_reasons"`
					Manifest     struct {
						Name    string `json:"name"`
						Version string `json:"version"`
					} `json:"manifest"`
				} `json:"settings"`
			} `json:"extensions"`
			Session struct {
				Restore int      `json:"restore_on_startup"`
				URLs    []string `json:"startup_urls"`
			} `json:"session"`
			Search struct {
				Data struct {
					ShortName string `json:"short_name"`
					URL       string `json:"url"`
				} `json:"template_url_data"`
			} `json:"default_search_provider_data"`
		}
		if json.Unmarshal(raw, &p) != nil {
			continue
		}
		if p.Profile.Name != "" {
			info.Name = p.Profile.Name
		}
		for id, s := range p.Extensions.Settings {
			// 5 et 10 : composants intégrés au navigateur ; 4 : non empaquetée.
			if seen[id] || s.Location == 5 || s.Location == 10 || s.Manifest.Name == "" {
				continue
			}
			seen[id] = true
			e := ChromeExtension{ID: id, Version: s.Manifest.Version, Enabled: s.DisableReas == 0 && (s.State == nil || *s.State == 1),
				Name: extName(filepath.Join(profileDir, "Extensions", id), s.Manifest.Name)}
			switch {
			case s.Location == 4:
				e.Store = "(extension non empaquetée : " + filepath.Join(profileDir, "Extensions", id) + ")"
			case browserID == "edge" && !s.FromWebstore:
				e.Store = "https://microsoftedge.microsoft.com/addons/detail/" + id
			default:
				e.Store = "https://chromewebstore.google.com/detail/" + id
			}
			info.Extensions = append(info.Extensions, e)
		}
		if p.Session.Restore == 4 && len(p.Session.URLs) > 0 {
			info.Startup = p.Session.URLs
		}
		if p.Search.Data.ShortName != "" {
			info.Search = p.Search.Data.ShortName + " (" + p.Search.Data.URL + ")"
		}
	}
	sort.Slice(info.Extensions, func(i, j int) bool {
		return strings.ToLower(info.Extensions[i].Name) < strings.ToLower(info.Extensions[j].Name)
	})
	return info
}

func chromeProfileInfos(u model.User) []ChromeProfileInfo {
	var out []ChromeProfileInfo
	for _, b := range chromiumBrowsers {
		root := filepath.Join(append([]string{u.LocalAppData}, b.Dir...)...)
		entries, _ := os.ReadDir(root)
		for _, e := range entries {
			if !e.IsDir() || (e.Name() != "Default" && !strings.HasPrefix(e.Name(), "Profile ")) {
				continue
			}
			dir := filepath.Join(root, e.Name())
			var raws [][]byte
			for _, f := range []string{"Preferences", "Secure Preferences"} {
				if b, err := os.ReadFile(filepath.Join(dir, f)); err == nil {
					raws = append(raws, b)
				}
			}
			if len(raws) == 0 {
				continue
			}
			info := ParseChromePreferences(b.ID, dir, raws...)
			if len(info.Extensions)+len(info.Startup) > 0 || info.Search != "" {
				out = append(out, info)
			}
		}
	}
	return out
}

type chromeExt struct{}

func (chromeExt) ID() string       { return "chromeext" }
func (chromeExt) Category() string { return "favoris" }
func (chromeExt) Title() suite.Text {
	return t("Extensions et réglages Edge / Chrome / Brave (à réinstaller)", "Edge / Chrome / Brave extensions and settings (to reinstall)")
}

func (x chromeExt) Detect(c *Ctx) Detection {
	d := Detection{ID: x.ID(), Category: x.Category(), Title: x.Title(), Default: true}
	for _, p := range chromeProfileInfos(c.User) {
		d.Count += len(p.Extensions)
		d.Details = append(d.Details, fmt.Sprintf("%s / %s : %d extension(s)", browserByID(p.Browser).Name, p.Profile, len(p.Extensions)))
	}
	d.Available = len(d.Details) > 0
	if d.Available {
		d.Notes = append(d.Notes, t("Mots de passe et cookies Edge/Chrome non portables (chiffrés pour ce poste) : synchroniser le compte du navigateur ou exporter les mots de passe avant la capture.",
			"Edge/Chrome passwords and cookies are not portable (encrypted for this PC): sync the browser account or export passwords before capture."))
	}
	return d
}

func (x chromeExt) Capture(c *Ctx, w *Writer) error { return w.Data(chromeProfileInfos(c.User)) }

func (x chromeExt) PlanRestore(r *RCtx) []*Op {
	var infos []ChromeProfileInfo
	if !r.Data(x.ID(), &infos) {
		return nil
	}
	var ops []*Op
	for _, p := range infos {
		b := browserByID(p.Browser).Name
		where := b + " / " + p.Profile
		if p.Name != "" {
			where += " (" + p.Name + ")"
		}
		for _, e := range p.Extensions {
			state := ""
			if !e.Enabled {
				state = " — désactivée sur l'ancien poste"
			}
			ops = append(ops, Manual(x.ID(), t(fmt.Sprintf("%s : installer l'extension « %s » %s%s — %s", where, e.Name, e.Version, state, e.Store),
				fmt.Sprintf("%s: install the \"%s\" %s extension — %s", where, e.Name, e.Version, e.Store))))
		}
		if len(p.Startup) > 0 {
			ops = append(ops, Manual(x.ID(), t(where+" : pages de démarrage à reprendre — "+strings.Join(p.Startup, " ; "), where+": startup pages to set again — "+strings.Join(p.Startup, " ; "))))
		}
		if p.Search != "" {
			ops = append(ops, Manual(x.ID(), t(where+" : moteur de recherche par défaut — "+p.Search, where+": default search engine — "+p.Search)))
		}
	}
	if len(infos) > 0 {
		ops = append(ops, Manual(x.ID(), t("Navigateurs Chromium : se connecter au compte du navigateur (synchronisation) pour retrouver mots de passe et extensions.",
			"Chromium browsers: sign in to the browser account (sync) to recover passwords and extensions.")))
	}
	return ops
}

func (chromeExt) Restore(*RCtx, *Op, io.Reader) error { return nil }

// Firefox : profil complet.

// firefoxSkip : dossiers et fichiers non copiés (caches, verrous, télémétrie).
var firefoxSkip = map[string]bool{"cache2": true, "startupCache": true, "thumbnails": true, "crashes": true, "minidumps": true,
	"datareporting": true, "saved-telemetry-pings": true, "shader-cache": true, "safebrowsing": true, "lock": true,
	"parent.lock": true, ".parentlock": true, "OfflineCache": true, "jumpListCache": true, "storage.sqlite-journal": true}

type ffFull struct {
	Profile string `json:"profil"`
	Files   int    `json:"fichiers"`
	Size    int64  `json:"taille"`
	Logins  bool   `json:"mots_de_passe"`
}

func firefoxProfileDirs(u model.User) []string {
	dirs, _ := filepath.Glob(filepath.Join(u.AppData, "Mozilla", "Firefox", "Profiles", "*"))
	var out []string
	for _, d := range dirs {
		if fi, err := os.Stat(d); err == nil && fi.IsDir() {
			if _, err := os.Stat(filepath.Join(d, "prefs.js")); err == nil {
				out = append(out, d)
			}
		}
	}
	return out
}

func walkFirefox(dir string, fn func(rel, path string, fi fs.FileInfo)) {
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if firefoxSkip[d.Name()] || (d.IsDir() && strings.HasPrefix(filepath.ToSlash(p), filepath.ToSlash(filepath.Join(dir, "storage", "temporary")))) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		fn(filepath.ToSlash(rel), p, fi)
		return nil
	})
}

type firefoxProfile struct{}

func (firefoxProfile) ID() string       { return "firefoxprofile" }
func (firefoxProfile) Category() string { return "confort" }
func (firefoxProfile) Title() suite.Text {
	return t("Profil Firefox complet (extensions, mots de passe, réglages)", "Full Firefox profile (extensions, passwords, settings)")
}

func (x firefoxProfile) Detect(c *Ctx) Detection {
	d := Detection{ID: x.ID(), Category: x.Category(), Title: x.Title(), Default: false}
	for _, dir := range firefoxProfileDirs(c.User) {
		n, size := 0, int64(0)
		walkFirefox(dir, func(_, _ string, fi fs.FileInfo) { n++; size += fi.Size() })
		d.Count += n
		d.Size += size
		d.Details = append(d.Details, fmt.Sprintf("%s : %d fichier(s), %.0f Mo", filepath.Base(dir), n, float64(size)/1e6))
	}
	d.Available = len(d.Details) > 0
	d.Running = c.Sys.Running([]string{"firefox.exe"})
	if d.Available {
		d.Notes = append(d.Notes, t("Contient les mots de passe Firefox (logins.json, key4.db) : l'archive est chiffrée ; restauré comme profil supplémentaire, jamais en écrasement.",
			"Contains Firefox passwords (logins.json, key4.db): the archive is encrypted; restored as an additional profile, never overwriting."))
	}
	return d
}

func (x firefoxProfile) Capture(c *Ctx, w *Writer) error {
	var out []ffFull
	for _, dir := range firefoxProfileDirs(c.User) {
		p := ffFull{Profile: filepath.Base(dir)}
		var err error
		walkFirefox(dir, func(rel, path string, fi fs.FileInfo) {
			if err != nil {
				return
			}
			if rel == "logins.json" {
				p.Logins = true
			}
			if err = w.File("files/"+p.Profile+"/"+rel, path); err == nil {
				p.Files++
				p.Size += fi.Size()
			}
		})
		if err != nil {
			return err
		}
		out = append(out, p)
	}
	return w.Data(out)
}

func (x firefoxProfile) PlanRestore(r *RCtx) []*Op {
	var profiles []ffFull
	if !r.Data(x.ID(), &profiles) {
		return nil
	}
	ffRoot := filepath.Join(r.User.AppData, "Mozilla", "Firefox")
	running := len(r.Sys.Running([]string{"firefox.exe"})) > 0
	var ops []*Op
	for _, p := range profiles {
		name := p.Profile + ".baluchon"
		target := filepath.Join(ffRoot, "Profiles", name)
		for i := 2; exists(target); i++ {
			name = fmt.Sprintf("%s.baluchon%d", p.Profile, i)
			target = filepath.Join(ffRoot, "Profiles", name)
		}
		prefix := "items/" + x.ID() + "/files/" + p.Profile + "/"
		for _, f := range r.FilesOf(x.ID(), "files/"+p.Profile+"/") {
			op := r.FileOp(x.ID(), f, filepath.Join(target, filepath.FromSlash(strings.TrimPrefix(f.Name, prefix))))
			op.Policy = "keep"
			ops = append(ops, op)
		}
		label := "Baluchon " + r.Summary.Host + " (" + p.Profile + ")"
		reg := &Op{ID: x.ID() + ":ini:" + name, Item: x.ID(), Kind: "profilesini", Target: filepath.Join(ffRoot, "profiles.ini"), Status: OpPlanned,
			Params: map[string]string{"name": label, "path": "Profiles/" + name},
			Detail: t("profil « "+label+" » ajouté à profiles.ini (profil actuel conservé)", "profile \""+label+"\" added to profiles.ini (current profile kept)")}
		if running {
			reg.Conflict = true
			reg.Detail = t("Firefox est ouvert : le fermer avant la restauration", "Firefox is open: close it before restoring")
		}
		ops = append(ops, reg, Manual(x.ID(), t("Firefox : ouvrir about:profiles, « Lancer le profil » "+label+", puis « Définir comme profil par défaut » si tout est en ordre.",
			"Firefox: open about:profiles, \"Launch profile\" "+label+", then \"Set as default profile\" if everything is fine.")))
	}
	return ops
}

func (x firefoxProfile) Restore(r *RCtx, op *Op, src io.Reader) error {
	if op.Kind == "profilesini" {
		if len(r.Sys.Running([]string{"firefox.exe"})) > 0 {
			if !r.Opts.CloseApps {
				return fmt.Errorf("Firefox est ouvert")
			}
			if err := r.Sys.CloseApps([]string{"firefox.exe"}); err != nil {
				return err
			}
		}
		return AddFirefoxProfile(op.Target, op.Params["name"], op.Params["path"])
	}
	return WriteFile(op, src, time.Time{})
}

var profileSection = regexp.MustCompile(`(?m)^\[Profile(\d+)\]`)

// AddFirefoxProfile ajoute une section [ProfileN] à profiles.ini (créé si
// absent) ; une copie .baluchon.bak de l'original est conservée.
func AddFirefoxProfile(ini, name, rel string) error {
	old, err := os.ReadFile(ini)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	s := string(old)
	if strings.Contains(s, "Path="+rel+"\n") || strings.Contains(s, "Path="+rel+"\r\n") {
		return nil // déjà ajouté
	}
	next := 0
	for _, m := range profileSection.FindAllStringSubmatch(s, -1) {
		if n, _ := strconv.Atoi(m[1]); n >= next {
			next = n + 1
		}
	}
	if s == "" {
		s = "[General]\r\nStartWithLastProfile=1\r\nVersion=2\r\n"
	} else {
		if err := os.WriteFile(ini+".baluchon.bak", old, 0o644); err != nil {
			return err
		}
		if !strings.HasSuffix(s, "\n") {
			s += "\r\n"
		}
	}
	s += fmt.Sprintf("\r\n[Profile%d]\r\nName=%s\r\nIsRelative=1\r\nPath=%s\r\n", next, name, rel)
	if err := os.MkdirAll(filepath.Dir(ini), 0o755); err != nil {
		return err
	}
	return os.WriteFile(ini, []byte(s), 0o644)
}
