package items

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/pierrec/lz4/v4"

	"github.com/maxb1906/etabli/baluchon/internal/model"
	"github.com/maxb1906/etabli/pkg/contract"
)

// browser décrit un navigateur Chromium.
type browser struct {
	ID, Name, Exe string
	Dir           []string // sous LocalAppData
}

var chromiumBrowsers = []browser{
	{"edge", "Microsoft Edge", "msedge.exe", []string{"Microsoft", "Edge", "User Data"}},
	{"chrome", "Google Chrome", "chrome.exe", []string{"Google", "Chrome", "User Data"}},
	{"brave", "Brave", "brave.exe", []string{"BraveSoftware", "Brave-Browser", "User Data"}},
}

type chromiumProfile struct {
	Browser string `json:"navigateur"`
	Profile string `json:"profil"`
	Count   int    `json:"favoris"`
}

func chromiumProfiles(u model.User) []chromiumProfile {
	var out []chromiumProfile
	for _, b := range chromiumBrowsers {
		root := filepath.Join(append([]string{u.LocalAppData}, b.Dir...)...)
		entries, _ := os.ReadDir(root)
		for _, e := range entries {
			if !e.IsDir() || (e.Name() != "Default" && !strings.HasPrefix(e.Name(), "Profile ")) {
				continue
			}
			data, err := os.ReadFile(filepath.Join(root, e.Name(), "Bookmarks"))
			if err != nil {
				continue
			}
			out = append(out, chromiumProfile{Browser: b.ID, Profile: e.Name(), Count: CountBookmarks(data)})
		}
	}
	return out
}

func browserByID(id string) browser {
	for _, b := range chromiumBrowsers {
		if b.ID == id {
			return b
		}
	}
	return browser{}
}

type chromium struct{}

func (chromium) ID() string       { return "browsers" }
func (chromium) Category() string { return "favoris" }
func (chromium) Title() contract.Text {
	return t("Favoris Edge / Chrome / Brave", "Edge / Chrome / Brave bookmarks")
}

func (x chromium) Detect(c *Ctx) Detection {
	d := Detection{ID: x.ID(), Category: x.Category(), Title: x.Title(), Default: true}
	var exes []string
	for _, p := range chromiumProfiles(c.User) {
		d.Count += p.Count
		d.Details = append(d.Details, fmt.Sprintf("%s / %s : %d", browserByID(p.Browser).Name, p.Profile, p.Count))
		exes = append(exes, browserByID(p.Browser).Exe)
	}
	d.Available = len(d.Details) > 0
	d.Running = c.Sys.Running(exes)
	return d
}

func (x chromium) Capture(c *Ctx, w *Writer) error {
	profiles := chromiumProfiles(c.User)
	for _, p := range profiles {
		b := browserByID(p.Browser)
		src := filepath.Join(append(append([]string{c.User.LocalAppData}, b.Dir...), p.Profile, "Bookmarks")...)
		data, err := os.ReadFile(src)
		if err != nil {
			w.Skip(src + " : " + err.Error())
			continue
		}
		base := "files/" + p.Browser + "/" + p.Profile + "/"
		if err := w.Bytes(base+"Bookmarks", data); err != nil {
			return err
		}
		if h, err := ChromiumHTML(data); err == nil {
			if err := w.Bytes(base+"bookmarks.html", []byte(h)); err != nil {
				return err
			}
		}
	}
	return w.Data(profiles)
}

