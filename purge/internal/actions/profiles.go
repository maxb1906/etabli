package actions

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/maxb1906/socle/v2/cli"
	safety "github.com/maxb1906/socle/v2/safety/filet"
	"github.com/maxb1906/socle/v2/suite"
	"github.com/maxb1906/socle/v2/winutil"
)

const (
	profileList = `SOFTWARE\Microsoft\Windows NT\CurrentVersion\ProfileList`
	profileGuid = `SOFTWARE\Microsoft\Windows NT\CurrentVersion\ProfileGuid`
)

// Profile est un profil utilisateur lu dans ProfileList.
type Profile struct {
	SID      string    `json:"sid"`
	Key      string    `json:"cle"`
	Path     string    `json:"chemin"`
	Account  string    `json:"compte"`
	Resolved bool      `json:"resolu"`
	Loaded   bool      `json:"charge"`
	Special  bool      `json:"special"`
	Current  bool      `json:"courant"`
	Excluded bool      `json:"exclu"`
	LastUse  time.Time `json:"derniere_utilisation"`
	Source   string    `json:"source_date"` // unload | ntuser | inconnue
	Exists   bool      `json:"dossier_present"`
	Bak      bool      `json:"bak"`
	Temp     bool      `json:"temporaire"`
	State    uint64    `json:"state"`
	RefCount uint64    `json:"refcount"`
}

// specialFolders ne sont jamais traités comme des profils orphelins.
var specialFolders = []string{"Default", "Default User", "Public", "All Users", "defaultuser0", "WDAGUtilityAccount"}

func filetime(high, low uint64) time.Time {
	v := high<<32 | low
	const epochDiff = 116444736000000000
	if v <= epochDiff {
		return time.Time{}
	}
	return time.Unix(0, int64(v-epochDiff)*100)
}

func isUserSID(sid string) bool {
	return strings.HasPrefix(sid, "S-1-5-21-") || strings.HasPrefix(sid, "S-1-12-1-")
}

