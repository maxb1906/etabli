package checks

import (
	"github.com/maxb1906/etabli/equerre/internal/engine"
	"github.com/maxb1906/etabli/equerre/internal/probe"
)

func apps() []engine.Def {
	return []engine.Def{
		def("apps.presentes", "applications", t("Logiciels attendus présents", "Expected software present"),
			[]engine.ParamDef{param("logiciels", "list", t("liste de {nom: motif, version_min: x}", "list of {nom: pattern, version_min: x}"), true)},
			func(c *C, p P) R {
				wanted := p.Maps("logiciels")
				if len(wanted) == 0 {
					return missing("logiciels")
				}
				installed, err := c.Probe.Apps()
				if err != nil {
					return fail(err, "programmes installés")
				}
				var bad, good []string
				for _, w := range wanted {
					name, minV := w.String("nom"), w.String("version_min")
					var best *probe.App
					for _, a := range installed {
						if Glob(name, a.Name) {
							aa := a
							if best == nil || CompareVersions(a.Version, best.Version) > 0 {
								best = &aa
							}
						}
					}
					switch {
					case best == nil:
						bad = append(bad, name+" absent")
					case minV != "" && CompareVersions(best.Version, minV) < 0:
						bad = append(bad, best.Name+" "+best.Version+" < "+minV)
					default:
						good = append(good, best.Name+" "+best.Version)
					}
				}
				ev := t(list(good), list(good))
				if len(bad) > 0 {
					return with(ko("présents", list(bad), t("Installer ou mettre à jour les logiciels manquants (portail d'entreprise, winget, RMM)", "Install or update the missing software (company portal, winget, RMM)")), ev)
				}
				return with(ok("présents", "conforme"), ev)
			}),
		def("apps.interdites", "applications", t("Logiciels interdits absents", "Forbidden software absent"),
			[]engine.ParamDef{param("logiciels", "list", t("motifs interdits", "forbidden patterns"), true)},
			func(c *C, p P) R {
				pats := p.Strings("logiciels")
				if len(pats) == 0 {
					return missing("logiciels")
				}
				installed, err := c.Probe.Apps()
				if err != nil {
					return fail(err, "programmes installés")
				}
				var found []string
				for _, a := range installed {
					for _, pat := range pats {
						if Glob(pat, a.Name) {
							found = append(found, a.Name+" ("+a.Source+")")
						}
					}
				}
				if len(found) > 0 {
					return ko("aucun", list(found), t("Désinstaller ces logiciels (puis Purge pour les résidus)", "Uninstall this software (then Purge for leftovers)"))
				}
				return ok("aucun", "aucun")
			}),
	}
}
