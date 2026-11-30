package items

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/maxb1906/etabli/baluchon/internal/model"
	"github.com/maxb1906/etabli/pkg/contract"
	"github.com/maxb1906/etabli/pkg/winutil"
)

// --- Signatures Outlook -----------------------------------------------------

type outlook struct{}

const mailSettings = `Software\Microsoft\Office\16.0\Common\MailSettings`

type outlookData struct {
	New        string `json:"nouvelle"`
	Reply      string `json:"reponse"`
	NewOutlook bool   `json:"nouvel_outlook"`
}

func (outlook) ID() string           { return "outlook" }
func (outlook) Category() string     { return "outlook" }
func (outlook) Title() contract.Text { return t("Signatures Outlook", "Outlook signatures") }

func sigDir(u model.User) string { return filepath.Join(u.AppData, "Microsoft", "Signatures") }

func newOutlook(u model.User) bool {
	v, err := u.Reg.Get(`Software\Microsoft\Office\16.0\Outlook\Preferences`, "UseNewOutlook")
	return err == nil && v.Int == 1
}

func (x outlook) Detect(c *Ctx) Detection {
	d := Detection{ID: x.ID(), Category: x.Category(), Title: x.Title(), Default: true}
	entries, _ := os.ReadDir(sigDir(c.User))
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".htm") {
			d.Count++
			d.Details = append(d.Details, strings.TrimSuffix(e.Name(), ".htm"))
		}
	}
	_, d.Size = treeSize(c, sigDir(c.User))
	d.Available = d.Count > 0
	if newOutlook(c.User) {
		d.Notes = append(d.Notes, t("Nouvel Outlook détecté : ses signatures sont stockées dans le cloud (rien à copier pour lui).", "New Outlook detected: its signatures are stored in the cloud (nothing to copy for it)."))
	}
	d.Running = c.Sys.Running([]string{"outlook.exe"})
	return d
}

func (x outlook) Capture(c *Ctx, w *Writer) error {
	if err := copyTreeItem(c, w, sigDir(c.User), "Signatures"); err != nil {
		return err
	}
	return w.Data(outlookData{New: c.User.Reg.String(mailSettings, "NewSignature"), Reply: c.User.Reg.String(mailSettings, "ReplySignature"), NewOutlook: newOutlook(c.User)})
}

