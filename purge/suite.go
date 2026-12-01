package main

import (
	"github.com/maxb1906/socle/v2/cli"
	"github.com/maxb1906/socle/v2/suite"
)

// suiteSpec : interface machine de Purge (contrat suite v2). « simulation »
// produit le plan (plan.json) sans rien modifier ; « application » exécute
// un plan seulement si la console a obtenu la confirmation (apply: true),
// sinon il est simulé.
var suiteSpec = &cli.SuiteSpec{Domain: "nettoyage", Scope: suite.ScopeMachine, Profiles: []cli.SuiteProfile{
	{
		Profile: suite.Profile{ID: "simulation",
			Label: suite.T3("Nettoyage : simulation (plan)", "Opruimen: simulatie (plan)", "Cleanup: simulation (plan)"),
			Admin: suite.AdminRecommended, DurationS: 60,
			Params:    map[string]any{"profil": "standard", "select": "", "selection_cadastre": ""},
			Footprint: suite.T3("Lecture seule : inventaire des caches, profils et résidus ; plan.json dans le dossier de sortie.", "Alleen lezen: inventaris van caches, profielen en resten; plan.json in de uitvoermap.", "Read-only: inventory of caches, profiles and leftovers; plan.json in the output folder.")},
		Command: "plan",
		Args: func(r *suite.Request) []string {
			args := []string{"--profile", r.Param("profil", "standard")}
			if s := r.Param("select", ""); s != "" {
				args = append(args, "--select", s)
			}
			if s := r.Param("selection_cadastre", ""); s != "" {
				args = append(args, "--cadastre", s)
			}
			return args
		},
	},
	{
		Profile: suite.Profile{ID: "application",
			Label: suite.T3("Nettoyage : exécution du plan confirmé", "Opruimen: uitvoering van het bevestigde plan", "Cleanup: run the confirmed plan"),
			Admin: suite.AdminRequired, DurationS: 300,
			Params:    map[string]any{"plan": "", "apply": false},
			Footprint: suite.T3("Modifie le poste : point de restauration, corbeille (7 jours), export .reg, journal ; sans apply: true, simple simulation.", "Wijzigt de pc: herstelpunt, prullenbak (7 dagen), .reg-export, logboek; zonder apply: true alleen simulatie.", "Changes the computer: restore point, recycle bin (7 days), .reg export, journal; without apply: true, simulation only.")},
		Command: "apply",
		Args: func(r *suite.Request) []string {
			args := []string{"--plan", r.Param("plan", "")}
			if r.ParamBool("apply", false) {
				args = append(args, "--apply")
			}
			return args
		},
	},
}}
