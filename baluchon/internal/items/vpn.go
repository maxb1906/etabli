package items

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/maxb1906/etabli/baluchon/internal/model"
	"github.com/maxb1906/etabli/pkg/contract"
	"github.com/maxb1906/etabli/pkg/winutil"
)

// --- VPN Windows (rasphone.pbk) ---------------------------------------------

type vpnWindows struct{}

func (vpnWindows) ID() string           { return "vpn.windows" }
func (vpnWindows) Category() string     { return "vpn" }
func (vpnWindows) Title() contract.Text { return t("VPN Windows", "Windows VPN") }

func pbkPath(u model.User) string {
	return filepath.Join(u.AppData, "Microsoft", "Network", "Connections", "Pbk", "rasphone.pbk")
}

// PbkSections liste les connexions d'un annuaire rasphone.pbk.
func PbkSections(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") && strings.HasSuffix(l, "]") {
			out = append(out, l[1:len(l)-1])
		}
	}
	return out
}

// MergePbk ajoute à target les sections de source absentes de target.
func MergePbk(target, source string) (string, []string) {
	have := map[string]bool{}
	for _, s := range PbkSections(target) {
		have[strings.ToLower(s)] = true
	}
	var added []string
	var b strings.Builder
	b.WriteString(strings.TrimRight(target, "\r\n"))
	var cur string
	var keep bool
	for _, l := range strings.Split(strings.ReplaceAll(source, "\r\n", "\n"), "\n") {
		tl := strings.TrimSpace(l)
		if strings.HasPrefix(tl, "[") && strings.HasSuffix(tl, "]") {
			cur = tl[1 : len(tl)-1]
			keep = !have[strings.ToLower(cur)]
			if keep {
				added = append(added, cur)
				b.WriteString("\r\n\r\n")
			}
		}
		if keep && cur != "" {
			b.WriteString(l + "\r\n")
		}
	}
	return strings.TrimLeft(b.String(), "\r\n"), added
}

func (x vpnWindows) Detect(c *Ctx) Detection {
	d := Detection{ID: x.ID(), Category: x.Category(), Title: x.Title(), Default: true}
	if b, err := os.ReadFile(pbkPath(c.User)); err == nil {
		d.Details = PbkSections(string(b))
	}
	d.Count, d.Available = len(d.Details), len(d.Details) > 0
	if d.Available {
		d.Notes = append(d.Notes, t("Les identifiants VPN ne sont pas copiés.", "VPN credentials are not copied."))
	}
	return d
}

func (x vpnWindows) Capture(c *Ctx, w *Writer) error {
	if exists(pbkPath(c.User)) {
		if err := w.File("files/rasphone.pbk", pbkPath(c.User)); err != nil {
			return err
		}
	}
	return w.Data(map[string]bool{"pbk": exists(pbkPath(c.User))})
}

func (x vpnWindows) PlanRestore(r *RCtx) []*Op {
	var d map[string]bool
	if !r.Data(x.ID(), &d) || !d["pbk"] {
		return nil
	}
	return []*Op{{ID: x.ID() + ":pbk", Item: x.ID(), Kind: "merge", Status: OpPlanned, Source: "items/" + x.ID() + "/files/rasphone.pbk", Target: pbkPath(r.User),
		Detail: t("connexions VPN ajoutées à l'annuaire existant", "VPN connections added to the existing phonebook")}}
}

func (x vpnWindows) Restore(r *RCtx, op *Op, src io.Reader) error {
	b, err := io.ReadAll(src)
	if err != nil {
		return err
	}
	existing, _ := os.ReadFile(op.Target)
	merged, added := MergePbk(string(existing), r.Rewriter.Text(string(b)))
	if len(existing) > 0 {
		os.WriteFile(op.Target+".baluchon-bak", existing, 0o600)
	}
	if err := os.MkdirAll(filepath.Dir(op.Target), 0o755); err != nil {
		return err
	}
	op.Detail = t("ajoutées : "+strings.Join(added, ", "), "added: "+strings.Join(added, ", "))
	return os.WriteFile(op.Target, []byte(merged), 0o600)
}