func (x chromium) PlanRestore(r *RCtx) []*Op {
	var profiles []chromiumProfile
	if !r.Data(x.ID(), &profiles) {
		return nil
	}
	var ops []*Op
	for _, p := range profiles {
		b := browserByID(p.Browser)
		root := filepath.Join(append([]string{r.User.LocalAppData}, b.Dir...)...)
		target := filepath.Join(root, p.Profile)
		if !exists(target) {
			target = filepath.Join(root, "Default")
		}
		src := "items/" + x.ID() + "/files/" + p.Browser + "/" + p.Profile + "/"
		op := &Op{ID: x.ID() + ":" + p.Browser + "/" + p.Profile, Item: x.ID(), Kind: "merge", Source: src + "Bookmarks", Target: filepath.Join(target, "Bookmarks"), Status: OpPlanned,
			Detail: t(fmt.Sprintf("%d favoris fusionnés dans « Importés de %s » (%s)", p.Count, r.Summary.Host, b.Name), fmt.Sprintf("%d bookmarks merged into \"Imported from %s\" (%s)", p.Count, r.Summary.Host, b.Name)),
			Params: map[string]string{"browser": b.Exe}}
		if run := r.Sys.Running([]string{b.Exe}); len(run) > 0 {
			op.Conflict = true
			op.Detail = t(b.Name+" est ouvert : il sera fermé (ou à fermer) avant la fusion", b.Name+" is open: it will be closed (or must be closed) before merging")
		}
		ops = append(ops, op)
		desk := r.User.Folders[model.FolderDesktop]
		ops = append(ops, &Op{ID: x.ID() + ":html:" + p.Browser + p.Profile, Item: x.ID(), Kind: "file", Source: src + "bookmarks.html", Status: OpPlanned, Policy: "rename",
			Target: filepath.Join(desk, "Favoris Baluchon", fmt.Sprintf("%s - %s.html", b.Name, p.Profile)), Detail: t("export HTML de secours", "backup HTML export")})
	}
	return ops
}

func (x chromium) Restore(r *RCtx, op *Op, src io.Reader) error {
	if op.Kind == "file" {
		return WriteFile(op, src, time.Time{})
	}
	data, err := io.ReadAll(src)
	if err != nil {
		return err
	}
	if exe := op.Params["browser"]; len(r.Sys.Running([]string{exe})) > 0 {
		if !r.Opts.CloseApps {
			return fmt.Errorf("navigateur ouvert (%s) : le fermer puis relancer la restauration", exe)
		}
		if err := r.Sys.CloseApps([]string{exe}); err != nil {
			return err
		}
	}
	existing, _ := os.ReadFile(op.Target)
	merged, err := MergeChromium(existing, data, "Importés de "+r.Summary.Host+" ("+r.Summary.Created.Local().Format("02/01/2006")+")")
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		if err := os.WriteFile(op.Target+".baluchon-bak", existing, 0o600); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(op.Target), 0o755); err != nil {
		return err
	}
	return os.WriteFile(op.Target, merged, 0o600)
}

// CountBookmarks compte les URL d'un fichier Bookmarks Chromium.
func CountBookmarks(data []byte) int {
	var doc map[string]any
	if json.Unmarshal(data, &doc) != nil {
		return 0
	}
	n := 0
	var count func(any)
	count = func(v any) {
		m, ok := v.(map[string]any)
		if !ok {
			return
		}
		if m["type"] == "url" {
			n++
		}
		if ch, ok := m["children"].([]any); ok {
			for _, c := range ch {
				count(c)
			}
		}
	}
	if roots, ok := doc["roots"].(map[string]any); ok {
		for _, r := range roots {
			count(r)
		}
	}
	return n
}

