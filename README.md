# Établi — suite « Poste Utilisateur, Dépannage Support & Migration »

Trousse du technicien helpdesk et des déploiements de postes Windows : préparer un poste, migrer un
utilisateur d'un ancien PC vers un neuf, régler les pannes récurrentes. Licence GPL-3.0, interface
française (anglais disponible), aucune télémétrie : aucune donnée ne quitte le poste, sauf ce que le
technicien exporte.

| Outil | Rôle | Écrit sur le poste ? |
|---|---|---|
| **Établi** (`etabli.exe`) | Console (édition Intervention du moteur commun des suites) : bilans en un clic (Remplacement, Réinstallation, Remise d'un poste recyclé, Nettoyage, Incident), dossier d'intervention ; interventions guidées en plusieurs étapes (`etabli interventions`) : fiche ticket, PV de remise | Non (pilote les outils ; écritures dans les interventions guidées, confirmées) |
| **Équerre** (`equerre.exe`) | Conformité d'un poste avant remise, d'après un profil YAML ; PV de remise | Non (lecture seule) |
| **Purge** (`purge.exe`) | Profils obsolètes ou corrompus, résidus de désinstallation, caches système | Oui : simulation → confirmation → filet |
| **Baluchon** (`baluchon.exe`) | Capture et restauration du profil utilisateur dans une archive chiffrée `.baluchon` | Oui (restauration) : simulation → confirmation |

Chaque outil est **un exe portable autonome** : sans argument il ouvre son interface graphique, avec une
commande il fonctionne en ligne de commande (séquences MDT, SCCM, Autopilot, RMM).

Disposition livrée (comme Géomètre) : la console à la racine, les outils dans `outils\` :

```
etabli.exe
outils\  baluchon.exe  equerre.exe  purge.exe  vendors.exemple.yaml
         (+ loupe.exe, feuillet.exe… d'une autre suite s'ils sont présents)
profils\ base-entreprise.yaml  poste-entra.yaml  poste-hybride.yaml
rapports\        (créé à l'usage : sorties des outils et de la console)
interventions\   (créé à l'usage : dossiers d'intervention de la console)
```

## Démarrage rapide

```bat
REM Interface graphique de la console
etabli.exe

cd outils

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
<outil>.exe <commande> [--json] [--out <dossier>] [--profile <fichier>] [--dry-run|--apply] [--lang fr|en] [--quiet]
<outil>.exe --contract        description JSON des capacités (commandes, risque, droits)
```

| Code | Sens |
|---|---|
| 0 | OK / conforme |
| 1 | Avertissements |
| 2 | Échecs / non conforme |
| 3 | Erreur d'exécution (droits, prérequis, usage) |
| 4 | Annulé par l'utilisateur |
| 5 | Redémarrage requis |

Chaque exécution écrit dans `--out` : `manifest.json` (empreinte SHA-256 de chaque fichier),
`result.json` (enveloppe commune, constats en français et en anglais), `report.html` (rapport autonome),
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
make dist          # dist/windows-amd64/etabli.exe, outils/{baluchon,equerre,purge}.exe, profils/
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
