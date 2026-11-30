---
projet: Purge
type: outil
suite: "[[Etabli/Structure projet|Établi]]"
statut: cadrage
date: 2026-11-30
stack: Go + Wails (GUI + CLI)
licence: GPL-3.0
langues: [fr, en]
ecrit_sur_le_poste: oui
---

# Purge — nettoyage en profondeur des profils, des résidus logiciels et des caches système

> Supprime proprement les profils Windows corrompus ou inactifs, nettoie les restes de désinstallation (antivirus, suites bureautiques) et répare les caches système courants. Tout passe par une simulation, une confirmation et un filet de sécurité.

## 1. Objectifs
- Faire **correctement** ce que les techniciens font souvent à la main et de travers (supprimer `C:\Users\x` sans la clé `ProfileList`, effacer des pilotes d'antivirus à la main…).
- Proposer, pour chaque action, un **plan lisible** : quoi, combien de Go, quel risque, si l'action est annulable.
- Laisser une **trace complète** et pouvoir revenir en arrière tant que c'est possible.

## 2. Hors périmètre
- « Nettoyeur » grand public (cookies, historique, optimisation du registre) : **pas de nettoyage de registre générique**
- Supprimer à la main les pilotes noyau d'un antivirus : Purge **détecte et oriente vers l'outil officiel de l'éditeur**, elle ne force pas
- Désinstaller des applications (elle traite ce qui reste *après* la désinstallation)

## 3. Garde-fou (décision de la suite)
1. **Simulation par défaut** : rien ne s'exécute sans `--apply` ou une confirmation dans la GUI
2. **Point de restauration** avant toute action de niveau ≥ moyen (`SRSetRestorePoint` ; on gère la limite d'un point par 24 h et le cas où la protection système est désactivée)
3. **Export `.reg`** de chaque clé supprimée
4. **Corbeille Purge** : les profils et dossiers sont *déplacés* vers `C:\ProgramData\Purge\Corbeille\<date>\` (même volume, donc instantané), avec une rétention de N jours, puis une suppression définitive sur action explicite
5. **Journal** `journal.jsonl` + commande `purge undo <id>` quand l'action est réversible
6. Niveaux de risque affichés : faible (cache), moyen (profil), élevé (résidus de pilotes / filtres)

## 4. Catalogue d'actions (v1 complète)

### A. Profils utilisateur
| Détection | Méthode |
|---|---|
| Profils inactifs depuis N jours | `LocalProfileUnloadTimeHigh/Low` dans `ProfileList` (fiable depuis Win10 1903), repli sur `NTUSER.DAT` ; **pas** `LastUseTime` de `Win32_UserProfile` (faussé par les antivirus et les sauvegardes) |
| Profils corrompus | Clés `SID.bak` en double, `State` anormal, `ProfileImagePath` qui pointe vers `TEMP` ou un dossier absent, `RefCount` bloqué |
| Profils orphelins | Dossier dans `C:\Users` sans clé `ProfileList`, ou clé sans dossier |
| Comptes disparus | SID non résoluble (compte AD supprimé) |
| Exclusions automatiques | Profils chargés, profils spéciaux (`Default`, `Public`, systèmes), comptes listés en exclusion, profil de l'utilisateur courant |

Suppression : **`Win32_UserProfile.Delete()`** (dossier + clé `ProfileList` + nettoyage cohérent), précédée du déplacement dans la corbeille si l'option est choisie. Pour le cas `.bak`, réparation guidée (renommage des clés) au lieu d'une suppression.

### B. Résidus de désinstallation
| Cible | Détection | Action |
|---|---|---|
| **Antivirus** (Norton, McAfee, Avast/AVG, ESET, Kaspersky, Bitdefender, Sophos, Trend…) | Services ou pilotes restants, minifiltres (`FltEnumerateFilters`), callouts et filtres WFP, entrées `SecurityCenter2` fantômes, dossiers Program Files / ProgramData, entrées Uninstall orphelines | **Lancement guidé de l'outil de suppression officiel** de l'éditeur (fourni par le technicien ou téléchargé depuis la page officielle sur confirmation), puis nettoyage des **seuls** restes non noyau (dossiers, tâches planifiées, entrées Uninstall, entrée SecurityCenter2 fantôme) |
| **Office / Microsoft 365** | Plusieurs versions qui coexistent, Click-to-Run cassé, licences résiduelles | Orchestration de l'outil officiel Microsoft de désinstallation d'Office, puis nettoyage des licences (`OLicenseCleanup` / `ospp /unpkey`) et des caches d'identité |
| **Générique** | Entrées Uninstall dont l'exécutable n'existe plus, dossiers d'éditeur vides, tâches planifiées vers des exe absents, services pointant vers un binaire absent | Suppression ciblée avec export `.reg` |

Base de signatures des résidus en YAML (par éditeur : services, pilotes, chemins, clés, outil officiel), enrichissable sans recompiler.

### C. Caches système
| Cache | Procédure |
|---|---|
| **Icônes** | Arrêt d'Explorer → suppression de `IconCache.db` et `%LOCALAPPDATA%\Microsoft\Windows\Explorer\iconcache_*.db` / `thumbcache_*.db` → redémarrage d'Explorer |
| **Polices** | Arrêt de `FontCache` (et `FontCache3.0.0.0` si présent) → vidage de `%WinDir%\ServiceProfiles\LocalService\AppData\Local\FontCache\*` + `FNTCACHE.DAT` → redémarrage du service (un redémarrage du poste est recommandé) |
| **Windows Update** | Arrêt de `wuauserv`, `bits`, `cryptsvc`, `msiserver` → renommage de `SoftwareDistribution` et `catroot2` en `.purge-<date>` (réversible) → redémarrage des services |
| **Microsoft Store** | `wsreset.exe` ; option : réenregistrement du paquet Store pour l'utilisateur |
| **Intégrité système** | `DISM /Online /Cleanup-Image /RestoreHealth` puis `sfc /scannow`, avec progression et résumé du journal CBS |
| **Divers** | Temp utilisateur et système (fichiers de plus de N jours), cache du Delivery Optimization, rapports WER anciens, `Windows.old` (sur confirmation et avec la taille affichée) |

## 5. Parcours
1. Analyse (lecture seule) → tableau des actions possibles, cochées selon un profil (`prudent` / `standard` / `poste recyclé`)
2. **Simulation** → plan détaillé (fichiers, clés, Go récupérés, risques, redémarrage requis ?)
3. Confirmation → point de restauration → exécution → rapport avant/après
4. Corbeille et annulation consultables depuis l'onglet « Historique »

## 6. Architecture
```
purge/
  cmd/purge/
  internal/plan/         # modèle Action{ID, Risque, Réversible, Étapes}, simulation, exécution
  internal/actions/
      profiles/          # détection + Win32_UserProfile.Delete + réparation .bak
      residues/          # moteur de signatures + nettoyage non noyau
      vendors/           # définitions YAML par éditeur (AV, Office)
      caches/            # icons, fonts, wu, store, dism_sfc, temp
  internal/safety/       # → pkg/safety de la suite : point de restauration, .reg, corbeille, undo
  frontend/
```
```go
type Action interface {
    ID() string
    Risk() RiskLevel
    Detect(ctx Context) ([]Finding, error)
    Plan(ctx Context, f []Finding) (Plan, error)   // simulation, sans effet
    Apply(ctx Context, p Plan, j Journal) (Result, error)
    Undo(ctx Context, entry JournalEntry) error     // ErrIrreversible si impossible
}
```

## 7. Droits
Quasiment tout demande les **droits administrateur** (élévation UAC au lancement de l'action, pas de l'outil entier). Les caches de l'utilisateur courant (icônes, Store) fonctionnent sans élévation.

## 8. Livrables
- `report.html` avant/après (Go récupérés, profils supprimés, résidus traités, caches réinitialisés)
- `journal.jsonl` + dossier `artefacts/reg/` des exports
- `result.json` selon le contrat de la suite ; code **5** si un redémarrage est requis

## 9. Risques
| Risque | Parade |
|---|---|
| Supprimer un profil encore utile | Exclusions automatiques, seuil d'inactivité, corbeille avec rétention, rien sans confirmation |
| Casser la pile réseau ou le démarrage avec des pilotes d'AV mal retirés | Pas de suppression manuelle des pilotes noyau ; outil officiel de l'éditeur |
| Point de restauration impossible (protection désactivée, quota) | Signalé dans le plan ; le technicien choisit de continuer sans, en connaissance de cause |
| Les EDR bloquent l'outil (comportement de « nettoyeur ») | Signature de code, comportement documenté, exclusion à prévoir côté EDR |

## 10. Questions ouvertes
- [ ] Durée de rétention par défaut de la corbeille (7 jours ?) et seuil d'inactivité des profils (90 jours ?)
- [ ] Télécharger les outils officiels des éditeurs depuis Purge (réseau) ou exiger qu'ils soient posés à côté ?
- [ ] Profil « poste recyclé » : faut-il aussi effacer les données de Baluchon (archives) restées sur le poste ?