func newGUID() string {
	b := make([]byte, 16)
	rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func maxID(v any, cur int) int {
	m, ok := v.(map[string]any)
	if !ok {
		return cur
	}
	if s, ok := m["id"].(string); ok {
		if n, err := strconv.Atoi(s); err == nil && n > cur {
			cur = n
		}
	}
	if ch, ok := m["children"].([]any); ok {
		for _, c := range ch {
			cur = maxID(c, cur)
		}
	}
	return cur
}

func renumber(v any, next *int) {
	m, ok := v.(map[string]any)
	if !ok {
		return
	}
	*next++
	m["id"] = strconv.Itoa(*next)
	m["guid"] = newGUID()
	delete(m, "meta_info")
	if ch, ok := m["children"].([]any); ok {
		for _, c := range ch {
			renumber(c, next)
		}
	}
}

func chromeTime() string {
	// Microsecondes depuis 1601-01-01.
	return strconv.FormatInt(time.Now().UnixMicro()+11644473600000000, 10)
}

// MergeChromium ajoute les favoris source (barre, autres, synchronisés) dans
// un dossier « label » de la barre de favoris du fichier cible (créé s'il
// n'existe pas). Les identifiants et GUID importés sont renumérotés et la
// somme de contrôle supprimée (le navigateur la recalcule).
func MergeChromium(target, source []byte, label string) ([]byte, error) {
	var src map[string]any
	if err := json.Unmarshal(source, &src); err != nil {
		return nil, fmt.Errorf("favoris source illisibles : %w", err)
	}
	var dst map[string]any
	if len(bytes.TrimSpace(target)) > 0 {
		if err := json.Unmarshal(target, &dst); err != nil {
			return nil, fmt.Errorf("favoris cibles illisibles : %w", err)
		}
	}
	if dst == nil {
		dst = map[string]any{"version": 1, "roots": map[string]any{
			"bookmark_bar": map[string]any{"children": []any{}, "id": "1", "name": "Barre de favoris", "type": "folder", "date_added": chromeTime(), "date_modified": "0", "guid": newGUID()},
			"other":        map[string]any{"children": []any{}, "id": "2", "name": "Autres favoris", "type": "folder", "date_added": chromeTime(), "date_modified": "0", "guid": newGUID()},
			"synced":       map[string]any{"children": []any{}, "id": "3", "name": "Favoris mobiles", "type": "folder", "date_added": chromeTime(), "date_modified": "0", "guid": newGUID()},
		}}
	}
	roots, ok := dst["roots"].(map[string]any)
	if !ok {
		return nil, errors.New("favoris cibles : racines absentes")
	}
	bar, ok := roots["bookmark_bar"].(map[string]any)
	if !ok {
		return nil, errors.New("favoris cibles : barre absente")
	}
	next := 0
	for _, r := range roots {
		next = maxID(r, next)
	}
	srcRoots, _ := src["roots"].(map[string]any)
	var children []any
	for _, key := range []string{"bookmark_bar", "other", "synced"} {
		r, ok := srcRoots[key].(map[string]any)
		if !ok {
			continue
		}
		ch, _ := r["children"].([]any)
		if len(ch) == 0 {
			continue
		}
		name, _ := r["name"].(string)
		children = append(children, map[string]any{"type": "folder", "name": name, "children": ch, "date_added": chromeTime(), "date_modified": "0"})
	}
	folder := map[string]any{"type": "folder", "name": label, "children": children, "date_added": chromeTime(), "date_modified": "0"}
	renumber(folder, &next)
	barCh, _ := bar["children"].([]any)
	bar["children"] = append(barCh, folder)
	delete(dst, "checksum")
	return json.MarshalIndent(dst, "", "   ")
}

// netscapeNode est un nœud générique pour l'export HTML.
type netscapeNode struct {
	Title    string
	URL      string
	Children []netscapeNode
	Folder   bool
}

func writeNetscape(b *strings.Builder, nodes []netscapeNode, depth int) {
	ind := strings.Repeat("    ", depth)
	for _, n := range nodes {
		if n.Folder {
			fmt.Fprintf(b, "%s<DT><H3>%s</H3>\n%s<DL><p>\n", ind, html.EscapeString(n.Title), ind)
			writeNetscape(b, n.Children, depth+1)
			fmt.Fprintf(b, "%s</DL><p>\n", ind)
		} else if n.URL != "" {
			fmt.Fprintf(b, "%s<DT><A HREF=\"%s\">%s</A>\n", ind, html.EscapeString(n.URL), html.EscapeString(n.Title))
		}
	}
}

func netscape(nodes []netscapeNode) string {
	var b strings.Builder
	b.WriteString("<!DOCTYPE NETSCAPE-Bookmark-file-1>\n<META HTTP-EQUIV=\"Content-Type\" CONTENT=\"text/html; charset=UTF-8\">\n<TITLE>Bookmarks</TITLE>\n<H1>Bookmarks</H1>\n<DL><p>\n")
	writeNetscape(&b, nodes, 1)
	b.WriteString("</DL><p>\n")
	return b.String()
}

func chromiumNode(v any) netscapeNode {
	m, _ := v.(map[string]any)
	n := netscapeNode{}
	n.Title, _ = m["name"].(string)
	if m["type"] == "url" {
		n.URL, _ = m["url"].(string)
		return n
	}
	n.Folder = true
	ch, _ := m["children"].([]any)
	for _, c := range ch {
		n.Children = append(n.Children, chromiumNode(c))
	}
	return n
}

// ChromiumHTML exporte un fichier Bookmarks Chromium au format HTML
// Netscape (importable par tous les navigateurs).
func ChromiumHTML(data []byte) (string, error) {
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		return "", err
	}
	roots, _ := doc["roots"].(map[string]any)
	var nodes []netscapeNode
	for _, key := range []string{"bookmark_bar", "other", "synced"} {
		if r, ok := roots[key]; ok {
			n := chromiumNode(r)
			if len(n.Children) > 0 {
				nodes = append(nodes, n)
			}
		}
	}
	return netscape(nodes), nil
}

