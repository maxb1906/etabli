package checks

import (
	"sort"
	"strconv"
	"strings"

	"github.com/maxb1906/etabli/equerre/internal/engine"
	"github.com/maxb1906/etabli/equerre/internal/probe"
)

// AgentDef est une définition d'agent de la bibliothèque fournie d'office.
type AgentDef struct {
	Nom      string
	Services []string
	Paquets  []string // motifs de nom dans les programmes installés
}

// Agents est la bibliothèque d'agents courants (noms de services publiés
// par les éditeurs ; à compléter dans le profil si une version diffère).
var Agents = map[string]AgentDef{
	"defender":       {Nom: "Microsoft Defender Antivirus", Services: []string{"WinDefend"}},
	"defender-atp":   {Nom: "Microsoft Defender for Endpoint", Services: []string{"Sense"}},
	"intune-ime":     {Nom: "Microsoft Intune Management Extension", Services: []string{"IntuneManagementExtension"}, Paquets: []string{"Microsoft Intune Management Extension*"}},
	"sentinelone":    {Nom: "SentinelOne", Services: []string{"SentinelAgent"}, Paquets: []string{"Sentinel Agent*"}},
	"crowdstrike":    {Nom: "CrowdStrike Falcon", Services: []string{"CSFalconService"}, Paquets: []string{"CrowdStrike Windows Sensor*"}},
	"nable-ncentral": {Nom: "N-able N-central", Services: []string{"Windows Agent Service"}, Paquets: []string{"Windows Agent*"}},
	"nable-nsight":   {Nom: "N-able N-sight RMM", Services: []string{"Advanced Monitoring Agent"}, Paquets: []string{"Advanced Monitoring Agent*"}},
	"ninjaone":       {Nom: "NinjaOne", Services: []string{"NinjaRMMAgent"}, Paquets: []string{"NinjaRMMAgent*"}},
	"datto-rmm":      {Nom: "Datto RMM", Services: []string{"CagService"}, Paquets: []string{"Datto RMM*"}},
	"forticlient":    {Nom: "FortiClient", Services: []string{"FA_Scheduler"}, Paquets: []string{"FortiClient*"}},
	"sophos":         {Nom: "Sophos Endpoint", Services: []string{"Sophos Endpoint Defense Service", "SAVService"}, Paquets: []string{"Sophos Endpoint Agent*"}},
	"eset":           {Nom: "ESET Endpoint", Services: []string{"ekrn"}, Paquets: []string{"ESET*"}},
	"glpi-agent":     {Nom: "GLPI Agent", Services: []string{"glpi-agent"}, Paquets: []string{"GLPI Agent*"}},
	"ocs-agent":      {Nom: "OCS Inventory Agent", Services: []string{"OCS Inventory Service"}, Paquets: []string{"OCS Inventory NG Agent*"}},
}

func findService(svcs []probe.Service, name string) (probe.Service, bool) {
	for _, s := range svcs {
		if strings.EqualFold(s.Name, name) || strings.EqualFold(s.Display, name) {
			return s, true
		}
	}
	return probe.Service{}, false
}

