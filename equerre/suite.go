package main

import (
	"github.com/maxb1906/socle/v2/cli"
	"github.com/maxb1906/socle/v2/suite"
)

// suiteSpec : interface machine d'Équerre (contrat suite v2), lecture seule.
var suiteSpec = &cli.SuiteSpec{Domain: "conformite", Scope: suite.ScopeMachine, Profiles: []cli.SuiteProfile{{
	Profile: suite.Profile{ID: "conformite",
		Label: suite.T3("Conformité du poste et PV de remise", "Conformiteit van de pc en overdrachtsrapport", "Computer compliance and handover report"),
		Admin: suite.AdminRecommended, DurationS: 60,
		Params:    map[string]any{"profil": "base-entreprise", "technicien": "", "utilisateur": "", "ticket": ""},
		Footprint: suite.T3("Lecture seule : registre, WMI, services, commandes système de consultation.", "Alleen lezen: register, WMI, diensten, raadplegingsopdrachten van het systeem.", "Read-only: registry, WMI, services, system query commands.")},
	Command: "check",
	Args: func(r *suite.Request) []string {
		args := []string{"--profile", r.Param("profil", "base-entreprise")}
		for _, k := range []string{"technicien", "utilisateur", "ticket"} {
			if v := r.Param(k, ""); v != "" {
				args = append(args, "--"+k, v)
			}
		}
		return args
	},
}}}