// --- Firefox ----------------------------------------------------------------

type firefox struct{}

func (firefox) ID() string           { return "firefox" }
func (firefox) Category() string     { return "favoris" }
func (firefox) Title() contract.Text { return t("Favoris Firefox", "Firefox bookmarks") }

type ffProfile struct {
	Profile string `json:"profil"`
	Backup  string `json:"sauvegarde"`
	Count   int    `json:"favoris"`
}

func firefoxBackups(u model.User) []ffProfile {
	var out []ffProfile
	dirs, _ := filepath.Glob(filepath.Join(u.AppData, "Mozilla", "Firefox", "Profiles", "*"))
	for _, d := range dirs {
		files, _ := filepath.Glob(filepath.Join(d, "bookmarkbackups", "*.jsonlz4"))
		if len(files) == 0 {
			continue
		}
		sort.Strings(files) // noms datés : le dernier est le plus récent
		out = append(out, ffProfile{Profile: filepath.Base(d), Backup: files[len(files)-1]})
	}
	return out
}

func (x firefox) Detect(c *Ctx) Detection {
	d := Detection{ID: x.ID(), Category: x.Category(), Title: x.Title(), Default: true}
	for _, p := range firefoxBackups(c.User) {
		if raw, err := os.ReadFile(p.Backup); err == nil {
			if js, err := DecodeMozLz4(raw); err == nil {
				p.Count = countFirefox(js)
			}
		}
		d.Count += p.Count
		d.Details = append(d.Details, fmt.Sprintf("%s : %d", p.Profile, p.Count))
	}
	d.Available = len(d.Details) > 0
	d.Running = c.Sys.Running([]string{"firefox.exe"})
	return d
}

func (x firefox) Capture(c *Ctx, w *Writer) error {
	profiles := firefoxBackups(c.User)
	for i, p := range profiles {
		raw, err := os.ReadFile(p.Backup)
		if err != nil {
			w.Skip(p.Backup + " : " + err.Error())
			continue
		}
		base := "files/" + p.Profile + "/"
		if err := w.Bytes(base+filepath.Base(p.Backup), raw); err != nil {
			return err
		}
		if js, err := DecodeMozLz4(raw); err == nil {
			profiles[i].Count = countFirefox(js)
			if h, err := FirefoxHTML(js); err == nil {
				if err := w.Bytes(base+"bookmarks.html", []byte(h)); err != nil {
					return err
				}
			}
		}
		profiles[i].Backup = filepath.Base(p.Backup)
	}
	return w.Data(profiles)
}

