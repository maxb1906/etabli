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
| J7 CI, docs, recette | à faire |

## Fait
- Dépôt, module, Makefile, CI (Linux + windows-latest), licence GPL-3.0.
- `pkg/contract`, `pkg/cli`, `pkg/i18n`, `pkg/report`, `pkg/safety`, `pkg/winutil`, `pkg/gui`, avec tests.
- Loupe : collecteurs (démarrage, session, instabilité, minidumps, fiabilité, consommation, énergie), règles YAML, rapport, comparaison, CLI `diagnose`/`compare`, GUI 8 onglets, tests unitaires et d'intégration.
- Équerre : profils YAML (héritage, signature), moteur parallèle, catalogue complet (33 contrôles, 10 familles), bibliothèque d'agents, PV de remise, CLI `check`/`pv`/`profiles`/`validate`/`catalog`, GUI avec éditeur de profils, 3 profils d'exemple.
- Purge : profils (inactifs, .bak, orphelins, SID inconnus, archives Baluchon), résidus (10 signatures d'éditeurs, outils officiels, Office, génériques), caches (temp, WER, DO, icônes, polices, WU, Store, DISM/SFC, Windows.old), plan/simulation, point de restauration, corbeille, journal, `undo`, historique, GUI avec confirmation et élévation à l'action.
- Baluchon : archive `.baluchon` (tar+zstd+age, résumé scellé, scission, séquestre d'équipe), 18 catégories (favoris Chromium/Firefox, Outlook, Wi-Fi, lecteurs, imprimantes, SSH, VPN Windows/OpenVPN/WireGuard/FortiClient/Cisco, dossiers connus, confort), capture (VSS, ruche hors session), restauration simulée puis appliquée (réécriture des chemins, conflits, ACL), GUI.
- Console Établi : détection des outils et de leur contrat, 5 scénarios (remplacement, poste lent, réinstallation, poste recyclé, ticket récurrent), reprise d'intervention, propositions Purge issues de Loupe, fiche ticket (HTML + Markdown), PV de remise, dossier d'intervention avec manifeste global SHA-256 ; test de bout en bout avec les vrais outils.

## Reste
- Documentation finale et recette (J7).

## Bloquants
- Aucun. Les API Windows ne s'exécutent pas sur la machine de dev (Linux ARM64) : elles sont validées
  par les tests `-tags integration` sur `windows-latest` et par la recette sur VM.