// --- Greffons VPN tiers --------------------------------------------------------

// openvpn : configurations utilisateur (%USERPROFILE%\OpenVPN\config).
type openvpn struct{}

func (openvpn) ID() string       { return "vpn.openvpn" }
func (openvpn) Category() string { return "vpn" }
func (openvpn) Title() contract.Text {
	return t("VPN OpenVPN (configurations)", "OpenVPN (configurations)")
}

func ovpnDir(u model.User) string { return filepath.Join(u.Profile, "OpenVPN", "config") }

func (x openvpn) Detect(c *Ctx) Detection {
	d := Detection{ID: x.ID(), Category: x.Category(), Title: x.Title(), Default: true}
	d.Count, d.Size = treeSize(c, ovpnDir(c.User))
	d.Available = d.Count > 0
	return d
}

func (x openvpn) Capture(c *Ctx, w *Writer) error {
	if err := copyTreeItem(c, w, ovpnDir(c.User), "config"); err != nil {
		return err
	}
	return w.Data(map[string]string{})
}

func (x openvpn) PlanRestore(r *RCtx) []*Op {
	if !r.Data(x.ID(), &map[string]string{}) {
		return nil
	}
	return restoreTree(r, x.ID(), "config", ovpnDir(r.User))
}

func (openvpn) Restore(r *RCtx, op *Op, src io.Reader) error { return WriteFile(op, src, time.Time{}) }

// wireguard : les tunnels sont chiffrés par DPAPI (liés au poste) ; seuls
// les exports (« Exporter les tunnels » → wireguard-export.zip) sont copiés.
type wireguard struct{}

func (wireguard) ID() string       { return "vpn.wireguard" }
func (wireguard) Category() string { return "vpn" }
func (wireguard) Title() contract.Text {
	return t("VPN WireGuard (tunnels exportés)", "WireGuard (exported tunnels)")
}

func wgExports(u model.User) []string {
	var out []string
	for _, g := range []string{model.FolderDesktop, model.FolderDocuments, model.FolderDownloads} {
		m, _ := filepath.Glob(filepath.Join(u.Folders[g], "wireguard*.zip"))
		out = append(out, m...)
	}
	return out
}

func (x wireguard) Detect(c *Ctx) Detection {
	d := Detection{ID: x.ID(), Category: x.Category(), Title: x.Title(), Default: true}
	d.Details = wgExports(c.User)
	d.Count, d.Available = len(d.Details), len(d.Details) > 0
	if exists(filepath.Join(os.Getenv("ProgramFiles"), "WireGuard")) && !d.Available {
		d.Notes = append(d.Notes, t("WireGuard installé : exporter les tunnels (WireGuard > Exporter les tunnels en ZIP) sur le Bureau avant la capture.", "WireGuard installed: export tunnels (WireGuard > Export tunnels to zip) to the Desktop before capture."))
	}
	return d
}

func (x wireguard) Capture(c *Ctx, w *Writer) error {
	var names []string
	for _, p := range wgExports(c.User) {
		if err := w.File("files/"+filepath.Base(p), p); err != nil {
			return err
		}
		names = append(names, filepath.Base(p))
	}
	return w.Data(names)
}

func (x wireguard) PlanRestore(r *RCtx) []*Op {
	var names []string
	if !r.Data(x.ID(), &names) || len(names) == 0 {
		return nil
	}
	ops := restoreTree(r, x.ID(), "", r.User.Folders[model.FolderDesktop])
	for _, op := range ops {
		op.Target = filepath.Join(r.User.Folders[model.FolderDesktop], filepath.Base(op.Source))
	}
	return append(ops, Manual(x.ID(), t("WireGuard : Importer les tunnels depuis le fichier ZIP posé sur le Bureau, puis le supprimer.", "WireGuard: Import tunnels from the ZIP file on the Desktop, then delete it.")))
}

func (wireguard) Restore(r *RCtx, op *Op, src io.Reader) error {
	return WriteFile(op, src, time.Time{})
}

