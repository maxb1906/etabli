# Établi

**Suite d'intervention — migration de poste, remise, nettoyage, collecte forensic.**

**Français** · [English](README.en.md) · [Nederlands](README.nl.md)

Établi répond à « **je fais une opération encadrée sur ce poste** » : migrer un utilisateur, remettre un poste,
nettoyer, collecter les preuves d'un incident. Les opérations qui modifient le poste passent par un garde-fou
(simulation → confirmation → filet → journal) et donnent un livrable formel (PV de remise, fiche de scellé,
journal d'actions). Licence GPL-3.0, interface française, néerlandaise et anglaise, aucune télémétrie.

> **Réorganisation des suites (décembre 2026)** : Scellé (de Géomètre) rejoint Établi ; Loupe part dans
> [Casse](https://github.com/maxb1906/casse) (dépannage). La console est l'**édition Intervention** du moteur commun
> aux trois suites ([`socle/console`](https://github.com/maxb1906/socle)) ; suites sœurs :
> [Géomètre](https://github.com/maxb1906/geometre) (audit) et [Casse](https://github.com/maxb1906/casse) (dépannage).

| Outil | Rôle | Écrit sur le poste ? |
|---|---|---|
| **Établi** (`etabli.exe`) | Console (édition Intervention du moteur commun des suites) : bilans en un clic (Remplacement, Réinstallation, Remise d'un poste recyclé, Nettoyage, Incident), dossier d'intervention ; interventions guidées en plusieurs étapes (`etabli interventions`) : fiche ticket, PV de remise | Non (pilote les outils ; écritures dans les interventions guidées, confirmées) |
| **Équerre** (`equerre.exe`) | Conformité d'un poste avant remise, d'après un profil YAML ; PV de remise | Non (lecture seule) |
| **Purge** (`purge.exe`) | Profils obsolètes ou corrompus, résidus de désinstallation, caches système | Oui : simulation → confirmation → filet |
| **Baluchon** (`baluchon.exe`) | Capture et restauration du profil utilisateur dans une archive chiffrée `.baluchon` | Oui (restauration) : simulation → confirmation |
| **Scellé** ([dépôt scelle](https://github.com/maxb1906/scelle)) | Premier intervenant : collecte volatile en lecture seule, hachage, archive chiffrée, fiche de scellé, timeline 48 h | Non (collecte vers la clé) |

Chaque outil est **un exe portable autonome** : sans argument il ouvre son interface graphique, avec une
commande il fonctionne en ligne de commande (séquences MDT, SCCM, Autopilot, RMM).

## Bilans de la console

| Bilan | Outils (ordre) |
|---|---|
| **Remplacement de poste** | Baluchon (détection) → Équerre (conformité) |
| **Réinstallation** | Baluchon (détection) → Équerre (conformité) |
| **Remise d'un poste recyclé** | Purge (simulation « poste recyclé ») → Équerre (conformité, PV) |
| **Nettoyage** | Cadastre (analyse et sélection, suite Géomètre) → Purge (simulation de la sélection) |
| **Incident** | **Scellé en premier** → Tamis 5 min → Aplomb → Relevé (outils des trois suites) |

Les bilans sont en lecture seule ou en simulation ; les écritures confirmées et les scénarios en plusieurs
sessions (capture puis restauration Baluchon, Purge confirmée, redémarrage, PV, fiche ticket) sont dans les
**interventions guidées** (`etabli interventions`, ou onglet Outils → « Interventions guidées »). Diagnostic
local par défaut (seul Incident accepte une cible distante).

Bundle `etabli-suite_<version>_windows_<arch>.zip` (ou `suite-complete` pour Incident et Nettoyage) :

```
Etabli\
  etabli.exe
  outils\manifest.json   outils\amd64\*.exe   outils\arm64\*.exe
  etabli-data\           (créé à l'usage : configuration, profils, dossiers d'intervention, journal)
```

## Démarrage rapide

```bat
REM Interface graphique de la console ; bilans en ligne de commande
etabli.exe
etabli run --profile remise-recycle --target local
etabli interventions new recyclage E:\INT-1234 --technicien "M. Durand"

cd outils\amd64

REM Conformité avant remise, code 0/1/2 en fin de séquence
equerre.exe check --profile profils\poste-hybride.yaml --technicien "M. Durand" --quiet

REM Nettoyage : simulation, puis exécution du plan relu
purge.exe plan --profile standard --out D:\rapports\purge
purge.exe apply --plan D:\rapports\purge\plan.json --apply

REM Migration : capture sur l'ancien poste, restauration simulée puis appliquée sur le nouveau
set BALUCHON_PASSPHRASE=une phrase de passe longue
baluchon.exe capture --dest E:\
baluchon.exe restore E:\PC-ANCIEN_jdupont_2026-11-30.baluchon
baluchon.exe restore E:\PC-ANCIEN_jdupont_2026-11-30.baluchon --apply
```

Le guide complet est dans [docs/UTILISATION.md](docs/UTILISATION.md).

## Contrat commun

```
<outil>.exe <commande> [--json] [--out <dossier>] [--profile <fichier>] [--dry-run|--apply] [--lang fr|nl|en] [--quiet]
<outil>.exe --contract        description JSON des capacités (commandes, risque, droits)
<outil>.exe suite info --json / suite run --profile …   interface des consoles (contrat suite v2, socle/CONTRACT.md)
```

| Code | Sens (contrat suite v2) |
|---|---|
| 0 | OK / conforme |
| 1 | Avertissements |
| 2 | Échecs / non conforme |
| 3 | Erreur d'exécution |
| 4 | Interrompu |
| 5 | Droits insuffisants |
| 6 | Refusé ou annulé par l'utilisateur |
| 7 | Mauvaise utilisation |
| 8 | Redémarrage requis (5 avant la 2.0) |

Chaque exécution écrit dans `--out` : `result.json` v2 (enveloppe commune, constats en français, néerlandais
et anglais, journal, résumé ticket, empreintes des artefacts), `report.html` (rapport autonome),
`ticket.md` (version courte à coller dans le ticket), `journal.jsonl` (outils qui écrivent) et
`artefacts/`. Par défaut, `--out` vaut `rapports\<outil>_<poste>_<horodatage>` à la racine de la suite (à côté d'`etabli.exe`).

## Garde-fou d'écriture

Purge et Baluchon (restauration) suivent le même cycle : **simulation** par défaut (plan détaillé :
quoi, combien, quel risque, réversible ou non) → **confirmation** (`--apply` ou case à cocher + bouton)
→ **filet** (point de restauration système, export `.reg` des clés touchées, corbeille Purge au lieu
d'une suppression, renommage réversible) → **journal** JSON horodaté et **annulation** (`purge undo`).

## Compiler

Prérequis : Go (version de `go.mod`), `make`. Aucune dépendance npm ni CGO : l'interface Wails est
compilée par `go build -tags desktop,production`, en croisé depuis Linux ou macOS.

```sh
make dist          # dist/windows-amd64/etabli.exe, outils/{baluchon,equerre,purge}.exe, profils/ (bundle : outil bundle du socle)
make test          # tests unitaires (Linux)
make vet vet-windows
```

Sous Windows, `go test -tags integration ./...` exécute en plus les tests sur les vraies API
(registre, journaux, WMI, Planificateur, Wi-Fi…). La CI (`.github/workflows/ci.yml`) le fait sur
`windows-latest`.

WebView2 est requis pour les interfaces graphiques (présent sur Windows 11 et sur Windows 10 à jour) ;
la ligne de commande fonctionne sans.

## Documentation

- [docs/UTILISATION.md](docs/UTILISATION.md) — guide du technicien
- [docs/RECETTE.md](docs/RECETTE.md) — checklist de recette sur VM Windows 10/11
- [docs/DECISIONS.md](docs/DECISIONS.md) — décisions prises pendant le développement
- [docs/AVANCEMENT.md](docs/AVANCEMENT.md) — état du projet
- [docs/cadrage/](docs/cadrage/) — cadrage de la suite et de chaque outil

## Licence

[GPL-3.0](LICENSE).
