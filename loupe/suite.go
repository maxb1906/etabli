package main

import (
	"github.com/maxb1906/socle/v2/cli"
	"github.com/maxb1906/socle/v2/suite"
)

// suiteSpec : interface machine de Loupe (contrat suite v2), lecture seule.
var suiteSpec = &cli.SuiteSpec{Domain: "poste", Scope: suite.ScopeMachine, Profiles: []cli.SuiteProfile{{
	Profile: suite.Profile{ID: "diagnostic",
		Label: suite.T3("Poste lent ou instable (démarrage, session, plantages, énergie)", "Trage of onstabiele pc (opstarten, sessie, crashes, energie)", "Slow or unstable computer (boot, logon, crashes, power)"),
		Admin: suite.AdminRecommended, DurationS: 60,
		Params:    map[string]any{"minutes": 0, "days": 90},
		Footprint: suite.T3("Lecture seule : journaux d'événements, registre, minidumps ; powercfg pour les rapports d'énergie.", "Alleen lezen: gebeurtenislogboeken, register, minidumps; powercfg voor de energierapporten.", "Read-only: event logs, registry, minidumps; powercfg for power reports.")},
	Command: "diagnose",
	Args: func(r *suite.Request) []string {
		return []string{"--minutes", r.Param("minutes", "0"), "--days", r.Param("days", "90")}
	},
}}}
