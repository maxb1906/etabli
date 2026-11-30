package checks

import (
	"fmt"
	"strings"
	"time"

	"github.com/maxb1906/etabli/equerre/internal/engine"
)

func network() []engine.Def {
	return []engine.Def{
		def("reseau.dns", "reseau", t("Résolution DNS interne", "Internal DNS resolution"),
			[]engine.ParamDef{
				param("noms", "list", t("noms à résoudre", "names to resolve"), false),
				param("srv", "bool", t("résoudre aussi _ldap._tcp.dc._msdcs.<domaine> (défaut : oui si joint)", "also resolve _ldap._tcp.dc._msdcs.<domain> (default: yes if joined)"), false),
			},
			func(c *C, p P) R {
				var bad, good []string
				for _, n := range p.Strings("noms") {
					if addrs, err := c.Probe.Resolve(c, n); err != nil || len(addrs) == 0 {
						bad = append(bad, n)
					} else {
						good = append(good, n+"="+addrs[0])
					}
				}
				if p.Bool("srv", true) {
					if d, err := c.Probe.DSReg(); err == nil && d.DomainJoined && d.DomainName != "" {
						srv := "_ldap._tcp.dc._msdcs." + d.DomainName
						if targets, err := c.Probe.ResolveSRV(c, srv); err != nil || len(targets) == 0 {
							bad = append(bad, srv)
						} else {
							good = append(good, srv+"="+targets[0])
						}
					}
				}
				if len(bad) == 0 && len(good) == 0 {
					return na(t("aucun nom à résoudre (poste hors domaine et liste vide)", "nothing to resolve (not joined and empty list)"))
				}
				if len(bad) > 0 {
					return with(ko("résolus", "échec : "+list(bad), t("Vérifier les serveurs DNS de la carte (ipconfig /all), le suffixe DNS et la connexion VPN", "Check the adapter DNS servers (ipconfig /all), DNS suffix and VPN connection")), t(list(good), list(good)))
				}
				return with(ok("résolus", fmt.Sprintf("%d nom(s)", len(good))), t(list(good), list(good)))
			}),
		def("reseau.dc", "reseau", t("Contrôleur de domaine joignable", "Domain controller reachable"), nil,
			func(c *C, p P) R {
				d, err := c.Probe.DSReg()
				if err == nil && !d.DomainJoined {
					return na(t("poste hors domaine AD", "computer not AD joined"))
				}
				dc, err := c.Probe.DomainController(d.DomainName)
				if err != nil {
					return ko("DC trouvé", err.Error(), t("Vérifier le réseau / VPN et le DNS ; nltest /dsgetdc:<domaine>", "Check network / VPN and DNS; nltest /dsgetdc:<domain>"))
				}
				return ok("DC trouvé", dc)
			}),
		def("reseau.heure", "reseau", t("Synchronisation de l'heure", "Time synchronisation"),
			[]engine.ParamDef{
				param("ecart_max_s", "int", t("écart maximal en secondes (défaut 300, limite Kerberos)", "maximum offset in seconds (default 300, Kerberos limit)"), false),
				param("serveur", "string", t("serveur de référence (défaut : contrôleur de domaine)", "reference server (default: domain controller)"), false),
			},
			func(c *C, p P) R {
				max := time.Duration(p.Int("ecart_max_s", 300)) * time.Second
				srv := p.String("serveur")
				if srv == "" {
					d, err := c.Probe.DSReg()
					if err != nil || !d.DomainJoined {
						return na(t("aucun serveur de référence (poste hors domaine, paramètre « serveur » absent)", "no reference server (not domain joined, no \"serveur\" parameter)"))
					}
					dc, err := c.Probe.DomainController(d.DomainName)
					if err != nil {
						return fail(err, "DsGetDcName")
					}
					srv = dc
				}
				off, err := c.Probe.TimeOffset(c, srv)
				if err != nil {
					return fail(err, "w32tm /stripchart")
				}
				exp := fmt.Sprintf("|écart| ≤ %s", max)
				act := fmt.Sprintf("%s (%s)", off.Round(time.Millisecond), srv)
				if off > max || -off > max {
					return ko(exp, act, t("w32tm /resync /force ; vérifier la source de temps (w32tm /query /source)", "w32tm /resync /force; check the time source (w32tm /query /source)"))
				}
				return ok(exp, act)
			}),
		def("reseau.proxy", "reseau", t("Proxy / PAC conformes", "Proxy / PAC compliant"),
			[]engine.ParamDef{
				param("mode", "choice", t("aucun, serveur, pac ou auto", "aucun, serveur, pac or auto"), true, "aucun", "serveur", "pac", "auto"),
				param("valeur", "string", t("serveur (hôte:port) ou URL du PAC attendu", "expected server (host:port) or PAC URL"), false),
				param("portee", "choice", t("utilisateur, winhttp ou les_deux (défaut : utilisateur)", "utilisateur, winhttp or les_deux (default: utilisateur)"), false, "utilisateur", "winhttp", "les_deux"),
			},
			func(c *C, p P) R {
				mode := strings.ToLower(p.String("mode"))
				if mode == "" {
					return missing("mode")
				}
				want := p.String("valeur")
				scope := p.String("portee")
				if scope == "" {
					scope = "utilisateur"
				}
				var probs, seen []string
				if scope == "utilisateur" || scope == "les_deux" {
					u, err := c.Probe.ProxyUser()
					if err != nil {
						return fail(err, "Internet Settings")
					}
					seen = append(seen, fmt.Sprintf("utilisateur : serveur=%q pac=%q auto=%v", u.Server, u.AutoConfig, u.AutoDetect))
					switch mode {
					case "aucun":
						if !u.Direct {
							probs = append(probs, "proxy utilisateur défini")
						}
					case "serveur":
						if !strings.EqualFold(u.Server, want) {
							probs = append(probs, "serveur utilisateur "+u.Server)
						}
					case "pac":
						if !strings.EqualFold(u.AutoConfig, want) {
							probs = append(probs, "PAC utilisateur "+u.AutoConfig)
						}
					case "auto":
						if !u.AutoDetect {
							probs = append(probs, "détection automatique désactivée")
						}
					}
				}
				if scope == "winhttp" || scope == "les_deux" {
					w, err := c.Probe.ProxyWinHTTP()
					if err != nil {
						return fail(err, "WinHttpSettings")
					}
					seen = append(seen, fmt.Sprintf("winhttp : serveur=%q", w.Server))
					if mode == "aucun" && !w.Direct {
						probs = append(probs, "proxy WinHTTP défini")
					}
					if mode == "serveur" && !strings.EqualFold(w.Server, want) {
						probs = append(probs, "serveur WinHTTP "+w.Server)
					}
				}
				exp := mode + " " + want
				ev := t(strings.Join(seen, " ; "), strings.Join(seen, "; "))
				if len(probs) > 0 {
					return with(ko(exp, list(probs), t("Corriger la stratégie de proxy (GPO/Intune) ; WinHTTP : netsh winhttp set proxy / reset proxy", "Fix the proxy policy (GPO/Intune); WinHTTP: netsh winhttp set proxy / reset proxy")), ev)
				}
				return with(ok(exp, "conforme"), ev)
			}),
	}
}
