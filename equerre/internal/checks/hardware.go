package checks

import (
	"fmt"
	"strings"

	"github.com/maxb1906/etabli/equerre/internal/engine"
)

func hardware() []engine.Def {
	return []engine.Def{
		def("materiel.peripheriques", "materiel", t("Aucun périphérique en erreur", "No device in error"),
			[]engine.ParamDef{param("ignorer", "list", t("périphériques à ignorer (motifs)", "devices to ignore (patterns)"), false)},
			func(c *C, p P) R {
				devs, err := c.Probe.PnPErrors()
				if err != nil {
					return fail(err, "Win32_PnPEntity")
				}
				var bad []string
				for _, d := range devs {
					skip := false
					for _, ig := range p.Strings("ignorer") {
						if Glob(ig, d.Name) {
							skip = true
						}
					}
					if !skip {
						bad = append(bad, fmt.Sprintf("%s (code %d)", d.Name, d.Code))
					}
				}
				if len(bad) > 0 {
					return ko("aucun", strings.Join(bad, " ; "), t("Installer le pilote du constructeur (Gestionnaire de périphériques)", "Install the vendor driver (Device Manager)"))
				}
				return ok("aucun", "aucun")
			}),
		def("materiel.disque", "materiel", t("Espace disque libre", "Free disk space"),
			[]engine.ParamDef{
				param("lecteur", "string", t("lecteur (défaut C:)", "drive (default C:)"), false),
				param("libre_go_min", "int", t("espace libre minimal en Go", "minimum free space in GB"), true),
			},
			func(c *C, p P) R {
				drive := p.String("lecteur")
				if drive == "" {
					drive = "C:"
				}
				min := p.Float("libre_go_min", 0)
				free, total, err := c.Probe.Disk(drive)
				if err != nil {
					return fail(err, "GetDiskFreeSpaceEx")
				}
				exp := fmt.Sprintf("≥ %.0f Go libres", min)
				act := gb(free) + " / " + gb(total)
				if float64(free)/(1<<30) < min {
					return ko(exp, act, t("Libérer de l'espace (Purge : caches, Windows.old) ou agrandir le disque", "Free up space (Purge: caches, Windows.old) or enlarge the disk"))
				}
				return ok(exp, act)
			}),
		def("materiel.ram", "materiel", t("Mémoire vive", "Memory"),
			[]engine.ParamDef{param("go_min", "int", t("RAM minimale en Go", "minimum RAM in GB"), true)},
			func(c *C, p P) R {
				min := p.Float("go_min", 0)
				ram, err := c.Probe.RAM()
				if err != nil {
					return fail(err, "GlobalMemoryStatusEx")
				}
				exp := fmt.Sprintf("≥ %.0f Go", min)
				// La mémoire réservée au matériel fait apparaître 7,8 Go pour 8 Go.
				if float64(ram)/(1<<30) < min*0.95 {
					return ko(exp, gb(ram), t("Ajouter de la mémoire", "Add memory"))
				}
				return ok(exp, gb(ram))
			}),
	}
}
