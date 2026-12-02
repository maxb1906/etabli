// Commande etabli : la console Établi (édition Intervention du moteur de
// console commun des suites). Sans argument, la fenêtre ; sinon la ligne de
// commande (etabli run --profile incident --target local, etabli profiles,
// etabli interventions new recyclage D:\\PC-12…). Codes de sortie : contrat
// suite v2.
package main

import (
	"github.com/maxb1906/etabli/console"
	sconsole "github.com/maxb1906/socle/v2/console"
)

// version est injectée à la compilation (-ldflags "-X main.version=2.0.0").
var version = "dev"

func main() { sconsole.Main(console.Edition(version)) }
