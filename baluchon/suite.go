package main

import (
	"github.com/maxb1906/socle/v2/cli"
	"github.com/maxb1906/socle/v2/suite"
)

// suiteSpec : interface machine de Baluchon (contrat suite v2). La phrase de
// passe n'est jamais un paramètre : la console la transmet par la variable
// BALUCHON_PASSPHRASE du seul processus de l'outil.
var suiteSpec = &cli.SuiteSpec{Domain: "migration", Scope: suite.ScopeMachine, Profiles: []cli.SuiteProfile{
	{
		Profile: suite.Profile{ID: "detection",
			Label: suite.T3("Données à migrer (détection)", "Te migreren gegevens (detectie)", "Data to migrate (detection)"),
			Admin: suite.AdminNo, DurationS: 30,
			Footprint: suite.T3("Lecture seule du profil utilisateur.", "Alleen lezen van het gebruikersprofiel.", "Read-only access to the user profile.")},
		Command: "detect",
	},
	{
		Profile: suite.Profile{ID: "capture",
			Label: suite.T3("Capture du profil (archive chiffrée)", "Profiel vastleggen (versleuteld archief)", "Profile capture (encrypted archive)"),
			Admin: suite.AdminRecommended, DurationS: 600,
			Params:    map[string]any{"dest": "", "items": ""},
			Footprint: suite.T3("Lecture du profil ; archive chiffrée (age) écrite dans le dossier de destination.", "Profiel lezen; versleuteld archief (age) geschreven in de doelmap.", "Reads the profile; encrypted archive (age) written to the destination folder.")},
		Command: "capture",
		Args: func(r *suite.Request) []string {
			args := []string{}
			if d := r.Param("dest", ""); d != "" {
				args = append(args, "--dest", d)
			}
			if i := r.Param("items", ""); i != "" {
				args = append(args, "--items", i)
			}
			return args
		},
	},
	{
		Profile: suite.Profile{ID: "restauration",
			Label: suite.T3("Restauration du profil sur ce poste", "Profiel terugzetten op deze pc", "Profile restore on this computer"),
			Admin: suite.AdminRecommended, DurationS: 600,
			Params:    map[string]any{"archive": "", "apply": false},
			Footprint: suite.T3("Modifie le profil (fichiers renommés en cas de conflit, favoris fusionnés) ; sans apply: true, simple simulation.", "Wijzigt het profiel (bestanden hernoemd bij conflict, favorieten samengevoegd); zonder apply: true alleen simulatie.", "Changes the profile (files renamed on conflict, bookmarks merged); without apply: true, simulation only.")},
		Command: "restore",
		Args: func(r *suite.Request) []string {
			args := []string{r.Param("archive", "")}
			if r.ParamBool("apply", false) {
				args = append(args, "--apply")
			}
			return args
		},
	},
}}