func (x outlook) PlanRestore(r *RCtx) []*Op {
	var d outlookData
	if !r.Data(x.ID(), &d) {
		return nil
	}
	ops := restoreTree(r, x.ID(), "Signatures", sigDir(r.User))
	if d.New != "" || d.Reply != "" {
		ops = append(ops, &Op{ID: x.ID() + ":defaut", Item: x.ID(), Kind: "registry", Status: OpPlanned, Target: `HKCU\` + mailSettings,
			Params: map[string]string{"new": d.New, "reply": d.Reply},
			Detail: t("signature par défaut : "+d.New+" / réponse : "+d.Reply, "default signature: "+d.New+" / reply: "+d.Reply)})
	}
	if d.NewOutlook {
		ops = append(ops, Manual(x.ID(), t("Nouvel Outlook : vérifier les signatures dans Paramètres > Comptes > Signatures (stockées dans le cloud).", "New Outlook: check signatures in Settings > Accounts > Signatures (stored in the cloud).")))
	}
	return ops
}

func (x outlook) Restore(r *RCtx, op *Op, src io.Reader) error {
	if op.Kind == "registry" {
		for name, key := range map[string]string{"NewSignature": "new", "ReplySignature": "reply"} {
			if v := op.Params[key]; v != "" {
				if err := r.User.Reg.Set(mailSettings, winutil.SZ(name, v)); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return WriteFile(op, src, time.Time{})
}

// --- Wi-Fi ------------------------------------------------------------------

type wifi struct{}

func (wifi) ID() string           { return "wifi" }
func (wifi) Category() string     { return "reseau" }
func (wifi) Title() contract.Text { return t("Profils Wi-Fi", "Wi-Fi profiles") }

func (x wifi) Detect(c *Ctx) Detection {
	d := Detection{ID: x.ID(), Category: x.Category(), Title: x.Title(), Default: true}
	names, err := c.Sys.WifiNames()
	if err != nil {
		d.Notes = append(d.Notes, t("Wi-Fi indisponible : "+err.Error(), "Wi-Fi unavailable: "+err.Error()))
		return d
	}
	d.Count, d.Details, d.Available = len(names), names, len(names) > 0
	if !c.Admin {
		d.Notes = append(d.Notes, t("Sans droits administrateur, les clés Wi-Fi ne sont pas lisibles en clair : seuls les paramètres seront restaurés.", "Without administrator rights Wi-Fi keys cannot be read in clear: only settings will be restored."))
	}
	return d
}

func (x wifi) Capture(c *Ctx, w *Writer) error {
	profiles, err := c.Sys.WifiProfiles()
	if err != nil {
		w.Skip("Wi-Fi : " + err.Error())
		return w.Data([]model.Wifi{})
	}
	for _, p := range profiles {
		w.res.Count++
		if p.EAP {
			w.Note(t("Profil 802.1X « "+p.Name+" » : configuration seule, sans secrets.", "802.1X profile \""+p.Name+"\": settings only, no secrets."))
		}
	}
	return w.Data(profiles)
}

func (x wifi) PlanRestore(r *RCtx) []*Op {
	var profiles []model.Wifi
	if !r.Data(x.ID(), &profiles) {
		return nil
	}
	existing, _ := r.Sys.WifiNames()
	have := map[string]bool{}
	for _, n := range existing {
		have[strings.ToLower(n)] = true
	}
	var ops []*Op
	for i, p := range profiles {
		op := &Op{ID: x.ID() + ":" + p.Name, Item: x.ID(), Kind: "wifi", Status: OpPlanned, Target: p.Name, Params: map[string]string{"index": fmt.Sprint(i)},
			Detail: t("profil Wi-Fi "+p.Name, "Wi-Fi profile "+p.Name)}
		if have[strings.ToLower(p.Name)] {
			op.Conflict, op.Policy = true, "keep"
			op.Detail = t("profil déjà présent, conservé", "profile already present, kept")
		}
		if !p.HasKey && !p.EAP {
			op.Detail = t(p.Name+" : clé non capturée (à saisir à la première connexion)", p.Name+": key not captured (to be entered at first connection)")
		}
		ops = append(ops, op)
	}
	return ops
}

func (x wifi) Restore(r *RCtx, op *Op, _ io.Reader) error {
	if op.Conflict && op.Policy == "keep" {
		op.Status = OpSkipped
		return nil
	}
	var profiles []model.Wifi
	r.Data(x.ID(), &profiles)
	var i int
	fmt.Sscan(op.Params["index"], &i)
	if i < 0 || i >= len(profiles) {
		return fmt.Errorf("profil introuvable")
	}
	return r.Sys.SetWifi(profiles[i].XML)
}

// --- Lecteurs réseau ----------------------------------------------------------

type netdrives struct{}

type drive struct {
	Letter string `json:"lettre"`
	Path   string `json:"chemin"`
	User   string `json:"compte,omitempty"`
}

func (netdrives) ID() string           { return "netdrives" }
func (netdrives) Category() string     { return "reseau" }
func (netdrives) Title() contract.Text { return t("Lecteurs réseau", "Network drives") }

func readDrives(u model.User) []drive {
	letters, _ := u.Reg.Subkeys("Network")
	var out []drive
	for _, l := range letters {
		p := u.Reg.String(`Network\`+l, "RemotePath")
		if p != "" {
			out = append(out, drive{Letter: strings.ToUpper(l), Path: p, User: u.Reg.String(`Network\`+l, "UserName")})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Letter < out[j].Letter })
	return out
}

func (x netdrives) Detect(c *Ctx) Detection {
	d := Detection{ID: x.ID(), Category: x.Category(), Title: x.Title(), Default: true}
	for _, dr := range readDrives(c.User) {
		d.Details = append(d.Details, dr.Letter+": "+dr.Path)
	}
	d.Count, d.Available = len(d.Details), len(d.Details) > 0
	return d
}

func (x netdrives) Capture(c *Ctx, w *Writer) error {
	ds := readDrives(c.User)
	w.res.Count = len(ds)
	return w.Data(ds)
}

func (x netdrives) PlanRestore(r *RCtx) []*Op {
	var ds []drive
	if !r.Data(x.ID(), &ds) {
		return nil
	}
	existing := map[string]bool{}
	for _, d := range readDrives(r.User) {
		existing[d.Letter] = true
	}
	var ops []*Op
	for _, d := range ds {
		op := &Op{ID: x.ID() + ":" + d.Letter, Item: x.ID(), Kind: "drive", Status: OpPlanned, Target: d.Letter + ":", Source: d.Path,
			Params: map[string]string{"user": d.User}, Detail: t(d.Letter+": → "+d.Path, d.Letter+": → "+d.Path)}
		if existing[d.Letter] {
			op.Conflict, op.Policy = true, "keep"
			op.Detail = t("lettre "+d.Letter+": déjà utilisée sur le poste cible, conservée", "letter "+d.Letter+": already used on the target, kept")
		} else if host := uncHost(d.Path); host != "" && !r.Sys.Reachable(host) {
			op.Detail = t(d.Letter+": → "+d.Path+" (serveur injoignable actuellement)", d.Letter+": → "+d.Path+" (server currently unreachable)")
		}
		ops = append(ops, op)
	}
	return ops
}

func uncHost(p string) string {
	h, _, _ := strings.Cut(strings.TrimPrefix(p, `\\`), `\`)
	return h
}

func (x netdrives) Restore(r *RCtx, op *Op, _ io.Reader) error {
	if op.Conflict && op.Policy == "keep" {
		op.Status = OpSkipped
		return nil
	}
	letter := strings.TrimSuffix(op.Target, ":")
	if r.User.Current {
		return r.Sys.MapDrive(letter, op.Source, op.Params["user"])
	}
	// Utilisateur hors session : mappage persistant écrit dans sa ruche.
	k := `Network\` + letter
	for _, v := range []winutil.Value{winutil.SZ("RemotePath", op.Source), winutil.SZ("UserName", op.Params["user"]), winutil.SZ("ProviderName", "Microsoft Windows Network"),
		winutil.DWORD("ProviderType", 0x20000), winutil.DWORD("ConnectionType", 1), winutil.DWORD("DeferFlags", 4)} {
		if err := r.User.Reg.Set(k, v); err != nil {
			return err
		}
	}
	return nil
}

// --- Imprimantes --------------------------------------------------------------

type printers struct{}

type printerData struct {
	Connections []string `json:"connexions"`
	Default     string   `json:"defaut"`
	Local       []string `json:"locales"`
}

func (printers) ID() string           { return "printers" }
func (printers) Category() string     { return "reseau" }
func (printers) Title() contract.Text { return t("Imprimantes", "Printers") }

func readPrinters(c *Ctx) printerData {
	var d printerData
	keys, _ := c.User.Reg.Subkeys(`Printers\Connections`)
	for _, k := range keys {
		// ",,serveur,file" → \\serveur\file
		parts := strings.Split(strings.TrimPrefix(k, ",,"), ",")
		if len(parts) == 2 {
			d.Connections = append(d.Connections, `\\`+parts[0]+`\`+parts[1])
		}
	}
	dev := c.User.Reg.String(`Software\Microsoft\Windows NT\CurrentVersion\Windows`, "Device")
	d.Default, _, _ = strings.Cut(dev, ",")
	if c.User.Current {
		_, d.Local, _ = c.Sys.Printers()
	}
	return d
}

func (x printers) Detect(c *Ctx) Detection {
	d := Detection{ID: x.ID(), Category: x.Category(), Title: x.Title(), Default: true}
	p := readPrinters(c)
	d.Details = append(append([]string{}, p.Connections...), p.Local...)
	d.Count, d.Available = len(d.Details), len(d.Details) > 0
	if len(p.Local) > 0 {
		d.Notes = append(d.Notes, t("Imprimantes locales/USB listées seulement (pilote à installer).", "Local/USB printers listed only (driver required)."))
	}
	return d
}

func (x printers) Capture(c *Ctx, w *Writer) error {
	p := readPrinters(c)
	w.res.Count = len(p.Connections) + len(p.Local)
	return w.Data(p)
}

func (x printers) PlanRestore(r *RCtx) []*Op {
	var p printerData
	if !r.Data(x.ID(), &p) {
		return nil
	}
	var ops []*Op
	for _, name := range p.Connections {
		if !r.User.Current {
			ops = append(ops, Manual(x.ID(), t("Imprimante à reconnecter dans la session de l'utilisateur : "+name, "Printer to reconnect in the user's session: "+name)))
			continue
		}
		op := &Op{ID: x.ID() + ":" + name, Item: x.ID(), Kind: "printer", Status: OpPlanned, Target: name, Detail: t("connexion "+name, "connection "+name)}
		if h := uncHost(name); h != "" && !r.Sys.Reachable(h) {
			op.Detail = t(name+" (serveur d'impression injoignable : échec probable)", name+" (print server unreachable: likely to fail)")
		}
		if strings.EqualFold(name, p.Default) {
			op.Params = map[string]string{"default": "1"}
		}
		ops = append(ops, op)
	}
	for _, l := range p.Local {
		ops = append(ops, Manual(x.ID(), t("Imprimante locale à installer avec son pilote : "+l, "Local printer to install with its driver: "+l)))
	}
	return ops
}

func (x printers) Restore(r *RCtx, op *Op, _ io.Reader) error {
	if err := r.Sys.AddPrinter(op.Target); err != nil {
		return err
	}
	if op.Params["default"] == "1" {
		return r.Sys.SetDefaultPrinter(op.Target)
	}
	return nil
}

// --- Clés SSH -----------------------------------------------------------------

type ssh struct{}

func (ssh) ID() string           { return "ssh" }
func (ssh) Category() string     { return "ssh" }
func (ssh) Title() contract.Text { return t("Clés SSH", "SSH keys") }

func sshDir(u model.User) string { return filepath.Join(u.Profile, ".ssh") }

// UnprotectedKey indique une clé privée sans phrase de passe.
func UnprotectedKey(data []byte) bool {
	s := string(data)
	switch {
	case strings.Contains(s, "-----BEGIN OPENSSH PRIVATE KEY-----"):
		var body strings.Builder
		sc := bufio.NewScanner(strings.NewReader(s))
		for sc.Scan() {
			l := strings.TrimSpace(sc.Text())
			if l != "" && !strings.HasPrefix(l, "-----") {
				body.WriteString(l)
			}
		}
		raw, err := base64.StdEncoding.DecodeString(body.String())
		if err != nil || !bytes.HasPrefix(raw, []byte("openssh-key-v1\x00")) || len(raw) < 19 {
			return false
		}
		rest := raw[len("openssh-key-v1\x00"):]
		n := int(rest[0])<<24 | int(rest[1])<<16 | int(rest[2])<<8 | int(rest[3])
		return n+4 <= len(rest) && string(rest[4:4+n]) == "none"
	case strings.Contains(s, "-----BEGIN RSA PRIVATE KEY-----"), strings.Contains(s, "-----BEGIN EC PRIVATE KEY-----"), strings.Contains(s, "-----BEGIN DSA PRIVATE KEY-----"):
		return !strings.Contains(s, "ENCRYPTED")
	case strings.Contains(s, "-----BEGIN PRIVATE KEY-----"):
		return true
	}
	return false
}

func (x ssh) Detect(c *Ctx) Detection {
	d := Detection{ID: x.ID(), Category: x.Category(), Title: x.Title(), Default: true}
	d.Count, d.Size = treeSize(c, sshDir(c.User))
	d.Available = d.Count > 0
	walk(c, sshDir(c.User), func(p, rel string, _ fs.FileInfo) error {
		if b, err := os.ReadFile(p); err == nil && UnprotectedKey(b) {
			d.Notes = append(d.Notes, t("Clé privée sans phrase de passe : "+rel, "Private key without passphrase: "+rel))
		}
		return nil
	}, func(string) {})
	return d
}

func (x ssh) Capture(c *Ctx, w *Writer) error {
	if err := copyTreeItem(c, w, sshDir(c.User), "ssh"); err != nil {
		return err
	}
	return w.Data(map[string]string{"source": sshDir(c.User)})
}

func (x ssh) PlanRestore(r *RCtx) []*Op {
	if !r.Data(x.ID(), &map[string]string{}) {
		return nil
	}
	ops := restoreTree(r, x.ID(), "ssh", sshDir(r.User))
	if len(ops) > 0 {
		ops = append(ops, &Op{ID: x.ID() + ":acl", Item: x.ID(), Kind: "acl", Status: OpPlanned, Target: sshDir(r.User),
			Detail: t("droits restreints à "+r.User.Name+" (SYSTEM et Administrateurs conservés)", "rights restricted to "+r.User.Name+" (SYSTEM and Administrators kept)")})
	}
	return ops
}

func (x ssh) Restore(r *RCtx, op *Op, src io.Reader) error {
	if op.Kind != "acl" {
		if err := WriteFile(op, src, time.Time{}); err != nil {
			return err
		}
		if b, err := os.ReadFile(op.Target); err == nil && strings.Contains(string(b), r.Source.Profile) {
			// config, known_hosts : chemins réécrits vers le nouveau profil.
			return os.WriteFile(op.Target, []byte(r.Rewriter.Text(string(b))), 0o600)
		}
		return nil
	}
	return filepath.WalkDir(op.Target, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return r.Sys.RestrictACL(p, r.User.SID)
	})
}
