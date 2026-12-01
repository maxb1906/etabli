package actions

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/maxb1906/socle/v2/cli"
	safety "github.com/maxb1906/socle/v2/safety/filet"
	"github.com/maxb1906/socle/v2/suite"
	"github.com/maxb1906/socle/v2/winutil"
	"gopkg.in/yaml.v3"
)

//go:embed vendors.yaml
var builtinVendors []byte

// Tool est l'outil officiel de suppression d'un éditeur.
type Tool struct {
	Nom      string   `yaml:"nom"`
	Fichiers []string `yaml:"fichiers"`
	URL      string   `yaml:"url"`
	Args     []string `yaml:"args"`
}

// Vendor est une signature de résidus.
type Vendor struct {
	ID          string   `yaml:"id"`
	Nom         string   `yaml:"nom"`
	Office      bool     `yaml:"office"`
	Motifs      []string `yaml:"motifs"`
	Services    []string `yaml:"services"`
	Pilotes     []string `yaml:"pilotes"`
	Minifiltres []string `yaml:"minifiltres"`
	WFP         []string `yaml:"wfp"`
	Dossiers    []string `yaml:"dossiers"`
	Cles        []string `yaml:"cles"`
	Taches      []string `yaml:"taches"`
	Outil       Tool     `yaml:"outil"`
}

// LoadVendors lit une base de signatures (vendors.yaml).
func LoadVendors(data []byte) ([]Vendor, error) {
	var v []Vendor
	if err := yaml.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	for i, x := range v {
		if x.ID == "" || x.Nom == "" {
			return nil, fmt.Errorf("signature %d : id et nom requis", i+1)
		}
	}
	return v, nil
}

// BuiltinVendors renvoie la base embarquée.
func BuiltinVendors() []Vendor {
	v, err := LoadVendors(builtinVendors)
	if err != nil {
		panic(err)
	}
	return v
}

const servicesKey = `SYSTEM\CurrentControlSet\Services`

// UninstallEntry est une entrée de programme installé.
type UninstallEntry struct {
	Key       safety.KeyRef
	Name      string
	Uninstall string
	Exe       string // exécutable de désinstallation (vide si MSI)
}

var uninstallKeys = []safety.KeyRef{
	{Root: winutil.HKLM, Path: `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`},
	{Root: winutil.HKLM, Path: `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`},
	{Root: winutil.HKCU, Path: `Software\Microsoft\Windows\CurrentVersion\Uninstall`},
}

// exePath extrait l'exécutable d'une ligne de commande.
func exePath(cmd string) string {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return ""
	}
	if strings.HasPrefix(cmd, `"`) {
		if i := strings.Index(cmd[1:], `"`); i >= 0 {
			return cmd[1 : i+1]
		}
	}
	low := strings.ToLower(cmd)
	if i := strings.Index(low, ".exe"); i >= 0 {
		return cmd[:i+4]
	}
	if f := strings.Fields(cmd); len(f) > 0 {
		return f[0]
	}
	return ""
}

