package checks

import (
	"regexp"
	"strings"

	"github.com/maxb1906/etabli/equerre/internal/engine"
)

// JoinState renvoie ad, entra, hybride ou workgroup.
func JoinState(domainJoined, entraJoined bool) string {
	switch {
	case domainJoined && entraJoined:
		return "hybride"
	case domainJoined:
		return "ad"
	case entraJoined:
		return "entra"
	}
	return "workgroup"
}

func identity() []engine.Def {
	return []engine.Def{
		def("identite.hostname", "identite", t("Nom d'hôte conforme", "Compliant host name"),
			[]engine.ParamDef{param("regex", "string", t("expression régulière (ou regle.regex)", "regular expression (or regle.regex)"), false)},
			func(c *C, p P) R {
				pat := p.String("regex")
				if pat == "" {
					pat = p.String("regle.regex")
				}
				if pat == "" {
					return missing("regex")
				}
				re, err := regexp.Compile(pat)
				if err != nil {
					return fail(err, "regex")
				}
				h := c.Probe.Hostname()
				if re.MatchString(h) {
					return ok(pat, h)
				}
				return ko(pat, h, t("Renommer le poste : Rename-Computer -NewName <nom> -Restart", "Rename the computer: Rename-Computer -NewName <name> -Restart"))
			}),
		def("identite.jonction", "identite", t("Type de jonction", "Join type"),
			[]engine.ParamDef{param("attendu", "choice", t("ad, entra, hybride ou workgroup", "ad, entra, hybride or workgroup"), true, "ad", "entra", "hybride", "workgroup")},
			func(c *C, p P) R {
				want := strings.ToLower(p.String("attendu"))
				if want == "" {
					return missing("attendu")
				}
				d, err := c.Probe.DSReg()
				if err != nil {
					return fail(err, "dsregcmd /status")
				}
				got := JoinState(d.DomainJoined, d.AzureAdJoined)
				ev := t("DomainJoined="+yes(d.DomainJoined)+", AzureAdJoined="+yes(d.AzureAdJoined)+", domaine "+d.DomainName+", locataire "+d.TenantName,
					"DomainJoined="+yes(d.DomainJoined)+", AzureAdJoined="+yes(d.AzureAdJoined)+", domain "+d.DomainName+", tenant "+d.TenantName)
				if got == want {
					return with(ok(want, got), ev)
				}
				return with(ko(want, got, t("Joindre le poste selon le cahier des charges (Add-Computer, Autopilot ou dsregcmd /join pour l'hybride)", "Join the computer as specified (Add-Computer, Autopilot or dsregcmd /join for hybrid)")), ev)
			}),
		def("identite.ou", "identite", t("Unité d'organisation AD", "AD organizational unit"),
			[]engine.ParamDef{param("attendu", "string", t("DN attendu en fin du DN du poste (ex. OU=Postes,DC=acme,DC=local)", "expected DN suffix (e.g. OU=Computers,DC=acme,DC=local)"), true)},
			func(c *C, p P) R {
				want := p.String("attendu")
				if want == "" {
					return missing("attendu")
				}
				dn, err := c.Probe.ComputerDN()
				if err != nil {
					return fail(err, "GetComputerObjectName")
				}
				if strings.HasSuffix(strings.ToLower(dn), strings.ToLower(want)) {
					return ok(want, dn)
				}
				return ko(want, dn, t("Déplacer l'objet ordinateur dans l'OU attendue (Utilisateurs et ordinateurs AD), puis gpupdate /force", "Move the computer object to the expected OU (AD Users and Computers), then gpupdate /force"))
			}),
		def("identite.mdm", "identite", t("Inscription MDM (Intune)", "MDM enrolment (Intune)"),
			[]engine.ParamDef{param("attendu", "bool", t("inscription attendue (défaut : oui)", "enrolment expected (default: yes)"), false)},
			func(c *C, p P) R {
				want := p.Bool("attendu", true)
				enr, err := c.Probe.Enrollments()
				if err != nil {
					return fail(err, "Enrollments")
				}
				mdm := false
				var upns []string
				for _, e := range enr {
					if strings.EqualFold(e.Provider, "MS DM Server") {
						mdm = true
						upns = append(upns, e.UPN)
					}
				}
				d, _ := c.Probe.DSReg()
				act := yes(mdm)
				if d.MDMUrl != "" {
					act += " (" + d.MDMUrl + ")"
				}
				if mdm == want {
					return with(ok(yes(want), act), t("UPN : "+list(upns), "UPN: "+list(upns)))
				}
				return ko(yes(want), act, t("Inscrire le poste dans Intune (Paramètres > Comptes > Accès Professionnel ou Scolaire) ou vérifier la stratégie d'inscription automatique", "Enrol the device in Intune (Settings > Accounts > Access work or school) or check the auto-enrolment policy"))
			}),
		def("identite.canal_securise", "identite", t("Canal sécurisé avec le domaine", "Secure channel with the domain"), nil,
			func(c *C, p P) R {
				d, err := c.Probe.DSReg()
				if err == nil && !d.DomainJoined {
					return na(t("poste hors domaine AD", "computer not AD joined"))
				}
				good, detail, err := c.Probe.SecureChannel(c)
				if err != nil {
					return fail(err, "nltest /sc_query")
				}
				if good {
					return with(ok("NERR_Success", "NERR_Success"), t(detail, detail))
				}
				return with(ko("NERR_Success", detail, t("Réparer : Test-ComputerSecureChannel -Repair -Credential <admin du domaine>", "Repair: Test-ComputerSecureChannel -Repair -Credential <domain admin>")), t(detail, detail))
			}),
	}
}

func yes(b bool) string {
	if b {
		return "oui"
	}
	return "non"
}
