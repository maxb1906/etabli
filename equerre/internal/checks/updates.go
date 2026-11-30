package checks

import (
	"fmt"
	"strconv"
	"time"

	"github.com/maxb1906/etabli/equerre/internal/engine"
)

func updates() []engine.Def {
	missingDef := def("maj.manquantes", "mises_a_jour", t("Mises à jour manquantes (recherche en ligne, lente)", "Missing updates (online search, slow)"),
		[]engine.ParamDef{param("max", "int", t("nombre maximal toléré (défaut 0)", "maximum tolerated (default 0)"), false)},
		func(c *C, p P) R {
			titles, err := c.Probe.MissingUpdates(c)
			if err != nil {
				return fail(err, "Windows Update (recherche)")
			}
			max := p.Int("max", 0)
			ev := t(list(titles), list(titles))
			if len(titles) > max {
				return with(ko("≤ "+strconv.Itoa(max), strconv.Itoa(len(titles)), t("Installer les mises à jour (Paramètres > Windows Update)", "Install updates (Settings > Windows Update)")), ev)
			}
			return with(ok("≤ "+strconv.Itoa(max), strconv.Itoa(len(titles))), ev)
		})
	missingDef.Timeout = 10 * time.Minute
	return []engine.Def{
		def("maj.build_min", "mises_a_jour", t("Build et UBR minimaux", "Minimum build and UBR"),
			[]engine.ParamDef{
				param("build", "int", t("build minimale (ex. 26100)", "minimum build (e.g. 26100)"), true),
				param("ubr_min", "int", t("UBR minimal pour cette build", "minimum UBR for this build"), false),
			},
			func(c *C, p P) R {
				wantB, wantU := p.Int("build", 0), p.Int("ubr_min", 0)
				if wantB == 0 {
					return missing("build")
				}
				b, u := c.Probe.Build()
				if b == 0 {
					return undet(t("build illisible", "build unreadable"))
				}
				exp := fmt.Sprintf("≥ %d.%d", wantB, wantU)
				act := fmt.Sprintf("%d.%d", b, u)
				if b < wantB || (b == wantB && u < wantU) {
					return ko(exp, act, t("Installer la mise à jour cumulative ou la mise à niveau de fonctionnalités", "Install the cumulative update or feature update"))
				}
				return ok(exp, act)
			}),
		def("maj.recentes", "mises_a_jour", t("Mises à jour récentes", "Recent updates"),
			[]engine.ParamDef{param("jours_max", "int", t("âge maximal de la dernière installation (jours, défaut 35)", "maximum age of last install (days, default 35)"), false)},
			func(c *C, p P) R {
				max := p.Int("jours_max", 35)
				last, err := c.Probe.LastUpdate()
				if err != nil {
					return fail(err, "historique Windows Update")
				}
				exp := fmt.Sprintf("≤ %d j", max)
				if last.IsZero() {
					return ko(exp, "aucune", t("Lancer Windows Update", "Run Windows Update"))
				}
				age := int(time.Since(last).Hours() / 24)
				act := fmt.Sprintf("%d j (%s)", age, last.Local().Format("02/01/2006"))
				if age > max {
					return ko(exp, act, t("Lancer Windows Update et vérifier la stratégie WSUS/WUfB", "Run Windows Update and check the WSUS/WUfB policy"))
				}
				return ok(exp, act)
			}),
		def("maj.redemarrage", "mises_a_jour", t("Aucun redémarrage en attente", "No pending reboot"), nil,
			func(c *C, p P) R {
				reasons := c.Probe.RebootPending()
				if len(reasons) > 0 {
					return ko("aucun", list(reasons), t("Redémarrer le poste avant la remise", "Restart the computer before handover"))
				}
				return ok("aucun", "aucun")
			}),
		missingDef,
	}
}
