package collect

import (
	"sort"
	"strings"

	"github.com/maxb1906/socle/v2/suite"
	"github.com/maxb1906/socle/v2/winutil"
)

// CollectLogon lit GPO, services, profils, applis au démarrage, lecteurs.
func CollectLogon(env *Env) Logon {
	l := Logon{Services: []ServiceFailure{}, Lecteurs: []NetDrive{}}
	l.GPO = collectGPO(env)
	l.Services = collectServices(env)
	l.Profil = collectProfile(env)
	l.Demarrage = collectStartup(env)
	l.Lecteurs = collectDrives(env)
	return l
}

// elapsedMs lit la durée d'un événement GPO : les noms de champs varient
// (et contiennent parfois la faute « Elasped » de Microsoft).
func elapsedMs(e winutil.Event) int64 {
	for k := range e.Data {
		lk := strings.ToLower(k)
		if !strings.Contains(lk, "elapsedtime") && !strings.Contains(lk, "elaspedtime") {
			continue
		}
		v := e.Int(k)
		if strings.HasSuffix(lk, "inseconds") {
			return v * 1000
		}
		return v
	}
	return 0
}

func collectGPO(env *Env) GPO {
	g := GPO{CSE: []Timed{}, Scripts: []Timed{}}
	evs := eventsSince(env, chGPO, nil, []int{8000, 8001, 5016, 5018}, env.Since(), suite.T3("Journal GroupPolicy illisible", "Logboek GroupPolicy onleesbaar", "GroupPolicy log unreadable"))
	if len(evs) == 0 {
		return g
	}
	g.Disponible = true
	// Les événements sont du plus récent au plus ancien : on garde le dernier
	// traitement de chaque type, puis les extensions de ce traitement.
	seenCSE := map[string]bool{}
	for _, e := range evs {
		switch e.ID {
		case 8000:
			if g.OrdinateurMs == 0 {
				g.OrdinateurMs = elapsedMs(e)
			}
		case 8001:
			if g.UtilisateurMs == 0 {
				g.UtilisateurMs = elapsedMs(e)
				g.Date = e.Time
			}
		case 5016:
			name := e.Data["CSEExtensionName"]
			if name == "" {
				name = e.Data["CSEExtensionId"]
			}
			if name == "" || seenCSE[name] {
				continue
			}
			seenCSE[name] = true
			g.CSE = append(g.CSE, Timed{Nom: name, TempsMs: elapsedMs(e), Erreur: e.Int("ErrorCode"), Date: e.Time})
		case 5018:
			if len(g.Scripts) < 10 {
				name := e.Data["ScriptType"]
				if name == "" {
					name = "Scripts"
				}
				g.Scripts = append(g.Scripts, Timed{Nom: name + " " + e.Time.Local().Format("02/01 15:04"), TempsMs: elapsedMs(e), Erreur: e.Int("ErrorCode"), Date: e.Time})
			}
		}
	}
	sort.Slice(g.CSE, func(i, j int) bool { return g.CSE[i].TempsMs > g.CSE[j].TempsMs })
	return g
}

func collectServices(env *Env) []ServiceFailure {
	evs := eventsSince(env, chSystem, []string{"Service Control Manager"}, []int{7000, 7009, 7011, 7022, 7023, 7031, 7034}, env.Since(), suite.T3("Journal Système illisible", "Systeemlogboek onleesbaar", "System log unreadable"))
	m := map[string]*ServiceFailure{}
	for _, e := range evs {
		name := e.Data["param1"]
		if name == "" {
			continue
		}
		s := m[name]
		if s == nil {
			s = &ServiceFailure{Nom: name}
			m[name] = s
		}
		s.Occurrences++
		if !containsInt(s.Evenements, e.ID) {
			s.Evenements = append(s.Evenements, e.ID)
		}
		if e.Time.After(s.Derniere) {
			s.Derniere = e.Time
		}
	}
	out := make([]ServiceFailure, 0, len(m))
	for _, s := range m {
		sort.Ints(s.Evenements)
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Occurrences > out[j].Occurrences })
	return out
}

