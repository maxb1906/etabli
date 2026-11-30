package checks

import (
	"strings"

	"github.com/maxb1906/etabli/equerre/internal/engine"
)

func printing() []engine.Def {
	return []engine.Def{
		def("impression.imprimantes", "impression", t("Imprimantes attendues", "Expected printers"),
			[]engine.ParamDef{
				param("noms", "list", t("imprimantes attendues (motifs acceptés)", "expected printers (patterns allowed)"), false),
				param("defaut", "string", t("imprimante par défaut attendue", "expected default printer"), false),
			},
			func(c *C, p P) R {
				prs, err := c.Probe.Printers()
				if err != nil {
					return fail(err, "EnumPrinters")
				}
				var names []string
				def := ""
				for _, pr := range prs {
					names = append(names, pr.Name)
					if pr.Default {
						def = pr.Name
					}
				}
				var missingP []string
				for _, want := range p.Strings("noms") {
					found := false
					for _, n := range names {
						if Glob(want, n) {
							found = true
						}
					}
					if !found {
						missingP = append(missingP, want)
					}
				}
				exp := list(p.Strings("noms"))
				if d := p.String("defaut"); d != "" {
					exp += " ; défaut " + d
					if !Glob(d, def) {
						missingP = append(missingP, "défaut "+d+" (actuelle : "+def+")")
					}
				}
				ev := t("présentes : "+strings.Join(names, ", "), "present: "+strings.Join(names, ", "))
				if len(missingP) > 0 {
					return with(ko(exp, "manquant : "+list(missingP), t("Ajouter l'imprimante (Add-Printer -ConnectionName \\\\serveur\\file) ou vérifier la GPO d'imprimantes", "Add the printer (Add-Printer -ConnectionName \\\\server\\queue) or check the printers GPO")), ev)
				}
				return with(ok(exp, "conforme"), ev)
			}),
	}
}