func readUninstall(c *Ctx) []UninstallEntry {
	var out []UninstallEntry
	for _, k := range uninstallKeys {
		subs, err := c.Reg.Subkeys(k.Root, k.Path)
		if err != nil {
			continue
		}
		for _, s := range subs {
			kp := k.Path + `\` + s
			name, _ := winutil.GetString(c.Reg, k.Root, kp, "DisplayName")
			un, _ := winutil.GetString(c.Reg, k.Root, kp, "UninstallString")
			e := UninstallEntry{Key: safety.KeyRef{Root: k.Root, Path: kp}, Name: name, Uninstall: un}
			if !strings.Contains(strings.ToLower(un), "msiexec") {
				e.Exe = c.expandPath(exePath(un))
			}
			out = append(out, e)
		}
	}
	return out
}

// installed indique si l'entrée correspond à un produit réellement présent.
func (e UninstallEntry) installed() bool { return e.Exe == "" || exists(e.Exe) }

type residuesFamily struct{}

func (residuesFamily) ID() string { return "residues" }

// traces est le relevé d'un éditeur.
type traces struct {
	kernel     []string // pilotes, minifiltres, WFP : jamais supprimés à la main
	services   []string // services utilisateur restants
	folders    []string
	keys       []safety.KeyRef
	tasks      []string
	uninstall  []UninstallEntry
	scGhosts   []string // GUID SecurityCenter2
	scNames    []string
	installed  []string
	officeInst []string
}

func (c *Ctx) vendorTraces(v Vendor, unin []UninstallEntry, filters, wfp []string, tasks []string, sc map[string][2]string) traces {
	var tr traces
	for _, e := range unin {
		if e.Name == "" || !globAny(v.Motifs, e.Name) {
			continue
		}
		if e.installed() {
			tr.installed = append(tr.installed, e.Name)
		} else {
			tr.uninstall = append(tr.uninstall, e)
		}
	}
	svcs, _ := c.Reg.Subkeys(winutil.HKLM, servicesKey)
	for _, s := range svcs {
		typ, _ := winutil.GetInt(c.Reg, winutil.HKLM, servicesKey+`\`+s, "Type")
		kernel := typ == 1 || typ == 2
		switch {
		case globAny(v.Pilotes, s) || (kernel && globAny(v.Services, s)):
			tr.kernel = append(tr.kernel, "pilote "+s)
		case globAny(v.Services, s):
			tr.services = append(tr.services, s)
		}
	}
	for _, f := range filters {
		if globAny(v.Minifiltres, f) {
			tr.kernel = append(tr.kernel, "minifiltre "+f)
		}
	}
	for _, p := range wfp {
		if globAny(v.WFP, p) {
			tr.kernel = append(tr.kernel, "WFP "+p)
		}
	}
	for _, d := range v.Dossiers {
		if p := c.expandPath(d); exists(p) {
			tr.folders = append(tr.folders, p)
		}
	}
	for _, k := range v.Cles {
		if root, path, err := winutil.SplitKey(k); err == nil && c.Reg.Exists(root, path) {
			tr.keys = append(tr.keys, safety.KeyRef{Root: root, Path: path})
		}
	}
	for _, task := range tasks {
		if globAny(v.Taches, task) {
			tr.tasks = append(tr.tasks, task)
		}
	}
	for guid, np := range sc {
		if globAny(v.Motifs, np[0]) || globAny(v.WFP, np[0]) {
			if np[1] == "" || !exists(np[1]) {
				tr.scGhosts = append(tr.scGhosts, guid)
				tr.scNames = append(tr.scNames, np[0])
			}
		}
	}
	return tr
}

func (r residuesFamily) Plan(c *Ctx) []safety.Action {
	unin := readUninstall(c)
	filters, err := c.Sys.MiniFilters()
	if err != nil {
		c.Gap("not_admin", t("Minifiltres non énumérés : "+err.Error(), "Minifilters not enumerated: "+err.Error()))
	}
	wfp, err := c.Sys.WFPProviders()
	if err != nil {
		c.Gap("not_admin", t("Fournisseurs WFP non énumérés : "+err.Error(), "WFP providers not enumerated: "+err.Error()))
	}
	var taskPaths []string
	if ts, err := c.Sys.Tasks(); err == nil {
		for _, x := range ts {
			taskPaths = append(taskPaths, x.Path)
		}
	}
	sc := map[string][2]string{}
	if avs, err := c.Sys.SecurityCenterAV(); err == nil {
		for _, a := range avs {
			sc[a.GUID] = [2]string{a.Name, a.Path}
		}
	}
	var out []safety.Action
	for _, v := range c.Vendors {
		tr := c.vendorTraces(v, unin, filters, wfp, taskPaths, sc)
		if v.Office {
			out = append(out, r.officeActions(c, v, tr)...)
			continue
		}
		if len(tr.installed) > 0 {
			if len(tr.kernel)+len(tr.folders)+len(tr.uninstall) > 0 {
				c.Gap("skipped", t(v.Nom+" est encore installé ("+list(tr.installed)+") : le désinstaller d'abord, puis relancer l'analyse.",
					v.Nom+" is still installed ("+list(tr.installed)+"): uninstall it first, then analyse again."))
			}
			continue
		}
		if len(tr.kernel) > 0 {
			out = append(out, toolAction(c, v, tr.kernel))
		}
		if a, ok := cleanAction(c, v, tr); ok {
			out = append(out, a)
		}
	}
	return out
}

func list(s []string) string { return strings.Join(s, ", ") }

func toolAction(c *Ctx, v Vendor, kernel []string) safety.Action {
	toolPath := winutil.FindBeside(v.Outil.Fichiers...)
	a := safety.Action{
		ID: "residues.tool:" + v.ID, Kind: "residues.tool", Category: "residus", Risk: cli.RiskHigh, Admin: true, Reboot: true,
		Title:    t("Lancer l'outil officiel "+v.Outil.Nom+" ("+v.Nom+")", "Run the official tool "+v.Outil.Nom+" ("+v.Nom+")"),
		Steps:    []safety.Step{{Kind: "run", Target: toolPath, Detail: t("traces noyau : "+list(kernel), "kernel traces: "+list(kernel))}},
		Warnings: []suite.Text{t("Purge ne supprime jamais de pilote noyau à la main : seul l'outil de l'éditeur le fait proprement.", "Purge never removes kernel drivers by hand: only the vendor tool does it properly.")},
		Params:   map[string]string{"vendor": v.ID, "tool": toolPath, "args": strings.Join(v.Outil.Args, "\x1f")},
	}
	if toolPath == "" {
		a.Title = t("Outil officiel absent pour "+v.Nom+" : poser "+list(v.Outil.Fichiers)+" à côté de purge.exe ("+v.Outil.URL+")",
			"Official tool missing for "+v.Nom+": put "+list(v.Outil.Fichiers)+" next to purge.exe ("+v.Outil.URL+")")
		a.Params["missing"] = "1"
	}
	return a
}

func cleanAction(c *Ctx, v Vendor, tr traces) (safety.Action, bool) {
	var steps []safety.Step
	var size int64
	for _, f := range tr.folders {
		s, _ := safety.DirSize(f)
		size += s
		steps = append(steps, safety.Step{Kind: "move", Target: f})
	}
	for _, k := range tr.keys {
		steps = append(steps, safety.Step{Kind: "reg-delete", Target: k.String()})
	}
	for _, task := range tr.tasks {
		steps = append(steps, safety.Step{Kind: "task-delete", Target: task})
	}
	for _, e := range tr.uninstall {
		steps = append(steps, safety.Step{Kind: "reg-delete", Target: e.Key.String(), Detail: t("entrée de désinstallation orpheline : "+e.Name, "orphan uninstall entry: "+e.Name)})
	}
	for _, s := range tr.services {
		steps = append(steps, safety.Step{Kind: "service-delete", Target: s})
	}
	for i, g := range tr.scGhosts {
		steps = append(steps, safety.Step{Kind: "wmi-delete", Target: "SecurityCenter2 " + tr.scNames[i] + " " + g, Detail: t("entrée fantôme (irréversible)", "ghost entry (irreversible)")})
	}
	if len(steps) == 0 {
		return safety.Action{}, false
	}
	params := map[string]string{"vendor": v.ID, "folders": strings.Join(tr.folders, "|"), "tasks": strings.Join(tr.tasks, "|"), "services": strings.Join(tr.services, "|"), "sc": strings.Join(tr.scGhosts, "|")}
	var keys []string
	for _, k := range tr.keys {
		keys = append(keys, k.String())
	}
	for _, e := range tr.uninstall {
		keys = append(keys, e.Key.String())
	}
	params["keys"] = strings.Join(keys, "|")
	a := safety.Action{
		ID: "residues.clean:" + v.ID, Kind: "residues.clean", Category: "residus", Risk: cli.RiskMedium, Admin: true, Size: size,
		Reversible: len(tr.scGhosts) == 0,
		Title:      t("Nettoyer les restes non noyau de "+v.Nom, "Clean "+v.Nom+" non-kernel leftovers"),
		Steps:      steps, Params: params, Reboot: len(tr.services) > 0,
		Selected: len(tr.kernel) == 0 && selectedIn(c.Opts.Profile, ProfileStandard, ProfileRecycle),
	}
	if len(tr.kernel) > 0 {
		a.Warnings = append(a.Warnings, t("Des traces noyau subsistent : lancer d'abord l'outil officiel.", "Kernel traces remain: run the official tool first."))
	}
	return a, true
}

func (r residuesFamily) officeActions(c *Ctx, v Vendor, tr traces) []safety.Action {
	var out []safety.Action
	c2r := `SOFTWARE\Microsoft\Office\ClickToRun\Configuration`
	broken := c.Reg.Exists(winutil.HKLM, c2r) && !exists(filepath.Join(first(c.Paths.ProgramFiles, 0), "Common Files", "microsoft shared", "ClickToRun", "OfficeClickToRun.exe"))
	versions := map[string]bool{}
	for _, n := range tr.installed {
		versions[n] = true
	}
	if len(versions) >= 2 || broken || len(tr.uninstall) > 0 {
		why := fmt.Sprintf("%d installations détectées", len(versions))
		whyEN := fmt.Sprintf("%d installations detected", len(versions))
		if broken {
			why += ", Click-to-Run cassé"
			whyEN += ", broken Click-to-Run"
		}
		a := toolAction(c, v, []string{why})
		a.Steps[0].Detail = t(why+" : "+list(tr.installed), whyEN+": "+list(tr.installed))
		a.Warnings = []suite.Text{t("Désinstalle toutes les versions d'Office ; réinstaller ensuite la version voulue.", "Removes all Office versions; reinstall the wanted version afterwards.")}
		out = append(out, a)
	}
	licDir := filepath.Join(c.Paths.UserLocalApp, "Microsoft", "Office", "16.0", "Licensing")
	idKey := `Software\Microsoft\Office\16.0\Common\Identity`
	if exists(licDir) || c.Reg.Exists(winutil.HKCU, idKey) || ospp(c) != "" {
		out = append(out, safety.Action{
			ID: "residues.office_licenses", Kind: "residues.office_licenses", Category: "residus", Risk: cli.RiskMedium, Reversible: false,
			Title: t("Nettoyer les licences Office résiduelles et les caches d'identité", "Clean leftover Office licences and identity caches"),
			Steps: []safety.Step{
				{Kind: "run", Target: "cscript ospp.vbs /unpkey:<clé>", Detail: t("pour chaque clé listée par /dstatus (irréversible)", "for each key listed by /dstatus (irreversible)")},
				{Kind: "move", Target: licDir},
				{Kind: "reg-delete", Target: `HKCU\` + idKey},
			},
			Warnings: []suite.Text{t("L'utilisateur devra se reconnecter à Microsoft 365.", "The user will have to sign in to Microsoft 365 again.")},
			Params:   map[string]string{"licdir": licDir, "idkey": idKey},
		})
	}
	return out
}

func ospp(c *Ctx) string {
	for _, pf := range c.Paths.ProgramFiles {
		p := filepath.Join(pf, "Microsoft Office", "Office16", "OSPP.VBS")
		if exists(p) {
			return p
		}
	}
	return ""
}

func (r residuesFamily) Apply(c *Ctx, a safety.Action) (Applied, error) {
	switch a.Kind {
	case "residues.tool":
		if a.Params["missing"] == "1" || a.Params["tool"] == "" {
			return Applied{}, fmt.Errorf("outil officiel absent : le poser à côté de purge.exe")
		}
		var args []string
		if a.Params["args"] != "" {
			args = strings.Split(a.Params["args"], "\x1f")
		}
		out, err := c.Sys.Run(c, 2*time.Hour, a.Params["tool"], args...)
		detail := fmt.Sprintf("code %d", out.Code)
		c.record(a, a.Params["tool"], safety.EntryDone, detail, nil, err)
		if err != nil {
			return Applied{}, err
		}
		return Applied{Reboot: true, Detail: detail}, nil
	case "residues.clean":
		return r.clean(c, a)
	case "residues.office_licenses":
		var app Applied
		if script := ospp(c); script != "" {
			out, err := c.Sys.Run(c, 2*time.Minute, filepath.Join(c.Paths.Windows, "System32", "cscript.exe"), "//nologo", script, "/dstatus")
			if err == nil {
				for _, k := range ParseOSPPKeys(string(out.Stdout)) {
					o, err := c.Sys.Run(c, 2*time.Minute, filepath.Join(c.Paths.Windows, "System32", "cscript.exe"), "//nologo", script, "/unpkey:"+k)
					c.record(a, "ospp /unpkey:"+k, safety.EntryDone, fmt.Sprintf("code %d", o.Code), nil, err)
				}
			}
		}
		if exists(a.Params["licdir"]) {
			n, err := c.trashPath(a, a.Params["licdir"], "licences Office", "")
			if err != nil {
				return app, err
			}
			app.Freed += n
		}
		return app, c.deleteKeys(a, "office_identity", safety.KeyRef{Root: winutil.HKCU, Path: a.Params["idkey"]})
	}
	return Applied{}, fmt.Errorf("action inconnue : %s", a.Kind)
}

// ParseOSPPKeys lit « Last 5 characters of installed product key: XXXXX ».
func ParseOSPPKeys(out string) []string {
	var keys []string
	for _, l := range strings.Split(out, "\n") {
		if i := strings.Index(l, "Last 5 characters of installed product key:"); i >= 0 {
			if k := strings.TrimSpace(l[i+len("Last 5 characters of installed product key:"):]); len(k) == 5 {
				keys = append(keys, k)
			}
		}
	}
	return keys
}

func split(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "|")
}

func (residuesFamily) clean(c *Ctx, a safety.Action) (Applied, error) {
	var app Applied
	var errs []string
	for _, task := range split(a.Params["tasks"]) {
		if err := deleteTask(c, a, task); err != nil {
			errs = append(errs, err.Error())
		}
	}
	for _, s := range split(a.Params["services"]) {
		c.Sys.StopService(c, s)
		file, err := c.exportKeys("service_"+s, safety.KeyRef{Root: winutil.HKLM, Path: servicesKey + `\` + s})
		if err == nil {
			err = c.Sys.DeleteService(s)
		}
		var undo *safety.UndoInfo
		if file != "" {
			undo = &safety.UndoInfo{Kind: "reg", Data: map[string]string{"file": file}}
		}
		c.record(a, "service "+s, safety.EntryDone, "service supprimé (effectif au redémarrage)", undo, err)
		if err != nil {
			errs = append(errs, err.Error())
		} else {
			app.Reboot = true
		}
	}
	for _, f := range split(a.Params["folders"]) {
		n, err := c.trashPath(a, f, "résidu "+a.Params["vendor"], "")
		app.Freed += n
		if err != nil {
			errs = append(errs, err.Error())
		}
	}
	for _, k := range split(a.Params["keys"]) {
		root, path, err := winutil.SplitKey(k)
		if err == nil {
			err = c.deleteKeys(a, a.Params["vendor"], safety.KeyRef{Root: root, Path: path})
		}
		if err != nil {
			errs = append(errs, err.Error())
		}
	}
	for _, g := range split(a.Params["sc"]) {
		err := c.Sys.DeleteSecurityCenterAV(g)
		c.record(a, "SecurityCenter2 "+g, safety.EntryDone, "entrée fantôme supprimée", nil, err)
		if err != nil {
			errs = append(errs, err.Error())
		}
	}
	if len(errs) > 0 {
		return app, fmt.Errorf("%d opération(s) en échec : %s", len(errs), strings.Join(errs, " ; "))
	}
	return app, nil
}

// deleteTask exporte le XML d'une tâche dans artefacts puis la supprime.
func deleteTask(c *Ctx, a safety.Action, path string) error {
	xml, err := c.Sys.TaskXML(path)
	if err != nil {
		c.record(a, "tâche "+path, safety.EntryFailed, "", nil, err)
		return err
	}
	file := filepath.Join(filepath.Dir(c.RegDir), "taches", strings.Trim(unsafeName.ReplaceAllString(path, "_"), "_")+".xml")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(file, []byte(xml), 0o600); err != nil {
		return err
	}
	if err := c.Sys.DeleteTask(path); err != nil {
		c.record(a, "tâche "+path, safety.EntryFailed, "", nil, err)
		return err
	}
	c.record(a, "tâche "+path, safety.EntryDone, "tâche supprimée (XML : "+filepath.Base(file)+")", &safety.UndoInfo{Kind: "task", Data: map[string]string{"path": path, "xml": file}}, nil)
	return nil
}

// undoTask réenregistre une tâche à partir de son XML.
func undoTask(c *Ctx, e safety.Entry) error {
	b, err := os.ReadFile(e.Undo.Data["xml"])
	if err != nil {
		return err
	}
	return c.Sys.RegisterTask(e.Undo.Data["path"], string(b))
}

func (residuesFamily) Undo(c *Ctx, e safety.Entry) error {
	if e.Undo != nil && e.Undo.Kind == "task" {
		return undoTask(c, e)
	}
	return safety.UndoCommon(e, c.Reg, c.Trash)
}