func agents() []engine.Def {
	return []engine.Def{
		def("agents.service", "agents", t("Agent obligatoire présent et actif", "Mandatory agent present and running"),
			[]engine.ParamDef{
				param("agent", "choice", t("définition de la bibliothèque (defender, sentinelone, crowdstrike, nable-nsight…)", "library definition (defender, sentinelone, crowdstrike, nable-nsight…)"), false, agentIDs()...),
				param("service", "string", t("nom du service", "service name"), false),
				param("chemin", "string", t("fichier de l'agent (version lue dessus)", "agent file (version read from it)"), false),
				param("paquet", "string", t("motif du nom dans les programmes installés", "installed program name pattern"), false),
				param("version_min", "string", t("version minimale", "minimum version"), false),
			},
			func(c *C, p P) R {
				services := p.Strings("service")
				packages := p.Strings("paquet")
				if a, okA := Agents[p.String("agent")]; okA {
					services = append(services, a.Services...)
					packages = append(packages, a.Paquets...)
				}
				if len(services) == 0 && len(packages) == 0 && p.String("chemin") == "" {
					return missing("agent | service | paquet | chemin")
				}
				minV := p.String("version_min")
				exp := "présent, démarré"
				if minV != "" {
					exp += ", ≥ " + minV
				}
				version := ""
				if len(services) > 0 {
					svcs, err := c.Probe.Services()
					if err != nil {
						return fail(err, "services")
					}
					var found *probe.Service
					for _, n := range services {
						if s, okS := findService(svcs, n); okS {
							found = &s
							break
						}
					}
					if found == nil {
						return ko(exp, "service absent ("+list(services)+")", t("Installer l'agent (package de déploiement de l'éditeur)", "Install the agent (vendor deployment package)"))
					}
					if found.State != "running" {
						return ko(exp, found.Name+" : "+found.State, t("Démarrer le service : Start-Service '"+found.Name+"' et le passer en démarrage automatique", "Start the service: Start-Service '"+found.Name+"' and set it to automatic"))
					}
					version = exeVersion(c, found.Path)
				}
				if path := p.String("chemin"); path != "" {
					if !c.Probe.FileExists(path) {
						return ko(exp, "fichier absent : "+path, t("Réinstaller l'agent", "Reinstall the agent"))
					}
					if v, okV := c.Probe.FileVersion(path); okV {
						version = v
					}
				}
				if len(packages) > 0 && (version == "" || len(services) == 0) {
					apps, err := c.Probe.Apps()
					if err != nil {
						return fail(err, "programmes installés")
					}
					var hit *probe.App
					for _, a := range apps {
						for _, pat := range packages {
							if Glob(pat, a.Name) {
								aa := a
								hit = &aa
							}
						}
					}
					if hit == nil && len(services) == 0 {
						return ko(exp, "absent ("+list(packages)+")", t("Installer l'agent", "Install the agent"))
					}
					if hit != nil && version == "" {
						version = hit.Version
					}
				}
				if minV != "" {
					if version == "" {
						return undet(t("version de l'agent illisible", "agent version unreadable"))
					}
					if CompareVersions(version, minV) < 0 {
						return ko(exp, "version "+version, t("Mettre à jour l'agent", "Update the agent"))
					}
				}
				return ok(exp, "OK "+version)
			}),
		def("agents.antivirus", "agents", t("Antivirus actif et à jour", "Antivirus active and up to date"),
			[]engine.ParamDef{param("age_max_jours", "int", t("âge maximal des signatures Defender (jours, défaut 3)", "maximum Defender signature age (days, default 3)"), false)},
			func(c *C, p P) R {
				maxAge := p.Int("age_max_jours", 3)
				if c.Probe.IsServer() {
					d, err := c.Probe.Defender()
					if err != nil || !d.Available {
						return na(t("SecurityCenter2 absent sur Windows Server et Defender non disponible", "SecurityCenter2 missing on Windows Server and Defender unavailable"))
					}
					return defenderResult(d, maxAge)
				}
				avs, err := c.Probe.AntiVirus()
				if err != nil {
					return fail(err, "SecurityCenter2")
				}
				var actives []string
				for _, a := range avs {
					if a.Enabled {
						if !a.UpToDate {
							return ko("actif, à jour", a.Name+" : signatures périmées", t("Mettre à jour les signatures de "+a.Name, "Update "+a.Name+" signatures"))
						}
						actives = append(actives, a.Name)
					}
				}
				if len(actives) == 0 {
					var names []string
					for _, a := range avs {
						names = append(names, a.Name)
					}
					return ko("un antivirus actif", "aucun actif ("+list(names)+")", t("Activer la protection en temps réel ou installer l'antivirus de l'entreprise", "Enable real-time protection or install the company antivirus"))
				}
				if d, err := c.Probe.Defender(); err == nil && d.Available && d.AntivirusEnabled {
					r := defenderResult(d, maxAge)
					if r.Outcome != engine.OK {
						return r
					}
				}
				return ok("actif, à jour", list(actives))
			}),
	}
}

func defenderResult(d probe.Defender, maxAge int) R {
	exp := "Defender actif, signatures ≤ " + strconv.Itoa(maxAge) + " j"
	act := "actif=" + yes(d.AntivirusEnabled) + ", temps réel=" + yes(d.RealTimeProtection) + ", signatures " + strconv.Itoa(d.SignatureAgeDays) + " j"
	if !d.AntivirusEnabled || !d.RealTimeProtection {
		return ko(exp, act, t("Activer Defender (Sécurité Windows) ou vérifier la stratégie qui le désactive", "Enable Defender (Windows Security) or check the policy disabling it"))
	}
	if d.SignatureAgeDays > maxAge {
		return ko(exp, act, t("Update-MpSignature", "Update-MpSignature"))
	}
	return ok(exp, act)
}

// exeVersion lit la version de l'exécutable d'un service (ImagePath).
func exeVersion(c *C, imagePath string) string {
	p := strings.TrimSpace(imagePath)
	if strings.HasPrefix(p, `"`) {
		if i := strings.Index(p[1:], `"`); i >= 0 {
			p = p[1 : i+1]
		}
	} else if i := strings.Index(strings.ToLower(p), ".exe"); i >= 0 {
		p = p[:i+4]
	}
	v, _ := c.Probe.FileVersion(p)
	return v
}

func agentIDs() []string {
	var out []string
	for k := range Agents {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