func containsInt(s []int, v int) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func collectProfile(env *Env) Profile {
	var p Profile
	evs := eventsSince(env, chApp, []string{"Microsoft-Windows-User Profiles Service"}, []int{1511, 1515, 1530}, env.Since(), suite.T3("Journal Application illisible", "Toepassingslogboek onleesbaar", "Application log unreadable"))
	for _, e := range evs {
		switch e.ID {
		case 1511:
			p.Temporaire++
		case 1515:
			p.Sauvegarde++
		case 1530:
			p.FuitesRegistre++
		}
		if e.Time.After(p.Derniere) {
			p.Derniere = e.Time
		}
	}
	return p
}

type runKey struct {
	root     winutil.Root
	path     string
	label    string
	approved string // sous-clé StartupApproved
}

var runKeys = []runKey{
	{winutil.HKLM, `SOFTWARE\Microsoft\Windows\CurrentVersion\Run`, `HKLM\Run`, "Run"},
	{winutil.HKLM, `SOFTWARE\Microsoft\Windows\CurrentVersion\RunOnce`, `HKLM\RunOnce`, ""},
	{winutil.HKLM, `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Run`, `HKLM\Wow6432\Run`, "Run32"},
	{winutil.HKLM, `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\RunOnce`, `HKLM\Wow6432\RunOnce`, ""},
	{winutil.HKCU, `Software\Microsoft\Windows\CurrentVersion\Run`, `HKCU\Run`, "Run"},
	{winutil.HKCU, `Software\Microsoft\Windows\CurrentVersion\RunOnce`, `HKCU\RunOnce`, ""},
}

const approvedBase = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\`

// approved indique si une entrée est activée dans StartupApproved (premier
// octet pair = activé ; impair = désactivé dans le Gestionnaire des tâches).
func approved(reg winutil.Registry, root winutil.Root, sub, name string) bool {
	if sub == "" {
		return true
	}
	path := approvedBase + sub
	if root == winutil.HKLM {
		path = strings.Replace(path, "Software", "SOFTWARE", 1)
	}
	v, err := reg.Get(root, path, name)
	if err != nil || len(v.Bin) == 0 {
		return true
	}
	return v.Bin[0]%2 == 0
}

func collectStartup(env *Env) Startup {
	s := Startup{Entrees: []StartupEntry{}}
	for _, k := range runKeys {
		vals, err := env.Reg.Values(k.root, k.path)
		if err != nil {
			continue
		}
		for _, v := range vals {
			if v.Name == "" {
				continue
			}
			s.Entrees = append(s.Entrees, StartupEntry{Nom: v.Name, Commande: v.String(), Source: k.label, Actif: approved(env.Reg, k.root, k.approved, v.Name)})
		}
	}
	for _, f := range env.Sys.StartupFolders() {
		root, label := winutil.HKCU, "Démarrage (utilisateur)"
		if f.Common {
			root, label = winutil.HKLM, "Démarrage (tous)"
		}
		s.Entrees = append(s.Entrees, StartupEntry{Nom: f.Name, Commande: f.Target, Source: label, Actif: approved(env.Reg, root, "StartupFolder", f.Name)})
	}
	tasks, err := env.Sys.LogonTasks()
	if err != nil {
		env.Gap(gapReason(err, env.Admin), suite.T("Tâches planifiées non lues : "+err.Error(), "Scheduled tasks not read: "+err.Error()))
	}
	for _, t := range tasks {
		s.Entrees = append(s.Entrees, StartupEntry{Nom: t.Path, Commande: t.Command, Source: "Tâche à l'ouverture de session", Actif: t.Enabled})
	}
	for _, e := range s.Entrees {
		s.Total++
		if e.Actif {
			s.Actives++
		}
	}
	return s
}

// UNCHost extrait le serveur d'un chemin \\serveur\partage.
func UNCHost(p string) string {
	p = strings.TrimPrefix(p, `\\`)
	h, _, _ := strings.Cut(p, `\`)
	return h
}

func collectDrives(env *Env) []NetDrive {
	out := []NetDrive{}
	letters, err := env.Reg.Subkeys(winutil.HKCU, "Network")
	if err != nil {
		return out
	}
	for _, l := range letters {
		path, _ := winutil.GetString(env.Reg, winutil.HKCU, `Network\`+l, "RemotePath")
		if path == "" {
			continue
		}
		d := NetDrive{Nom: strings.ToUpper(l) + ":", Chemin: path}
		if h := UNCHost(path); h != "" {
			d.Joignable = env.Sys.Reachable(h)
		}
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Nom < out[j].Nom })
	return out
}
