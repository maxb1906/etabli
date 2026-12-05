// Package console est l'édition Intervention (Établi) du moteur de console
// commun des suites (github.com/maxb1906/socle/v2/console) : catalogue,
// profils et marque d'Établi, plus les interventions guidées en plusieurs
// étapes (« etabli interventions »). Diagnostic local par défaut.
package console

import (
	"embed"
	"io"
	"io/fs"

	"github.com/maxb1906/etabli/interventions"
	"github.com/maxb1906/socle/v2/console/edition"
	"github.com/maxb1906/socle/v2/suite"
)

//go:embed profils/*.yaml
var profils embed.FS

// Edition renvoie l'édition Intervention (Établi) pour la version donnée.
func Edition(version string) *edition.Edition {
	sub, _ := fs.Sub(profils, "profils")
	interventions.Version = version
	return &edition.Edition{
		ID: edition.Etabli, Name: "Établi", Dir: "Etabli",
		Kind:     suite.T4("Intervention", "Interventie", "Intervention", "Einsatz"),
		Subtitle: suite.T4("Suite d'intervention — migration de poste, remise, nettoyage, collecte forensic", "Interventiesuite — migratie van pc's, overdracht, opschonen, forensische verzameling", "Intervention suite — computer migration, handover, clean-up, forensic collection", "Einsatzsuite — Rechnermigration, Übergabe, Bereinigung, forensische Erfassung"),
		Accent:   "#7a4b1e",
		Tools:    []string{"baluchon", "equerre", "purge", "scelle", "rabot", "calque", "assise", "etau", "brouette", "furet"},
		Profiles: sub,
		Remote:   false,
		Launchers: []edition.Launcher{{
			ID: "interventions", Section: "interventions", Args: []string{"interventions"},
			Label: suite.T4("Interventions guidées", "Begeleide interventies", "Guided interventions", "Geführte Einsätze"),
			Desc:  suite.T4("Scénarios en plusieurs étapes et sessions (capture et restauration Baluchon, Purge confirmée, redémarrage, PV de remise, fiche ticket).", "Scenario's in meerdere stappen en sessies (Baluchon vastleggen en terugzetten, bevestigde Purge, herstart, overdrachtsrapport, ticketfiche).", "Multi-step, multi-session scenarios (Baluchon capture and restore, confirmed Purge, restart, handover report, ticket sheet).", "Szenarien in mehreren Schritten und Sitzungen (Sichern und Wiederherstellen mit Baluchon, bestätigtes Purge, Neustart, Übergabebericht, Ticketblatt)."),
		}, {
			ID: "feuillet", Tool: "feuillet", Section: "bureautique",
			Label: suite.T4("Feuillet — PDF et bureautique hors ligne", "Feuillet — pdf en kantoordocumenten offline", "Feuillet — offline PDF and office documents", "Feuillet — PDF und Bürodokumente offline"),
			Desc:  suite.T4("Produit autonome, lancé s'il est présent dans outils\\.", "Zelfstandig product, gestart als het in outils\\ staat.", "Standalone product, launched when present in outils\\.", "Eigenständiges Produkt, gestartet, wenn es in outils\\ vorhanden ist."),
		}},
		Commands: []edition.Command{{
			Name: "interventions",
			Help: suite.T4("interventions guidées (sans argument : leur fenêtre ; « interventions help »)", "begeleide interventies (zonder argument: hun venster; „interventions help”)", "guided interventions (no argument: their window; \"interventions help\")", "geführte Einsätze (ohne Argument: ihr Fenster; „interventions help“)"),
			Run: func(args []string, _ io.Reader, _, _ io.Writer) int {
				return interventions.Main(args)
			},
		}},
		Version: version,
	}
}
