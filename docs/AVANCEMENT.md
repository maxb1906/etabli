# Avancement

Dernière mise à jour : 2026-11-30.

| Jalon | État |
|---|---|
| J0 Dépôt et outillage | fait |
| J1 Socle `pkg/*` | fait |
| J2 Loupe | fait |
| J3 Équerre | à faire |
| J4 Purge | à faire |
| J5 Baluchon | à faire |
| J6 Console Établi | à faire |
| J7 CI, docs, recette | à faire |

## Fait
- Dépôt, module, Makefile, CI (Linux + windows-latest), licence GPL-3.0.
- `pkg/contract`, `pkg/cli`, `pkg/i18n`, `pkg/report`, `pkg/safety`, `pkg/winutil`, `pkg/gui`, avec tests.
- Loupe : collecteurs (démarrage, session, instabilité, minidumps, fiabilité, consommation, énergie), règles YAML, rapport, comparaison, CLI `diagnose`/`compare`, GUI 8 onglets, tests unitaires et d'intégration.

## Reste
- Équerre, Purge, Baluchon, console (J3 à J6), documentation finale (J7).

## Bloquants
- Aucun. Les API Windows ne s'exécutent pas sur la machine de dev (Linux ARM64) : elles sont validées
  par les tests `-tags integration` sur `windows-latest` et par la recette sur VM.
