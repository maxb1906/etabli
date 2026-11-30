---
projet: Établi (nom proposé, à valider)
type: suite
famille: Poste Utilisateur, Dépannage Support & Migration
statut: cadrage
date: 2026-11-30
outils: [Baluchon, Loupe, Équerre, Purge]
stack: Go + Wails
licence: GPL-3.0
langues: [fr, en]
---

# Établi — suite « Poste Utilisateur, Dépannage Support & Migration »

> Trousse du technicien Helpdesk et des déploiements de postes : préparer un poste, migrer un utilisateur d'un ancien PC vers un neuf, régler les pannes récurrentes.
> Suite **séparée de [[Géomètre]]** (audit/infra) : public, rythme et risques différents.

## 1. Pourquoi une suite séparée

| | Géomètre (Arpent, Aplomb, Jalon…) | Établi (Baluchon, Loupe, Équerre, Purge) |
|---|---|---|
| Public | Admin sys / auditeur | Technicien N1-N2, déploiement |
| Cible | Réseau, serveurs, AD | Un poste et son utilisateur |
| Mode | Lecture seule | **Lecture et écriture** (Baluchon restaure, Purge supprime) |
| Livrable | Dossier d'intervention / audit | **Fiche ticket** et **PV de remise** |
| Durée | Minutes à heures | Quelques secondes à quelques minutes, devant l'utilisateur |

## 2. Les quatre outils

| Outil | Rôle | Écrit sur le poste ? | Note |
|---|---|---|---|
| [[Baluchon/Structure projet\|Baluchon]] | Capture et restauration de profil utilisateur | Oui (restauration) | Archive chiffrée `.baluchon` |
| [[Loupe/Structure projet\|Loupe]] | Lenteurs au démarrage, écrans bleus, consommation en arrière-plan | Non | Lecture seule |
| [[Équerre/Structure projet\|Équerre]] | Vérifier un poste avant de le remettre à l'utilisateur | Non | Profils de cahier des charges en YAML |
| [[Purge/Structure projet\|Purge]] | Profils obsolètes, résidus logiciels, caches système | Oui | Corbeille Purge + annulation |

## 3. Principes communs (décisions)

- **Chaque outil est un exe portable autonome** (Go + Wails, GUI + CLI dans le même binaire), utilisable sans la console.
- **Catalogue complet dès la v1** pour chaque outil.
- **Garde-fou d'écriture commun** : toute action qui modifie le poste suit le même cycle :
  1. **Simulation** par défaut (`--dry-run` implicite) → plan affiché : ce qui sera fait, la taille et les risques
  2. **Confirmation** explicite (case à cocher + bouton, ou `--apply` en CLI)
  3. **Filet** : point de restauration système si possible, export `.reg` des clés touchées, déplacement vers une corbeille au lieu d'une suppression quand c'est faisable
  4. **Journal** JSON horodaté de chaque action, plus l'annulation quand elle est possible
- Licence GPL-3.0, interface FR/EN, dépôts GitHub publics sous `maxb1906`.
- Pas de télémétrie. Aucune donnée ne sort du poste, sauf ce que le technicien exporte.

## 4. Contrat commun outil ↔ console

Chaque outil respecte le même contrat. Il est **repris du format de Géomètre**, ce qui laisse possible une passerelle plus tard sans rien coder maintenant.

### CLI
```
<outil>.exe <commande> [--json] [--out <dossier>] [--profile <fichier>] [--dry-run|--apply] [--lang fr|en] [--quiet]
<outil>.exe --contract        # renvoie la description JSON des capacités (nom, version, commandes, niveau de risque)
```

### Codes de sortie
| Code | Sens |
|---|---|
| 0 | OK / conforme |
| 1 | Avertissements |
| 2 | Échecs / non conforme |
| 3 | Erreur d'exécution (droits, prérequis) |
| 4 | Annulé par l'utilisateur |
| 5 | Redémarrage requis |

