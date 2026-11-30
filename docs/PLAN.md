# Plan de réalisation — suite Établi

Référence : `CLAUDE.md` (décisions figées) et `docs/cadrage/` (le cadrage fait foi).
Chaque jalon se termine par : `go vet ./...` (Linux **et** `GOOS=windows`), `go test ./...`,
`make dist` (compilation croisée windows/amd64 des binaires existants), mise à jour de
`docs/AVANCEMENT.md`, commit git.

## J0 — Dépôt et outillage
- Dépôt git, module `github.com/maxb1906/etabli`, licence GPL-3.0, `.gitignore`.
- `Makefile` (chemins cités, dossier avec espace) : `fmt`, `vet`, `vet-windows`, `test`, `dist`, `clean`.
- Workflow `.github/workflows/ci.yml` : Linux (vet, tests, compilation croisée) + `windows-latest`
  (tests, tests d'intégration `-tags integration`, compilation native, smoke test `--contract`).
- `docs/PLAN.md`, `docs/DECISIONS.md`, `docs/AVANCEMENT.md`.

**Fin** : `make vet test` passe, CI écrite, premier commit.

## J1 — Socle `pkg/*`
- `pkg/contract` : types du contrat (contrat `--contract`, `manifest.json`, `result.json` aligné sur
  l'enveloppe Géomètre, findings FR/EN, lacunes), codes de sortie 0–5, analyse des options communes
  (`--contract --json --out --profile --dry-run|--apply --lang --quiet`), exécuteur de commandes,
  dossier de sortie (`manifest.json` avec SHA-256 de chaque fichier, `artefacts/`).
- `pkg/i18n` : catalogues FR/EN embarqués, variables nommées, test de complétude.
- `pkg/report` : modèle de document, rendu HTML autonome (CSS en ligne, graphiques SVG, impression),
  rendu Markdown (fiche ticket).
- `pkg/safety` : plan/simulation, journal JSONL, export et réimport `.reg` (format Regedit 5.00),
  corbeille avec rétention et restauration, point de restauration (`SRSetRestorePointW`), historique
  persistant pour l'annulation.
- `pkg/winutil` : registre (interface + implémentation Windows + faux en mémoire), journaux
  d'événements (`EvtQuery`, analyse XML testable), WMI, infos poste, privilèges, élévation UAC,
  exécution de commandes sans fenêtre, version de fichiers, cliché VSS, console GUI/CLI.
- `pkg/gui` : amorçage Wails commun (actifs fusionnés, charte CSS/JS commune, langue, dossier WebView2
  portable).

**Fin** : couverture de tests de toute la logique (contrat, i18n, rapport, .reg, corbeille, journal,
XML d'événements), `GOOS=windows go vet` propre.

## J2 — Loupe (lecture seule)
- Collecteurs : démarrage (100, 101–110, 200–203, tendance 90 j, Fast Startup, uptime, repli 12/13 et
  6005/6006), ouverture de session (GPO 8000/8001/4016/5016, scripts, services 70xx, profil
  1511/1515/1530, applis au démarrage Run/RunOnce/Wow6432/dossier Démarrage/tâches à l'ouverture de
  session/`StartupApproved`, lecteurs réseau), instabilité (1001, 41, 6008, WHEA 17/18/19/47,
  minidumps PAGEDU64 et MDMP, dictionnaire des codes d'arrêt, pilote suspect, `cdb` optionnel,
  fiabilité), consommation (instantané, échantillonnage, fuites, SRUM, batterie, veille, réveils).
- Moteur de règles YAML embarqué (`si`, filtres, gabarits FR/EN, `renvoi` vers Purge).
- CLI `diagnose`, `compare`, rapport HTML (synthèse, tendances, chronologie), export Markdown ticket.
- GUI complète (lancement, progression, conclusions, détails par onglet, droits manquants, relance admin).

**Fin** : tests du parseur de minidump (fichiers synthétiques), des règles, de l'échantillonnage, du
rendu ; `loupe.exe` compilé.

## J3 — Équerre (lecture seule)
- Profils YAML (héritage, surcharge, désactivation, validation, empreinte SHA-256, signature `.sha256`).
- Moteur : exécution parallèle, délais, statuts pass/warn/fail/skip/error, verdict, relance des échecs.
- Catalogue complet : identité, licences, agents (bibliothèque d'agents courants), réseau, impression,
  mises à jour, sécurité de base, matériel, applications, personnalisé.
- PV de remise HTML imprimable, `result.json`, codes 0/1/2, `--quiet`.
- GUI : choix du profil, progression, écarts et corrections, relance, PV, éditeur de profils.
- Profils d'exemple : `base-entreprise.yaml`, `poste-entra.yaml`, `poste-hybride.yaml`.

**Fin** : tests du moteur, de l'héritage, de chaque contrôle avec une sonde factice ; `equerre.exe`.

## J4 — Purge (écrit sur le poste)
- Actions : profils (inactifs, corrompus, orphelins, SID non résolus, exclusions, réparation `.bak`),
  résidus (signatures YAML par éditeur, minifiltres, fournisseurs WFP, SecurityCenter2 fantôme,
  outils officiels détectés à côté de l'exe, Office), génériques, caches (icônes, polices, WU, Store,
  DISM/SFC, temp, Delivery Optimization, WER, `Windows.old`).
- Cycle simulation → confirmation → point de restauration → exécution journalisée → rapport.
- Corbeille (7 j), historique, `undo`, profils `prudent` / `standard` / `poste-recycle`.
- Élévation UAC au moment de l'action (GUI → CLI élevée avec le plan).

**Fin** : tests du plan, de la détection (registre factice), de la corbeille et de l'annulation ;
`purge.exe`.

## J5 — Baluchon (écrit sur le poste à la restauration)
- Archive `.baluchon` : tar + zstd + age (phrase de passe obligatoire, séquestre clé d'équipe en
  option), manifeste en clair scellé, scission en morceaux.
- Éléments : favoris Chromium et Firefox, signatures Outlook, Wi-Fi, lecteurs réseau, imprimantes,
  SSH (ACL), VPN Windows et greffons tiers, dossiers connus (par GUID, exclusions, OneDrive),
  confort.
- Capture (utilisateur courant ou profil hors session, VSS), restauration avec simulation,
  réécriture des chemins, conflits, rapport et actions manuelles restantes.
- GUI : sélection, estimation, fermeture assistée des applis, progression, simulation, rapport.

**Fin** : tests de l'archive (aller-retour, falsification, scission), de la réécriture, des
fusions ; `baluchon.exe`.

## J6 — Console Établi
- Détection des outils posés à côté, lecture de `--contract`, état (présent, version, incompatible).
- Les 5 scénarios (remplacement, poste lent, réinstallation, poste recyclé, ticket récurrent),
  reprise d'une intervention (état dans le dossier), propositions Purge issues des `renvoi` Loupe.
- Livrables : fiche ticket (HTML + Markdown), PV de remise, dossier d'intervention (`index.html`
  consolidé + manifeste global SHA-256).

**Fin** : tests des scénarios avec des faux outils (binaires de test), des livrables ; `etabli.exe`.

## J7 — CI, documentation, recette
- CI finalisée (tests d'intégration Windows), `README.md`, `docs/UTILISATION.md`, `docs/RECETTE.md`
  (checklist VM Win10/Win11), revue finale de la « Définition de terminé ».

**Fin** : tous les critères de la « Définition de terminé » de `CLAUDE.md` cochés.