// IsTempProfile reconnaît un dossier de profil temporaire (C:\Users\TEMP,
// C:\Users\TEMP.DOMAINE.000) d'après son nom, jamais d'après le reste du
// chemin (qui peut contenir …\AppData\Local\Temp\…).
func IsTempProfile(path string) bool {
	base := strings.ToUpper(filepath.Base(strings.ReplaceAll(path, `\`, string(filepath.Separator))))
	return base == "TEMP" || strings.HasPrefix(base, "TEMP.")
}

// ReadProfiles lit ProfileList et complète chaque profil.
func ReadProfiles(c *Ctx) ([]Profile, error) {
	keys, err := c.Reg.Subkeys(winutil.HKLM, profileList)
	if err != nil {
		return nil, err
	}
	cur := c.Sys.CurrentUserSID()
	var out []Profile
	for _, k := range keys {
		sid := strings.TrimSuffix(k, ".bak")
		kp := profileList + `\` + k
		p := Profile{SID: sid, Key: k, Bak: strings.HasSuffix(k, ".bak")}
		p.Path, _ = winutil.GetString(c.Reg, winutil.HKLM, kp, "ProfileImagePath")
		p.Path = c.expandPath(p.Path)
		p.State, _ = winutil.GetInt(c.Reg, winutil.HKLM, kp, "State")
		p.RefCount, _ = winutil.GetInt(c.Reg, winutil.HKLM, kp, "RefCount")
		p.Special = !isUserSID(sid)
		p.Loaded = c.Reg.Exists(winutil.HKU, sid)
		p.Current = sid == cur
		p.Account, p.Resolved = c.Sys.ResolveSID(sid)
		p.Exists = exists(p.Path)
		p.Temp = IsTempProfile(p.Path)
		hi, okh := winutil.GetInt(c.Reg, winutil.HKLM, kp, "LocalProfileUnloadTimeHigh")
		lo, okl := winutil.GetInt(c.Reg, winutil.HKLM, kp, "LocalProfileUnloadTimeLow")
		if okh && okl {
			p.LastUse, p.Source = filetime(hi, lo), "unload"
		}
		if p.LastUse.IsZero() {
			if st, err := os.Stat(filepath.Join(p.Path, "NTUSER.DAT")); err == nil {
				p.LastUse, p.Source = st.ModTime(), "ntuser"
			} else {
				p.Source = "inconnue"
			}
		}
		base := filepath.Base(p.Path)
		for _, ex := range c.Opts.Exclude {
			if strings.EqualFold(ex, base) || strings.EqualFold(ex, p.Account) || strings.EqualFold(ex, sid) {
				p.Excluded = true
			}
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

type profilesFamily struct{}

func (profilesFamily) ID() string { return "profiles" }

func (f profilesFamily) Plan(c *Ctx) []safety.Action {
	profiles, err := ReadProfiles(c)
	if err != nil {
		c.Gap("unavailable", t("ProfileList illisible : "+err.Error(), "ProfileList unreadable: "+err.Error()))
		return nil
	}
	var out []safety.Action
	byKey := map[string]Profile{}
	referenced := map[string]bool{}
	for _, p := range profiles {
		byKey[p.Key] = p
		referenced[strings.ToLower(filepath.Clean(p.Path))] = true
	}
	for _, p := range profiles {
		if p.Special {
			continue
		}
		label := p.Account
		if label == "" {
			label = filepath.Base(p.Path)
		}
		protected := p.Loaded || p.Current || p.Excluded
		// Réparation guidée : SID et SID.bak coexistent.
		if p.Bak {
			if main, ok := byKey[p.SID]; ok {
				out = append(out, f.repairAction(main, p, label))
			} else {
				out = append(out, f.renameBakAction(p, label))
			}
			continue
		}
		if _, hasBak := byKey[p.SID+".bak"]; hasBak {
			continue
		}
		if !p.Exists {
			out = append(out, safety.Action{
				ID: "profiles.orphan_key:" + p.SID, Kind: "profiles.orphan_key", Category: "profils", Risk: cli.RiskLow, Reversible: true, Admin: true,
				Title:    t(fmt.Sprintf("Clé ProfileList sans dossier : %s (%s)", label, p.Path), fmt.Sprintf("ProfileList key without folder: %s (%s)", label, p.Path)),
				Steps:    []safety.Step{{Kind: "reg-export", Target: `HKLM\` + profileList + `\` + p.Key}, {Kind: "reg-delete", Target: `HKLM\` + profileList + `\` + p.Key}},
				Selected: !protected && selectedIn(c.Opts.Profile, ProfileStandard, ProfileRecycle), Params: map[string]string{"sid": p.SID, "key": p.Key},
			})
			continue
		}
		if protected {
			continue
		}
		inactive := !p.LastUse.IsZero() && c.Now.Sub(p.LastUse) > time.Duration(c.Opts.InactiveDays)*24*time.Hour
		reason := ""
		switch {
		case !p.Resolved && p.Account == "":
			reason = "sid_inconnu"
		case p.Temp:
			reason = "temporaire"
		case inactive:
			reason = "inactif"
		case c.Opts.Profile == ProfileRecycle:
			reason = "recycle"
		default:
			continue
		}
		size, _ := safety.DirSize(p.Path)
		days := "?"
		if !p.LastUse.IsZero() {
			days = fmt.Sprint(int(c.Now.Sub(p.LastUse).Hours() / 24))
		}
		why := map[string][2]string{
			"sid_inconnu": {"compte supprimé (SID non résolu)", "deleted account (unresolved SID)"},
			"temporaire":  {"chemin temporaire", "temporary path"},
			"inactif":     {"inactif depuis " + days + " jours", "inactive for " + days + " days"},
			"recycle":     {"poste recyclé, dernière utilisation il y a " + days + " jours", "recycled computer, last used " + days + " days ago"},
		}[reason]
		a := safety.Action{
			ID: "profiles.delete:" + p.SID, Kind: "profiles.delete", Category: "profils", Risk: cli.RiskMedium, Admin: true, Size: size,
			Title:  t(fmt.Sprintf("Supprimer le profil %s — %s", label, why[0]), fmt.Sprintf("Delete profile %s — %s", label, why[1])),
			Params: map[string]string{"sid": p.SID, "path": p.Path, "reason": reason, "account": p.Account},
			Steps: []safety.Step{
				{Kind: "reg-export", Target: `HKLM\` + profileList + `\` + p.SID},
				{Kind: "move", Target: p.Path, Detail: t("vers la corbeille Purge", "to the Purge recycle bin")},
				{Kind: "reg-delete", Target: `HKLM\` + profileList + `\` + p.SID},
			},
			Reversible: !c.Opts.NoTrash,
			Selected:   (reason == "inactif" || reason == "sid_inconnu") && selectedIn(c.Opts.Profile, ProfileStandard, ProfileRecycle) || reason == "recycle",
		}
		if c.Opts.NoTrash {
			a.Steps = []safety.Step{{Kind: "reg-export", Target: `HKLM\` + profileList + `\` + p.SID}, {Kind: "wmi", Target: "Win32_UserProfile.Delete " + p.SID}}
			a.Warnings = append(a.Warnings, t("Suppression définitive (sans corbeille)", "Permanent deletion (no recycle bin)"))
		}
		out = append(out, a)
	}
	// Dossiers sans clé ProfileList.
	entries, _ := os.ReadDir(c.Paths.UsersDir)
	for _, e := range entries {
		if !e.IsDir() || e.Type()&os.ModeSymlink != 0 {
			continue
		}
		name := e.Name()
		special := false
		for _, s := range append(append([]string{}, specialFolders...), c.Opts.Exclude...) {
			if strings.EqualFold(s, name) {
				special = true
			}
		}
		full := filepath.Join(c.Paths.UsersDir, name)
		if special || referenced[strings.ToLower(filepath.Clean(full))] || full == c.Paths.UserProfile {
			continue
		}
		size, _ := safety.DirSize(full)
		out = append(out, safety.Action{
			ID: "profiles.orphan_folder:" + name, Kind: "profiles.orphan_folder", Category: "profils", Risk: cli.RiskMedium, Reversible: true, Admin: true, Size: size,
			Title:    t("Dossier de profil sans clé ProfileList : "+full, "Profile folder without ProfileList key: "+full),
			Steps:    []safety.Step{{Kind: "move", Target: full, Detail: t("vers la corbeille Purge", "to the Purge recycle bin")}},
			Selected: selectedIn(c.Opts.Profile, ProfileStandard, ProfileRecycle), Params: map[string]string{"path": full},
		})
	}
	out = append(out, f.baluchonArchives(c)...)
	return out
}

func (profilesFamily) repairAction(main, bak Profile, label string) safety.Action {
	return safety.Action{
		ID: "profiles.repair_bak:" + main.SID, Kind: "profiles.repair_bak", Category: "profils", Risk: cli.RiskMedium, Reversible: true, Admin: true,
		Title: t(fmt.Sprintf("Réparer le profil %s (clés %s et %s.bak en double, profil temporaire probable)", label, main.SID, main.SID),
			fmt.Sprintf("Repair profile %s (duplicate %s and %s.bak keys, probable temporary profile)", label, main.SID, main.SID)),
		Steps: []safety.Step{
			{Kind: "reg-export", Target: main.SID + " + " + main.SID + ".bak"},
			{Kind: "reg-delete", Target: main.SID, Detail: t("clé défectueuse ("+main.Path+")", "faulty key ("+main.Path+")")},
			{Kind: "reg-rename", Target: main.SID + ".bak → " + main.SID, Detail: t("profil réel ("+bak.Path+"), State=0, RefCount=0", "real profile ("+bak.Path+"), State=0, RefCount=0")},
		},
		Warnings: []suite.Text{t("L'utilisateur doit être déconnecté ; redémarrer ensuite.", "The user must be logged off; restart afterwards.")},
		Reboot:   true, Params: map[string]string{"sid": main.SID},
	}
}

func (profilesFamily) renameBakAction(bak Profile, label string) safety.Action {
	return safety.Action{
		ID: "profiles.repair_bak:" + bak.SID, Kind: "profiles.repair_bak", Category: "profils", Risk: cli.RiskMedium, Reversible: true, Admin: true,
		Title:  t("Réparer le profil "+label+" (seule la clé .bak existe)", "Repair profile "+label+" (only the .bak key exists)"),
		Steps:  []safety.Step{{Kind: "reg-export", Target: bak.Key}, {Kind: "reg-rename", Target: bak.Key + " → " + bak.SID}},
		Reboot: true, Params: map[string]string{"sid": bak.SID},
	}
}

// baluchonArchives repère les archives Baluchon laissées sur le poste
// (proposées pour le profil « poste recyclé » : elles contiennent des
// données chiffrées de l'ancien utilisateur).
func (profilesFamily) baluchonArchives(c *Ctx) []safety.Action {
	var found []string
	var size int64
	roots := []string{c.Paths.SystemDrive + string(filepath.Separator)}
	users, _ := os.ReadDir(c.Paths.UsersDir)
	for _, u := range users {
		for _, sub := range []string{"Desktop", "Documents", "Downloads", "Bureau", "Téléchargements"} {
			roots = append(roots, filepath.Join(c.Paths.UsersDir, u.Name(), sub))
		}
	}
	for _, r := range roots {
		entries, err := os.ReadDir(r)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() && strings.Contains(strings.ToLower(e.Name()), ".baluchon") {
				p := filepath.Join(r, e.Name())
				if info, err := e.Info(); err == nil {
					size += info.Size()
				}
				found = append(found, p)
			}
		}
	}
	if len(found) == 0 {
		return nil
	}
	var steps []safety.Step
	for _, p := range found {
		steps = append(steps, safety.Step{Kind: "move", Target: p})
	}
	return []safety.Action{{
		ID: "profiles.baluchon_archives", Kind: "profiles.baluchon_archives", Category: "profils", Risk: cli.RiskLow, Reversible: true, Admin: true, Size: size,
		Title: t(fmt.Sprintf("%d archive(s) Baluchon restée(s) sur le poste", len(found)), fmt.Sprintf("%d Baluchon archive(s) left on the computer", len(found))),
		Steps: steps, Selected: c.Opts.Profile == ProfileRecycle, Params: map[string]string{"files": strings.Join(found, "|")},
	}}
}

func (f profilesFamily) Apply(c *Ctx, a safety.Action) (Applied, error) {
	sid := a.Params["sid"]
	switch a.Kind {
	case "profiles.delete":
		if c.Reg.Exists(winutil.HKU, sid) {
			return Applied{}, fmt.Errorf("profil chargé (utilisateur connecté) : ignoré")
		}
		keys := append([]safety.KeyRef{{Root: winutil.HKLM, Path: profileList + `\` + sid}}, guidKeys(c, sid)...)
		file, err := c.exportKeys("profil_"+sid, keys...)
		if err != nil {
			return Applied{}, err
		}
		if c.Opts.NoTrash {
			size, _ := safety.DirSize(a.Params["path"])
			if err := c.Sys.DeleteProfileWMI(sid); err != nil {
				c.record(a, a.Params["path"], safety.EntryFailed, "", nil, err)
				return Applied{}, err
			}
			c.record(a, a.Params["path"], safety.EntryDone, "Win32_UserProfile.Delete (export : "+filepath.Base(file)+")", nil, nil)
			return Applied{Freed: size}, nil
		}
		freed, err := c.trashPath(a, a.Params["path"], "profil "+a.Params["account"]+" "+sid, file)
		if err != nil {
			return Applied{}, err
		}
		for _, k := range keys {
			if err := c.Reg.DeleteTree(k.Root, k.Path); err != nil && err != winutil.ErrNotFound {
				c.record(a, k.String(), safety.EntryFailed, "", nil, err)
				return Applied{Freed: freed}, err
			}
		}
		return Applied{Freed: freed, Detail: "corbeille + clés exportées"}, nil
	case "profiles.orphan_key":
		return Applied{}, c.deleteKeys(a, "profil_orphelin_"+sid, safety.KeyRef{Root: winutil.HKLM, Path: profileList + `\` + a.Params["key"]})
	case "profiles.orphan_folder":
		freed, err := c.trashPath(a, a.Params["path"], "dossier de profil orphelin", "")
		return Applied{Freed: freed}, err
	case "profiles.baluchon_archives":
		var freed int64
		for _, p := range strings.Split(a.Params["files"], "|") {
			n, err := c.trashPath(a, p, "archive Baluchon", "")
			if err != nil {
				return Applied{Freed: freed}, err
			}
			freed += n
		}
		return Applied{Freed: freed}, nil
	case "profiles.repair_bak":
		return f.repair(c, a, sid)
	}
	return Applied{}, fmt.Errorf("action inconnue : %s", a.Kind)
}

// guidKeys renvoie les clés ProfileGuid qui pointent vers le SID.
func guidKeys(c *Ctx, sid string) []safety.KeyRef {
	var out []safety.KeyRef
	guids, _ := c.Reg.Subkeys(winutil.HKLM, profileGuid)
	for _, g := range guids {
		if s, _ := winutil.GetString(c.Reg, winutil.HKLM, profileGuid+`\`+g, "SidString"); strings.EqualFold(s, sid) {
			out = append(out, safety.KeyRef{Root: winutil.HKLM, Path: profileGuid + `\` + g})
		}
	}
	return out
}

// copyKey copie récursivement une clé (renommage de clé).
func copyKey(reg winutil.Registry, from, to string) error {
	if err := reg.CreateKey(winutil.HKLM, to); err != nil {
		return err
	}
	vals, err := reg.Values(winutil.HKLM, from)
	if err != nil {
		return err
	}
	for _, v := range vals {
		if err := reg.Set(winutil.HKLM, to, v); err != nil {
			return err
		}
	}
	subs, _ := reg.Subkeys(winutil.HKLM, from)
	for _, s := range subs {
		if err := copyKey(reg, from+`\`+s, to+`\`+s); err != nil {
			return err
		}
	}
	return nil
}

func (profilesFamily) repair(c *Ctx, a safety.Action, sid string) (Applied, error) {
	if c.Reg.Exists(winutil.HKU, sid) {
		return Applied{}, fmt.Errorf("profil chargé : déconnecter l'utilisateur avant la réparation")
	}
	main := profileList + `\` + sid
	bak := main + ".bak"
	if !c.Reg.Exists(winutil.HKLM, bak) {
		return Applied{}, fmt.Errorf("clé %s.bak absente", sid)
	}
	file, err := c.exportKeys("reparation_"+sid, safety.KeyRef{Root: winutil.HKLM, Path: main}, safety.KeyRef{Root: winutil.HKLM, Path: bak})
	if err != nil {
		return Applied{}, err
	}
	step := func(err error) (Applied, error) {
		c.record(a, `HKLM\`+main, safety.EntryFailed, "", nil, err)
		return Applied{}, err
	}
	if c.Reg.Exists(winutil.HKLM, main) {
		if err := c.Reg.DeleteTree(winutil.HKLM, main); err != nil {
			return step(err)
		}
	}
	if err := copyKey(c.Reg, bak, main); err != nil {
		return step(err)
	}
	if err := c.Reg.DeleteTree(winutil.HKLM, bak); err != nil {
		return step(err)
	}
	for _, v := range []string{"State", "RefCount"} {
		if err := c.Reg.Set(winutil.HKLM, main, winutil.DWORD(v, 0)); err != nil {
			return step(err)
		}
	}
	c.record(a, `HKLM\`+main, safety.EntryDone, "clé .bak restaurée (export : "+filepath.Base(file)+")",
		&safety.UndoInfo{Kind: "reg", Data: map[string]string{"file": file, "delete": `HKLM\` + main}}, nil)
	return Applied{Reboot: true}, nil
}

func (profilesFamily) Undo(c *Ctx, e safety.Entry) error { return safety.UndoCommon(e, c.Reg, c.Trash) }
