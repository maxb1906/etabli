package checks

import (
	"fmt"
	"strings"

	"github.com/maxb1906/etabli/equerre/internal/engine"
)

func security() []engine.Def {
	return []engine.Def{
		def("securite.bitlocker", "securite", t("BitLocker actif, clé sauvegardée", "BitLocker on, key backed up"),
			[]engine.ParamDef{
				param("lecteur", "string", t("lecteur (défaut C:)", "drive (default C:)"), false),
				param("sauvegarde", "choice", t("sauvegarde de la clé exigée : ad, entra, ad_ou_entra", "required key backup: ad, entra, ad_ou_entra"), false, "ad", "entra", "ad_ou_entra"),
			},
			func(c *C, p P) R {
				drive := p.String("lecteur")
				if drive == "" {
					drive = "C:"
				}
				b, err := c.Probe.BitLocker(drive)
				if err != nil {
					return fail(err, "Win32_EncryptableVolume")
				}
				if !b.Present || b.Protection != 1 {
					return ko("protection active", fmt.Sprintf("ProtectionStatus=%d", b.Protection), t("Activer BitLocker : Enable-BitLocker -MountPoint "+drive+" -TpmProtector, puis sauvegarder la clé", "Enable BitLocker: Enable-BitLocker -MountPoint "+drive+" -TpmProtector, then back up the key"))
				}
				want := p.String("sauvegarde")
				if want == "" {
					return ok("protection active", "active")
				}
				has := map[string]bool{}
				for _, k := range b.Backups {
					has[k] = true
				}
				good := (want == "ad" && has["ad"]) || (want == "entra" && has["entra"]) || (want == "ad_ou_entra" && (has["ad"] || has["entra"]))
				exp := "active, clé sauvegardée (" + want + ")"
				if !good {
					return with(undet(t("sauvegarde de la clé non trouvée dans le journal BitLocker Management (784 AD, 845 Entra) : vérifier dans AD/Entra", "key backup not found in BitLocker Management log (784 AD, 845 Entra): check in AD/Entra")),
						t("Sauvegarder : BackupToAAD-BitLockerKeyProtector ou manage-bde -protectors -adbackup "+drive, "Back up: BackupToAAD-BitLockerKeyProtector or manage-bde -protectors -adbackup "+drive))
				}
				return ok(exp, "active, sauvegardée ("+list(b.Backups)+")")
			}),
		def("securite.secureboot", "securite", t("Secure Boot actif", "Secure Boot on"), nil,
			func(c *C, p P) R {
				on, err := c.Probe.SecureBoot()
				if err != nil {
					return fail(err, "Secure Boot")
				}
				if !on {
					return ko("actif", "inactif", t("Activer Secure Boot dans l'UEFI (mode UEFI natif, pas CSM)", "Enable Secure Boot in UEFI (native UEFI, not CSM)"))
				}
				return ok("actif", "actif")
			}),
		def("securite.tpm", "securite", t("TPM présent et prêt", "TPM present and ready"),
			[]engine.ParamDef{param("version_min", "string", t("version minimale (défaut 2.0)", "minimum version (default 2.0)"), false)},
			func(c *C, p P) R {
				want := p.String("version_min")
				if want == "" {
					want = "2.0"
				}
				tp, err := c.Probe.TPM()
				if err != nil {
					return fail(err, "Win32_Tpm")
				}
				if !tp.Present {
					return ko("TPM "+want, "absent", t("Activer le TPM (PTT/fTPM) dans l'UEFI", "Enable the TPM (PTT/fTPM) in UEFI"))
				}
				ver := strings.TrimSpace(strings.Split(tp.SpecVersion, ",")[0])
				act := fmt.Sprintf("TPM %s, activé=%s, prêt=%s", ver, yes(tp.Enabled), yes(tp.Activated))
				if !tp.Enabled || !tp.Activated || CompareVersions(ver, want) < 0 {
					return ko("TPM ≥ "+want+" prêt", act, t("Initialiser le TPM (tpm.msc) ou mettre à jour le micrologiciel", "Initialise the TPM (tpm.msc) or update firmware"))
				}
				return ok("TPM ≥ "+want+" prêt", act)
			}),
		def("securite.admins", "securite", t("Administrateurs locaux attendus uniquement", "Only expected local administrators"),
			[]engine.ParamDef{param("autorises", "list", t("membres autorisés du groupe Administrateurs (motifs)", "allowed Administrators members (patterns)"), true)},
			func(c *C, p P) R {
				allowed := p.Strings("autorises")
				if len(allowed) == 0 {
					return missing("autorises")
				}
				members, err := c.Probe.LocalAdmins()
				if err != nil {
					return fail(err, "NetLocalGroupGetMembers")
				}
				var extra []string
				for _, m := range members {
					okM := false
					short := m
					if i := strings.LastIndex(m, `\`); i >= 0 {
						short = m[i+1:]
					}
					for _, a := range allowed {
						if Glob(a, m) || Glob(a, short) {
							okM = true
						}
					}
					if !okM {
						extra = append(extra, m)
					}
				}
				ev := t("membres : "+list(members), "members: "+list(members))
				if len(extra) > 0 {
					return with(ko(list(allowed), "en trop : "+list(extra), t("Retirer les comptes en trop : Remove-LocalGroupMember -SID S-1-5-32-544 -Member <compte>", "Remove extra accounts: Remove-LocalGroupMember -SID S-1-5-32-544 -Member <account>")), ev)
				}
				return with(ok(list(allowed), "conforme"), ev)
			}),
		def("securite.laps", "securite", t("LAPS actif", "LAPS active"),
			[]engine.ParamDef{param("mode", "choice", t("windows, legacy ou any (défaut any)", "windows, legacy or any (default any)"), false, "windows", "legacy", "any")},
			func(c *C, p P) R {
				want := p.String("mode")
				if want == "" {
					want = "any"
				}
				l, err := c.Probe.LAPS()
				if err != nil {
					return fail(err, "LAPS")
				}
				good := l.Mode != "none" && (want == "any" || want == l.Mode)
				if !good {
					return with(ko(want, l.Mode, t("Déployer la stratégie Windows LAPS (GPO ou Intune) : BackupDirectory = AD ou Entra", "Deploy the Windows LAPS policy (GPO or Intune): BackupDirectory = AD or Entra")), t(l.Detail, l.Detail))
				}
				return with(ok(want, l.Mode), t(l.Detail, l.Detail))
			}),
		def("securite.parefeu", "securite", t("Pare-feu actif sur les profils", "Firewall on for profiles"),
			[]engine.ParamDef{param("profils", "list", t("profils exigés : domaine, prive, public (défaut : les trois)", "required profiles: domaine, prive, public (default: all three)"), false)},
			func(c *C, p P) R {
				want := p.Strings("profils")
				if len(want) == 0 {
					want = []string{"domaine", "prive", "public"}
				}
				st, err := c.Probe.Firewall()
				if err != nil {
					return fail(err, "HNetCfg.FwPolicy2")
				}
				var off []string
				for _, w := range want {
					if !st[w] {
						off = append(off, w)
					}
				}
				if len(off) > 0 {
					return ko(list(want), "désactivé : "+list(off), t("Set-NetFirewallProfile -Profile Domain,Private,Public -Enabled True (vérifier la GPO)", "Set-NetFirewallProfile -Profile Domain,Private,Public -Enabled True (check the GPO)"))
				}
				return ok(list(want), "actif")
			}),
	}
}
