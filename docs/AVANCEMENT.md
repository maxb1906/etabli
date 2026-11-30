# Avancement

Dernière mise à jour : 2026-11-30.

| Jalon | État |
|---|---|
| J0 Dépôt et outillage | fait |
| J1 Socle `pkg/*` | fait |
| J2 Loupe | fait |
| J3 Équerre | fait |
| J4 Purge | fait |
| J5 Baluchon | fait |
| J6 Console Établi | fait |
| J7 CI, docs, recette | fait |

## Fait
- Dépôt, module, Makefile, CI (Linux : formatage, vet Linux/Windows, tests, compilation croisée ;
  `windows-latest` : tests unitaires et d'intégration `-tags integration`, compilation native,
  `--contract` de chaque outil, exécutions de fumée).
- Socle : `pkg/contract`, `pkg/cli`, `pkg/i18n`, `pkg/report`, `pkg/safety`, `pkg/winutil`, `pkg/gui`.
- Loupe, Équerre, Purge, Baluchon : catalogues complets, CLI conforme au contrat, rapports HTML
  autonomes, GUI FR/EN.
- Console Établi : 5 scénarios, reprise d'intervention, fiche ticket, PV, dossier d'intervention.
- Documentation : `README.md`, `docs/UTILISATION.md`, `docs/RECETTE.md`, `docs/DECISIONS.md`,
  profils Équerre d'exemple.

## Reste
- Recette sur VM Windows 10/11 (`docs/RECETTE.md`) : seules les API Windows réelles n'ont pas pu être
  exécutées sur la machine de développement (Linux ARM64) ; la CI `windows-latest` les couvre en
  partie (tests d'intégration).
- Hors périmètre v1 (questions ouvertes) : signature de code, exécution à distance, API helpdesk,
  transfert Baluchon poste à poste.

## Bloquants
- Aucun.
