---
projet: Loupe
type: outil
suite: "[[Etabli/Structure projet|Établi]]"
statut: cadrage
date: 2026-11-30
stack: Go + Wails (GUI + CLI)
licence: GPL-3.0
langues: [fr, en]
ecrit_sur_le_poste: non (lecture seule)
---

# Loupe — diagnostic des lenteurs au démarrage et de l'instabilité de Windows

> Répond en deux minutes aux trois plaintes les plus fréquentes au helpdesk : « mon PC met une éternité à démarrer », « il plante (écran bleu) », « il rame / la batterie fond ».

## 1. Objectifs
- Chiffrer le démarrage et l'ouverture de session, et **désigner les coupables** (service, pilote, appli, GPO).
- Repérer les écrans bleus, les **regrouper par cause probable** et pointer le pilote suspect quand c'est possible.
- Classer les applis qui consomment le plus de RAM, de CPU et de batterie en arrière-plan.
- Donner une **conclusion lisible par un N1** avec des pistes d'action, dont des renvois vers [[Purge/Structure projet|Purge]].

## 2. Hors périmètre
- Débogage noyau complet (on ne remplace pas WinDbg)
- Modification du poste : **Loupe ne change rien**, elle recommande
- Performance réseau (c'est le rôle de [[Jalon]]) et matériel sous charge ([[Rodage]])

## 3. Catalogue de diagnostics (v1 complète)

### A. Démarrage
| Mesure | Source |
|---|---|
| Durée totale de démarrage, chemin principal, post-démarrage | Journal `Microsoft-Windows-Diagnostics-Performance/Operational`, événement **100** |
| Applis, pilotes et services qui ralentissent le démarrage | Événements **101 à 110** (dégradation, avec nom du fichier et temps perdu) |
| Arrêt lent | Événements **200 à 203** |
| Historique sur 30/90 jours | Tendance des événements 100 → graphique |
| Démarrage rapide (Fast Startup) actif ? | `HiberbootEnabled` ; uptime réel vs « dernier démarrage » perçu |
| Uptime anormalement long | `LastBootUpTime` (indice classique au helpdesk) |

### B. Ouverture de session
| Mesure | Source |
|---|---|
| Durée de traitement des GPO | `Microsoft-Windows-GroupPolicy/Operational` : **8001** (utilisateur), **8000** (ordinateur), **4016/5016** par extension (CSE) |
| Scripts d'ouverture de session lents | Événements GPO des scripts + durée |
| Services en échec ou en timeout | Journal Système : **7000, 7009, 7011, 7022, 7023, 7031, 7034** |
| Profil temporaire, profil lent à charger | `User Profile Service` (**1511, 1515, 1530**) |
| Applis au démarrage | Clés `Run`/`RunOnce` (HKLM/HKCU, Wow6432), dossier Démarrage, tâches planifiées « à l'ouverture de session », état `StartupApproved` (désactivé dans le Gestionnaire des tâches) |
| Lecteurs réseau injoignables qui bloquent la session | `HKCU\Network` + test de joignabilité |

### C. Instabilité / écrans bleus
| Mesure | Source |
|---|---|
| Liste des écrans bleus | Système : **BugCheck 1001**, **Kernel-Power 41** (arrêt non propre), **6008** |
| Erreurs matérielles | `WHEA-Logger` **17, 18, 19, 47** (PCIe, CPU, mémoire corrigée/non corrigée) |
| Analyse basique des minidumps | `C:\Windows\Minidump\*.dmp` : en-tête (code d'arrêt + 4 paramètres, date, build) + **liste des modules chargés** ; pour les codes où un paramètre est une adresse, on cherche le module qui la contient → **pilote suspect** |
| Analyse approfondie (optionnelle) | Si `cdb.exe`/`kd.exe` est présent (Debugging Tools) : lancement de `!analyze -v` et extraction de `MODULE_NAME`/`IMAGE_NAME` |
| Dictionnaire des codes d'arrêt | Table embarquée FR/EN des codes courants (0x0A, 0x1E, 0x3B, 0x50, 0x7E, 0x9F, 0xD1, 0x124, 0x133, 0x139…) avec explication et pistes |
| Pilotes suspects | Croisement : module désigné, date et éditeur du pilote, pilote non signé Microsoft, mis à jour récemment |
| Fiabilité | `Win32_ReliabilityRecords` (plantages d'applis, échecs de mise à jour) → indice de stabilité |

### D. Consommation en arrière-plan
| Mesure | Source |
|---|---|
| Instantané RAM / CPU / handles par processus | API processus + compteurs de performance |
| Échantillonnage sur N minutes (option) | Collecte toutes les 2 s, top 10 en moyenne et en pic |
| Mémoire engagée, fichier d'échange, fuites probables | Compteurs système, processus dont la mémoire privée croît en continu pendant l'échantillonnage |
| Énergie par appli (portables) | Base SRUM via `powercfg /srumutil` (admin) : énergie et temps CPU par appli sur 30 jours |
| Santé batterie | `powercfg /batteryreport /xml` : capacité nominale vs actuelle, cycles |
| Veille moderne / réveils intempestifs | `powercfg /sleepstudy /xml`, `powercfg /waketimers`, `/lastwake` |

## 4. Moteur de conclusions
Des règles déclaratives (YAML embarqué) transforment les constats en conclusions :
```yaml
- id: boot.slow.service
  si: "boot.degradation[type=service].temps_ms > 5000"
  gravite: haute
  titre: "Le service {nom} retarde le démarrage de {temps_s} s"
  pistes: ["Passer le service en démarrage différé", "Vérifier l'éditeur / mettre à jour"]
- id: bsod.driver.recurrent
  si: "bsod.groupes[module].occurrences >= 2"
  gravite: critique
  titre: "{occurrences} écrans bleus liés à {module} ({editeur}, {date_pilote})"
  pistes: ["Mettre à jour ou revenir en arrière sur le pilote"]
- id: wu.echecs.repetes
  si: "reliability.maj_echec[30j] >= 3"
  gravite: moyenne
  titre: "{n} échecs de mise à jour Windows en 30 jours"
  pistes: ["Réinitialiser le cache Windows Update"]
  renvoi: "purge:cache.wu"
```
Le champ `renvoi` permet à la console [[Etabli/Structure projet|Établi]] de proposer l'action Purge correspondante.

## 5. Architecture
```
loupe/
  cmd/loupe/
  internal/collect/
      boot/        # Diagnostics-Performance
      logon/       # GPO, services, profil, démarrage
      bsod/        # événements + minidump
      minidump/    # parseur en-tête DUMP_HEADER64 + flux de modules (format MDMP)
      power/       # powercfg, SRUM, batterie
      procs/       # instantané + échantillonnage
      reliability/
  internal/rules/  # moteur + règles YAML
  internal/report/
  frontend/
```
- Lecture des journaux via l'API `EvtQuery` (wevtapi), pas en appelant `wevtutil`
- Les minidumps se lisent **sans dépendance externe** (format documenté) ; `cdb` reste un bonus

## 6. Droits
| Fonction | Utilisateur standard | Admin |
|---|---|---|
| Démarrage, ouverture de session, services | ✔ (la plupart des journaux) | ✔ |
| Minidumps | ✖ (`C:\Windows\Minidump` protégé) | ✔ |
| SRUM / énergie | ✖ | ✔ |
| Échantillonnage processus | ✔ (processus de l'utilisateur) | ✔ (tous) |
L'interface indique clairement ce qui a été sauté faute de droits.

## 7. Livrables
- `report.html` : synthèse en haut (3 à 5 conclusions), puis détails, graphiques de tendance du démarrage et chronologie des plantages
- `result.json` selon le contrat de la suite
- Export « à coller dans le ticket » (Markdown court)

## 8. Risques
| Risque | Parade |
|---|---|
| Journal Diagnostics-Performance vide ou désactivé | Message clair + repli sur l'analyse des événements 12/13 (Kernel-General) et 6005/6006 |
| Pilote suspect mal désigné par l'analyse basique | Formulé comme « suspect » avec niveau de confiance, recommandation de `!analyze` |
| SRUM indisponible (poste fixe, droits) | Section masquée, pas d'erreur |

## 9. Questions ouvertes
- [ ] Échantillonnage par défaut : désactivé, 1 minute ou 5 minutes ?
- [ ] Embarquer la détection et le téléchargement des Debugging Tools, ou rester sans réseau ?
- [ ] Comparaison avant/après (deux `result.json`) dès la v1 ?