// forticlient : tunnels SSL et IPsec (registre HKLM, sans mots de passe).
type forticlient struct{}

const fortiBase = `SOFTWARE\Fortinet\FortiClient`

type fortiTunnel struct {
	Kind   string            `json:"type"` // Sslvpn | Ipsec
	Name   string            `json:"nom"`
	Values map[string]string `json:"valeurs"`
	Ints   map[string]uint64 `json:"entiers"`
}

func (forticlient) ID() string       { return "vpn.forticlient" }
func (forticlient) Category() string { return "vpn" }
func (forticlient) Title() contract.Text {
	return t("VPN FortiClient (tunnels)", "FortiClient VPN (tunnels)")
}

func readForti(reg winutil.Registry) []fortiTunnel {
	var out []fortiTunnel
	for _, kind := range []string{"Sslvpn", "Ipsec"} {
		base := fortiBase + `\` + kind + `\Tunnels`
		names, _ := reg.Subkeys(winutil.HKLM, base)
		for _, n := range names {
			ft := fortiTunnel{Kind: kind, Name: n, Values: map[string]string{}, Ints: map[string]uint64{}}
			vals, _ := reg.Values(winutil.HKLM, base+`\`+n)
			for _, v := range vals {
				if strings.Contains(strings.ToLower(v.Name), "pass") || strings.Contains(strings.ToLower(v.Name), "psk") {
					continue // jamais de secret
				}
				switch v.Type {
				case winutil.RegSZ, winutil.RegExpandSZ:
					ft.Values[v.Name] = v.Str
				case winutil.RegDWORD:
					ft.Ints[v.Name] = v.Int
				}
			}
			out = append(out, ft)
		}
	}
	return out
}

func (x forticlient) Detect(c *Ctx) Detection {
	d := Detection{ID: x.ID(), Category: x.Category(), Title: x.Title(), Default: true}
	for _, ft := range readForti(winutil.SystemRegistry()) {
		d.Details = append(d.Details, ft.Kind+" : "+ft.Name)
	}
	d.Count, d.Available = len(d.Details), len(d.Details) > 0
	return d
}

func (x forticlient) Capture(c *Ctx, w *Writer) error {
	ts := readForti(winutil.SystemRegistry())
	w.res.Count = len(ts)
	return w.Data(ts)
}

func (x forticlient) PlanRestore(r *RCtx) []*Op {
	var ts []fortiTunnel
	if !r.Data(x.ID(), &ts) || len(ts) == 0 {
		return nil
	}
	if !r.Admin {
		return []*Op{Manual(x.ID(), t(fmt.Sprintf("FortiClient : %d tunnel(s) à recréer (restauration en administrateur requise)", len(ts)), fmt.Sprintf("FortiClient: %d tunnel(s) to recreate (restore as administrator required)", len(ts))))}
	}
	var ops []*Op
	for i, ft := range ts {
		ops = append(ops, &Op{ID: x.ID() + ":" + ft.Name, Item: x.ID(), Kind: "registry", Status: OpPlanned, Target: `HKLM\` + fortiBase + `\` + ft.Kind + `\Tunnels\` + ft.Name,
			Params: map[string]string{"index": fmt.Sprint(i)}, Detail: t("tunnel "+ft.Kind+" "+ft.Name+" (mot de passe à ressaisir)", ft.Kind+" tunnel "+ft.Name+" (password to re-enter)")})
	}
	return ops
}

func (x forticlient) Restore(r *RCtx, op *Op, _ io.Reader) error {
	var ts []fortiTunnel
	r.Data(x.ID(), &ts)
	var i int
	fmt.Sscan(op.Params["index"], &i)
	if i < 0 || i >= len(ts) {
		return fmt.Errorf("tunnel introuvable")
	}
	reg := winutil.SystemRegistry()
	key := strings.TrimPrefix(op.Target, `HKLM\`)
	if reg.Exists(winutil.HKLM, key) {
		op.Status = OpSkipped
		op.Detail = t("tunnel déjà présent, conservé", "tunnel already present, kept")
		return nil
	}
	for n, v := range ts[i].Values {
		if err := reg.Set(winutil.HKLM, key, winutil.SZ(n, v)); err != nil {
			return err
		}
	}
	for n, v := range ts[i].Ints {
		if err := reg.Set(winutil.HKLM, key, winutil.DWORD(n, uint32(v))); err != nil {
			return err
		}
	}
	return nil
}

// cisco : profils XML (ProgramData) et préférences utilisateur.
type cisco struct{}

func (cisco) ID() string       { return "vpn.cisco" }
func (cisco) Category() string { return "vpn" }
func (cisco) Title() contract.Text {
	return t("VPN Cisco Secure Client (profils)", "Cisco Secure Client VPN (profiles)")
}

var ciscoProducts = []string{"Cisco Secure Client", "Cisco AnyConnect Secure Mobility Client"}

func ciscoProfileDirs() []string {
	var out []string
	for _, p := range ciscoProducts {
		sub := []string{"Cisco", p, "VPN", "Profile"}
		if strings.Contains(p, "AnyConnect") {
			sub = []string{"Cisco", p, "Profile"}
		}
		out = append(out, filepath.Join(append([]string{os.Getenv("ProgramData")}, sub...)...))
	}
	return out
}

func ciscoPrefs(u model.User) []string {
	var out []string
	for _, p := range ciscoProducts {
		sub := filepath.Join(u.LocalAppData, "Cisco", p)
		if !strings.Contains(p, "AnyConnect") {
			sub = filepath.Join(sub, "VPN")
		}
		out = append(out, filepath.Join(sub, "preferences.xml"))
	}
	return out
}

func (x cisco) Detect(c *Ctx) Detection {
	d := Detection{ID: x.ID(), Category: x.Category(), Title: x.Title(), Default: true}
	for _, dir := range ciscoProfileDirs() {
		m, _ := filepath.Glob(filepath.Join(dir, "*.xml"))
		for _, f := range m {
			d.Details = append(d.Details, filepath.Base(f))
		}
	}
	for _, p := range ciscoPrefs(c.User) {
		if exists(p) {
			d.Details = append(d.Details, "preferences.xml")
		}
	}
	d.Count, d.Available = len(d.Details), len(d.Details) > 0
	return d
}

func (x cisco) Capture(c *Ctx, w *Writer) error {
	for i, dir := range ciscoProfileDirs() {
		m, _ := filepath.Glob(filepath.Join(dir, "*.xml"))
		for _, f := range m {
			if err := w.File(fmt.Sprintf("files/profiles%d/%s", i, filepath.Base(f)), f); err != nil {
				return err
			}
		}
	}
	for i, p := range ciscoPrefs(c.User) {
		if exists(p) {
			if err := w.File(fmt.Sprintf("files/prefs%d/preferences.xml", i), p); err != nil {
				return err
			}
		}
	}
	return w.Data(map[string]string{})
}

func (x cisco) PlanRestore(r *RCtx) []*Op {
	if !r.Data(x.ID(), &map[string]string{}) {
		return nil
	}
	var ops []*Op
	dirs, prefs := ciscoProfileDirs(), ciscoPrefs(r.User)
	for i := range ciscoProducts {
		profileOps := restoreTree(r, x.ID(), fmt.Sprintf("profiles%d", i), dirs[i])
		if len(profileOps) > 0 && !r.Admin {
			ops = append(ops, Manual(x.ID(), t("Cisco : profils VPN à copier dans "+dirs[i]+" (administrateur requis)", "Cisco: VPN profiles to copy into "+dirs[i]+" (administrator required)")))
		} else {
			ops = append(ops, profileOps...)
		}
		ops = append(ops, restoreTree(r, x.ID(), fmt.Sprintf("prefs%d", i), filepath.Dir(prefs[i]))...)
	}
	return ops
}

func (cisco) Restore(r *RCtx, op *Op, src io.Reader) error { return WriteFile(op, src, time.Time{}) }