### Sortie
```
<out>/
  manifest.json      # outil, version, poste, utilisateur, début/fin, code, sha256 de chaque fichier
  result.json        # résultats structurés (schéma versionné par outil)
  report.html        # rapport lisible autonome
  journal.jsonl      # actions effectuées (outils qui écrivent)
  artefacts/         # pièces jointes (exports, dumps résumés, .reg…)
```

## 5. La console Établi

Lanceur séparé (Wails), qui détecte les outils posés à côté de lui et lit leur `--contract`.

### Scénarios en un clic
| Scénario | Enchaînement |
|---|---|
| **Remplacement de poste** | Ancien PC : Baluchon capture → Nouveau PC : Équerre → Baluchon restaure → Équerre (vérification finale) → PV de remise |
| **Poste lent / instable** | Loupe → proposition d'actions Purge (caches, profils) → Loupe de contrôle après redémarrage |
| **Réinstallation** | Baluchon capture → (réinstallation hors outil) → Équerre → Baluchon restaure |
| **Remise d'un poste recyclé** | Purge (profils et résidus de l'ancien utilisateur) → Équerre → PV |
| **Ticket récurrent** | Loupe + Purge en simulation → fiche ticket jointe au helpdesk |

### Livrables de la console
- **Fiche ticket** (HTML + Markdown à coller dans GLPI, Jira SM, Zendesk…) : symptôme, constats, actions, avant/après
- **PV de remise** (HTML imprimable en PDF) : conformité Équerre, éléments restaurés par Baluchon, signatures technicien et utilisateur
- **Dossier d'intervention** : tous les `out/` des outils + `index.html` consolidé + `manifest` global signé SHA-256

## 6. Arborescence (monorepo ou dépôts séparés : voir questions ouvertes)
```
etabli/
  console/                 # app Wails de la suite
  pkg/contract/            # types du contrat, schémas JSON, codes de sortie
  pkg/winutil/             # helpers Windows partagés (registre, WMI/CIM, EventLog, privilèges, VSS)
  pkg/safety/              # simulation, point de restauration, export .reg, corbeille, journal
  pkg/report/              # gabarits HTML communs (charte de la suite)
  pkg/i18n/                # fr/en
  docs/
```
Les outils réutilisent `pkg/*` via des modules Go (`github.com/maxb1906/etabli/pkg/...`).

## 7. Développement

- Sur la devbox Oracle (Ubuntu ARM), dans `~/projets`, avec Claude Code en tmux.
- Compilation croisée vers `windows/amd64` (Wails n'a pas besoin de CGO pour Windows). Les **tests réels** se font sur des VM Windows 10/11 du Proxmox, avec des snapshots, puisque Baluchon et Purge écrivent.
- Banc de test recommandé : VM Win11 jointe au domaine, VM Win11 Entra ID, VM Win10 22H2 « sale » (vieux profils, résidus d'AV, caches corrompus).
- Signature de code : à prévoir, car un exe portable non signé qui touche aux profils sera bloqué par SmartScreen ou les EDR.

## 8. Ordre de réalisation proposé
1. `pkg/contract`, `pkg/winutil`, `pkg/safety` (socle)
2. **Loupe** (lecture seule, donc moins risqué, et éprouve le socle)
3. **Équerre** (lecture seule, profils YAML)
4. **Purge** (premier outil qui écrit, éprouve `pkg/safety`)
5. **Baluchon** (le plus gros : capture, archive, restauration)
6. Console Établi + scénarios + PV

## 9. Questions ouvertes
- [ ] Nom de la console : **Établi** (proposé), Atelier, Caisse à outils ?
- [ ] Monorepo `etabli` ou un dépôt par outil (comme Aplomb) avec `pkg` partagé ?
- [ ] Exécution **locale seulement** en v1, ou aussi à distance (WinRM / via le RMM) comme Géomètre ?
- [ ] Intégration helpdesk directe (API GLPI) ou export manuel seulement ?
- [ ] Certificat de signature de code : lequel, et quand ?