func (x firefox) PlanRestore(r *RCtx) []*Op {
	var profiles []ffProfile
	if !r.Data(x.ID(), &profiles) {
		return nil
	}
	targets, _ := filepath.Glob(filepath.Join(r.User.AppData, "Mozilla", "Firefox", "Profiles", "*"))
	var ops []*Op
	desk := r.User.Folders[model.FolderDesktop]
	for _, p := range profiles {
		src := "items/" + x.ID() + "/files/" + p.Profile + "/"
		ops = append(ops, &Op{ID: x.ID() + ":html:" + p.Profile, Item: x.ID(), Kind: "file", Source: src + "bookmarks.html", Policy: "rename", Status: OpPlanned,
			Target: filepath.Join(desk, "Favoris Baluchon", "Firefox - "+p.Profile+".html"), Detail: t("export HTML importable", "importable HTML export")})
		if len(targets) > 0 {
			ops = append(ops, &Op{ID: x.ID() + ":backup:" + p.Profile, Item: x.ID(), Kind: "file", Source: src + p.Backup, Policy: "rename", Status: OpPlanned,
				Target: filepath.Join(targets[0], "bookmarkbackups", p.Backup), Detail: t("sauvegarde copiée dans le profil Firefox cible", "backup copied into the target Firefox profile")})
		}
		ops = append(ops, Manual(x.ID(), t(fmt.Sprintf("Firefox : Marque-pages > Gérer > Importer et sauvegarder > Restaurer (%d favoris, profil %s)", p.Count, p.Profile),
			fmt.Sprintf("Firefox: Bookmarks > Manage > Import and Backup > Restore (%d bookmarks, profile %s)", p.Count, p.Profile))))
	}
	return ops
}

func (firefox) Restore(r *RCtx, op *Op, src io.Reader) error { return WriteFile(op, src, time.Time{}) }

// DecodeMozLz4 décode un fichier mozLz4 (« mozLz40\0 », taille, bloc LZ4).
func DecodeMozLz4(raw []byte) ([]byte, error) {
	if len(raw) < 12 || string(raw[:8]) != "mozLz40\x00" {
		return nil, errors.New("format mozLz4 invalide")
	}
	size := binary.LittleEndian.Uint32(raw[8:12])
	if size > 256<<20 {
		return nil, errors.New("mozLz4 trop volumineux")
	}
	out := make([]byte, size)
	n, err := lz4.UncompressBlock(raw[12:], out)
	if err != nil {
		return nil, err
	}
	return out[:n], nil
}

func firefoxNode(v any) netscapeNode {
	m, _ := v.(map[string]any)
	n := netscapeNode{}
	n.Title, _ = m["title"].(string)
	if u, ok := m["uri"].(string); ok {
		n.URL = u
		return n
	}
	n.Folder = true
	ch, _ := m["children"].([]any)
	for _, c := range ch {
		n.Children = append(n.Children, firefoxNode(c))
	}
	return n
}

func countFirefox(js []byte) int {
	var root map[string]any
	if json.Unmarshal(js, &root) != nil {
		return 0
	}
	var count func(netscapeNode) int
	count = func(n netscapeNode) int {
		c := 0
		if n.URL != "" && !strings.HasPrefix(n.URL, "place:") {
			c = 1
		}
		for _, ch := range n.Children {
			c += count(ch)
		}
		return c
	}
	return count(firefoxNode(root))
}

// FirefoxHTML exporte une sauvegarde JSON Firefox au format HTML Netscape.
func FirefoxHTML(js []byte) (string, error) {
	var root map[string]any
	if err := json.Unmarshal(js, &root); err != nil {
		return "", err
	}
	return netscape(firefoxNode(root).Children), nil
}
