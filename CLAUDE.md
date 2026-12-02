# CLAUDE.md — Suite Établi

Projet : suite Windows « Poste Utilisateur, Dépannage Support & Migration ».
Suite d'**intervention** : console **Établi** + **Baluchon**, **Équerre**, **Purge** (et **Scellé**, dépôt autonome). Loupe est passé dans la suite Casse (dépôt `loupe`).
Le cadrage fait foi : `docs/cadrage/` (une `Structure projet.md` pour la suite et une par outil). Lis-les en entier avant de coder.

## Environnement
- Machine de dev : Ubuntu 24.04 **ARM64** (Oracle Ampere), sans Windows. Cible : **windows/amd64**.
- Go (dernière stable), Node LTS, Wails v2 (`wails build -platform windows/amd64`).
- Tu ne peux pas exécuter les binaires Windows ici. Donc :
  - le code dépendant de Windows va dans des fichiers `*_windows.go`, avec des interfaces et des faux (fakes) en `*_other.go` pour les tests ;
  - toute logique (règles, plans, simulation, réécriture des chemins, parsing minidump, YAML, rapports, archive) est testable sous Linux ;
  - la validation réelle se fait dans GitHub Actions sur `windows-latest` (workflow à écrire) et sur VM Windows par Maxime (checklist `docs/RECETTE.md`).

## Décisions figées (ne pas remettre en cause)
- Monorepo Go, module `github.com/maxb1906/etabli`, GPL-3.0, interface FR/NL/EN (FR par défaut) ; code commun dans le socle v2.
- Chaque outil = **un exe portable autonome** (GUI Wails + CLI dans le même binaire : sans argument → GUI, avec une commande → CLI).
- **Contrat suite v2** commun aux trois suites (`github.com/maxb1906/socle/v2`, voir `socle/CONTRACT.md`) : `suite info --json` / `suite run` pour les consoles ; CLI `--contract`, `--json`, `--out`, `--profile`, `--dry-run|--apply`, `--lang fr|nl|en`, `--quiet` ; codes de sortie 0 à 8 ; sortie `result.json` v2 / `report.html` / `ticket.md` / `artefacts/`.
- Loupe et Équerre : **lecture seule stricte**.
- Baluchon (restauration) et Purge : **simulation par défaut → confirmation → filet** (point de restauration, export `.reg`, corbeille, journal, undo). Jamais d'écriture sans `--apply` ou une confirmation dans la GUI.
- Catalogue complet v1 tel que décrit dans le cadrage.
- Aucune télémétrie, aucun appel réseau non demandé.

## Questions ouvertes du cadrage
Ne t'arrête pas dessus : prends l'option la plus prudente et la plus simple, puis consigne-la dans `docs/DECISIONS.md` (date, choix, raison). Défauts imposés :
- Exécution **locale uniquement** en v1 (le contrat prévoit le distant plus tard).
- Export helpdesk **manuel** (Markdown/HTML), pas d'API GLPI.
- Pas de téléchargement d'outils tiers par Purge/Loupe : on détecte s'ils sont présents à côté de l'exe.
- Corbeille Purge : 7 jours ; inactivité profil : 90 jours ; échantillonnage Loupe : désactivé par défaut (option 1 / 5 min).
- Baluchon : phrase de passe age obligatoire ; clé publique d'équipe en option ; pas de transfert réseau poste à poste en v1.

## Règles de travail
- Avance **par jalons** (voir `docs/PLAN.md`, à créer au début). À la fin de chaque jalon : `go vet ./...`, `go test ./...`, compilation croisée Windows de tous les binaires, commit git clair.
- Tiens `docs/AVANCEMENT.md` à jour (fait / reste / bloquants), pour pouvoir reprendre après une coupure.
- Pas de code mort, pas de TODO laissés dans le livré. Si une fonction du catalogue est impossible, documente pourquoi dans `DECISIONS.md` et dégrade proprement (statut « non disponible » dans le rapport).
- Appels Windows : `golang.org/x/sys/windows`, wevtapi (`EvtQuery`) pour les journaux, WMI/CIM via `github.com/yusufpapurcu/wmi` ou COM (`go-ole`). Éviter de parser la sortie de commandes quand une API existe.
- Sécurité : pas de secret en clair dans les journaux ou les rapports, ACL restreintes sur les fichiers temporaires, chemins validés (pas de traversée dans l'archive Baluchon).
- Un `Makefile` sans espaces fragiles (le dossier du projet contient un espace : **toujours citer les chemins**).

## Définition de « terminé »
1. Les 4 binaires `dist/windows-amd64/{etabli,baluchon,equerre,purge}.exe` se compilent via `make dist` (Loupe : dépôt `loupe`).
2. `go test ./...` passe sous Linux ; workflow `.github/workflows/ci.yml` (Linux + `windows-latest`) prêt, avec des tests d'intégration Windows sous le tag `integration`.
3. Chaque outil : GUI complète, CLI conforme au contrat, rapport HTML autonome, FR/EN.
4. La console Établi est l'**édition Intervention** du moteur commun `socle/console` (`console/` : édition + `profils/*.yaml` + `cmd/etabli`) ; les interventions guidées en plusieurs étapes (ancienne console : scénarios, PV, fiche ticket) sont dans `interventions/`, exposées par `etabli interventions`.
5. Docs : `README.md` (FR), `docs/UTILISATION.md`, `docs/RECETTE.md` (checklist de tests sur VM Win10/Win11 par Maxime), `docs/DECISIONS.md`, `docs/AVANCEMENT.md`, profils Équerre d'exemple.
