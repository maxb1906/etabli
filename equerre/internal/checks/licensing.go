package checks

import (
	"strconv"
	"strings"

	"github.com/maxb1906/etabli/equerre/internal/engine"
)

func licensing() []engine.Def {
	return []engine.Def{
		def("licences.windows", "licences", t("Windows activé, édition attendue", "Windows activated, expected edition"),
			[]engine.ParamDef{param("editions", "list", t("éditions acceptées (Professional, Enterprise…)", "accepted editions (Professional, Enterprise…)"), false)},
			func(c *C, p P) R {
				lic, err := c.Probe.WindowsLicense()
				if err != nil {
					return fail(err, "SoftwareLicensingProduct")
				}
				editions := p.Strings("editions")
				exp := "LicenseStatus=1"
				if len(editions) > 0 {
					exp += " ; " + list(editions)
				}
				act := lic.Name
				if lic.Status != 1 {
					return with(ko(exp, act+" (LicenseStatus="+strconv.Itoa(lic.Status)+")", t("Activer Windows : slmgr /ato (ou vérifier le serveur KMS / la licence numérique)", "Activate Windows: slmgr /ato (or check KMS server / digital licence)")), t(lic.Description, lic.Description))
				}
				if len(editions) > 0 {
					match := false
					for _, e := range editions {
						if strings.Contains(strings.ToLower(lic.Name), strings.ToLower(e)) {
							match = true
						}
					}
					if !match {
						return ko(exp, act, t("Changer d'édition (clé de mise à niveau ou activation par abonnement Enterprise)", "Change edition (upgrade key or Enterprise subscription activation)"))
					}
				}
				return with(ok(exp, act), t(lic.Description, lic.Description))
			}),
		def("licences.office", "licences", t("Microsoft 365 Apps / Office", "Microsoft 365 Apps / Office"),
			[]engine.ParamDef{
				param("requis", "bool", t("Office doit être installé (défaut : oui)", "Office must be installed (default: yes)"), false),
				param("canal", "string", t("canal attendu (Current, MonthlyEnterprise, SemiAnnual…)", "expected channel (Current, MonthlyEnterprise, SemiAnnual…)"), false),
				param("architecture", "choice", t("x64 ou x86", "x64 or x86"), false, "x64", "x86"),
				param("version_min", "string", t("version minimale", "minimum version"), false),
			},
			func(c *C, p P) R {
				o, err := c.Probe.Office()
				if err != nil {
					return fail(err, "ClickToRun")
				}
				if !o.Installed {
					if p.Bool("requis", true) {
						return ko("installé", "absent", t("Installer Microsoft 365 Apps (ODT setup.exe /configure)", "Install Microsoft 365 Apps (ODT setup.exe /configure)"))
					}
					return na(t("Office non installé et non requis", "Office not installed and not required"))
				}
				act := o.Version + " " + o.Platform + " " + o.Channel
				ev := t("licence : "+o.LicenseMode+" — "+o.Detail, "licence: "+o.LicenseMode+" — "+o.Detail)
				if ch := p.String("canal"); ch != "" && !strings.EqualFold(ch, o.Channel) {
					return with(ko("canal "+ch, act, t("Changer de canal (ODT ou stratégie UpdateChannel), puis lancer une mise à jour", "Change channel (ODT or UpdateChannel policy), then update")), ev)
				}
				if a := p.String("architecture"); a != "" && !strings.EqualFold(a, o.Platform) {
					return with(ko(a, act, t("Désinstaller puis réinstaller Office dans la bonne architecture", "Uninstall then reinstall Office with the right architecture")), ev)
				}
				if v := p.String("version_min"); v != "" && CompareVersions(o.Version, v) < 0 {
					return with(ko("≥ "+v, act, t("Mettre à jour Office (Fichier > Compte > Options de mise à jour)", "Update Office (File > Account > Update options)")), ev)
				}
				switch {
				case o.LicenseMode == "shared":
					return with(ok("activé", act), ev)
				case o.Activated == nil:
					return with(undet(t("état d'activation d'Office indéterminé ("+o.LicenseMode+") : vérifier Fichier > Compte", "Office activation state undetermined ("+o.LicenseMode+"): check File > Account")), ev)
				case !*o.Activated:
					return with(ko("activé", act+" non activé", t("Activer Office (connexion du compte Microsoft 365 ou ospp.vbs /act)", "Activate Office (Microsoft 365 sign-in or ospp.vbs /act)")), ev)
				}
				return with(ok("activé", act), ev)
			}),
	}
}
