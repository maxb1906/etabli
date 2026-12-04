# Guide d'utilisation — suite Établi

Ce guide s'adresse au technicien N1-N2. Toutes les commandes existent aussi dans l'interface graphique
(lancer l'exe sans argument). Options communes : `--out <dossier>`, `--lang fr|en`, `--json`
(résultat sur la sortie standard), `--quiet` (aucune sortie, pour les séquences de tâches).

## 1. Préparer la clé

Copier le contenu de `dist/windows-amd64/` sur une clé USB ou un partage (même disposition que
Géomètre : la console à la racine, les outils dans `outils\`) :

```
etabli.exe             console
outils\                baluchon.exe, equerre.exe, purge.exe
                       + loupe.exe (suite Casse, dépôt loupe) pour les scénarios « poste lent » et « ticket récurrent »
                       + facultatif : cdb.exe (Debugging Tools), outils officiels des éditeurs
                       (MCPR.exe, avastclear.exe, SaRAcmd.exe…), jamais téléchargés par la suite
outils\vendors.exemple.yaml
                       base de signatures de Purge : la renommer vendors.yaml pour la modifier
                       (elle remplace alors la base embarquée)
profils\               profils Équerre (exemples à adapter)
```

Les rapports sont écrits dans `rapports\` à la racine (à côté d'`etabli.exe`, même quand l'outil est
lancé depuis `outils\`), ou dans `%LOCALAPPDATA%\Etabli\rapports` si ce dossier n'est pas inscriptible.
Les dossiers d'intervention de la console vont dans `interventions\`. Chaque interface garde ses
données WebView2 dans `outils\<outil>-data\` (`etabli-data\` pour la console). Les outils restent
utilisables seuls : `outils\equerre.exe` sans argument ouvre son interface.

**SmartScreen / EDR** : les exes ne sont pas signés. Débloquer le fichier (Propriétés > Débloquer) ou
prévoir une exclusion ; la signature de code reste à mettre en place (question ouverte du cadrage).

## 2. Console Établi

Depuis la réorganisation des suites, `etabli.exe` est l'**édition Intervention** du moteur de console
commun aux trois suites (celui de Géomètre) : onglets Bilans, Cibles, Lancement, Résultats, Dossiers,
Outils. Diagnostic **local** par défaut (Incident, Collecte forensic du parc et Chasse aux IOC acceptent des cibles
distantes, en parallèle).

| Bilan (un clic) | Étapes | Écrit sur le poste ? |
|---|---|---|
| Remplacement de poste | Baluchon (détection) → Équerre (conformité) | non |
| Réinstallation | Baluchon (détection) → Équerre (conformité) | non |
| Remise d'un poste recyclé | Purge simulation « poste recyclé » → Équerre (conformité, PV) | non |
| Nettoyage | Cadastre (analyse + sélection) → Purge simulation de cette sélection | non |
| Incident | Scellé (en premier) → Tamis 5 min → Aplomb → Relevé | non (collecte) |
| Collecte forensic du parc | Scellé sur chaque poste (destinataires age de la configuration) | non (collecte) |
| Préparation de réinstallation | Calque (relevé) → Baluchon (détection) | non (secrets chiffrés seulement) |
| Poste standard | Assise (simulation du kit) → Équerre (conformité) | non |
| Durcissement (simulation) | Aplomb → Étau (plan à partir du rapport Aplomb de l'étape précédente) | non |
| Chasse aux IOC | Furet (`--param furet.ioc=… --param furet.regles=… --param furet.chemins=…`) | non |
| Inventaire avant effacement | Rabot (disques, méthodes) — jamais d'effacement depuis la console | non |
| Migration de serveur de fichiers | Brouette (`--param brouette.source=\\SRV-OLD`) | non |

```bat
etabli run --profile nettoyage --target local
etabli profiles      etabli tools --verify      etabli dossiers      etabli launch
```

Les outils doivent être dans la disposition du bundle (`outils\manifest.json`, `outils\amd64\*.exe`) ;
un outil d'une autre suite présent (Cadastre, Tamis, Aplomb, Relevé…) est utilisé.

### Interventions guidées (en plusieurs étapes)

Les opérations qui **modifient** le poste et s'étalent sur plusieurs sessions restent dans les
interventions guidées : onglet Outils → « Interventions guidées », ou `etabli interventions`
(sans argument : leur fenêtre ; `etabli interventions help`) :

| Scénario | Étapes |
|---|---|
| Remplacement de poste | Ancien PC : Baluchon capture → nouveau PC : Équerre → Baluchon restaure → Équerre final → PV |
| Poste lent / instable | Loupe → simulation des actions Purge proposées → exécution confirmée → redémarrage → Loupe de contrôle → comparaison |
| Réinstallation | Baluchon capture → réinstallation (hors outil) → Équerre → Baluchon restaure |
| Remise d'un poste recyclé | Purge « poste recyclé » (simulation puis exécution confirmée) → Équerre → PV |
| Nettoyage | Cadastre (analyse, sélection exportée) → Purge `plan --cadastre selection.json` → exécution confirmée |
| Ticket récurrent | Loupe + Purge en simulation → fiche ticket |

Une intervention vit dans un **dossier d'intervention** (par défaut `interventions\<date>_<scénario>`
à côté de la console) : `intervention.json` garde l'état, chaque étape a son sous-dossier
`NN-outil-étape\`. Pour continuer sur un autre poste (remplacement) ou après un redémarrage :
**Reprendre une intervention** et choisir ce dossier.

Les étapes qui modifient le poste (restauration Baluchon, exécution Purge) exigent de cocher la
confirmation après lecture du rapport de simulation de l'étape précédente. `purge apply` demande
l'élévation UAC si la console n'est pas administrateur.

**Livrables** (bouton « Générer les livrables » ou `etabli interventions deliver <dossier>`) :
- `ticket.html` et `ticket.md` (à coller dans GLPI, Jira SM, Zendesk) : symptôme, constats, actions,
  avant/après ;
- `pv.html` : conformité Équerre, éléments restaurés par Baluchon, actions restant à faire,
  signatures (imprimer en PDF depuis le navigateur) ;
- `index.html` : sommaire du dossier avec un lien vers chaque rapport ;
- `manifest.json` (SHA-256 de chaque fichier) et `manifest.json.sha256`  ; `etabli interventions verify <dossier>`
  détecte toute modification.

En ligne de commande :

```bat
etabli interventions tools
etabli interventions new poste_lent E:\INT-1234 --technicien "M. Durand" --utilisateur "J. Dupont" --ticket INT-1234 --symptome "Démarrage de 4 minutes"
etabli interventions step E:\INT-1234 next   (répéter ; les étapes qui modifient le poste exigent --apply)
etabli interventions status E:\INT-1234
etabli interventions deliver E:\INT-1234
```

## 3. Loupe (suite Casse)

Loupe a rejoint la suite de dépannage **Casse** (réorganisation des suites, décembre 2026) et vit dans
son propre dépôt (`loupe`, voir son README). Les scénarios « poste lent » et « ticket récurrent » de la
console Établi l'utilisent s'il est présent dans `outils\` (bundle `suite-complete`).

## 4. Équerre (contrôle en lecture seule ; correction à part)

```bat
equerre.exe profiles                         profils disponibles (dossier profils\ + exemples embarqués)
equerre.exe validate --profile poste-hybride  vérifie un profil et affiche les contrôles résolus
equerre.exe catalog                          catalogue des 33 contrôles et de leurs paramètres
equerre.exe check --profile profils\client.yaml [--technicien X --utilisateur Y --ticket Z] [--only "reseau.*"]
equerre.exe check --profile profils\client.yaml --retry rapports\equerre_…\result.json   (relance des écarts)
equerre.exe pv --from rapports\equerre_…\result.json --utilisateur "Jean Dupont"        (PV avec signatures)
```

Profil YAML (voir `profils\*.yaml`) : `profil`, `version`, `client`, `herite` (profil parent),
`controles` (`id`, `nom`, `gravite: bloquant|avertissement|info`, paramètres, `desactive: true` pour
retirer un contrôle hérité). Verdict : **CONFORME** (0), **CONFORME AVEC RÉSERVES** (1),
**NON CONFORME** (2, au moins un écart bloquant). Un contrôle indéterminé (ex. activation Office) n'est
jamais un faux vert.

Signature d'un profil : créer `client.yaml.sha256` (`Get-FileHash client.yaml` ou `sha256sum`) ; un
profil modifié depuis est refusé (code 3). Les empreintes de toute la chaîne d'héritage figurent dans le
PV. L'onglet « Éditeur de profils » de l'interface lit et écrit le même YAML.

**Mode correction** (commande distincte, `check` reste en lecture seule) :

```bat
equerre.exe fix --from rapports\equerre_…\result.json [--only reg-uac,parefeu]          simulation
equerre.exe fix --from rapports\equerre_…\result.json --apply                          applique (point de restauration, avant.reg)
equerre.exe check --profile profils\client.yaml --retry rapports\equerre_…\result.json  le PV ne change qu'ici
equerre.exe undo rapports\equerre_fix_… --apply                                          remet l'état antérieur
```

Corrections typées : `perso.registre` (opérateurs `egal`, `min`, `absent` ; type de la valeur existante conservé),
`perso.service` (démarrage, état), `agents.service` (agent présent mais arrêté : démarré, réactivé s'il était désactivé),
`securite.parefeu` (stratégie locale, refus si une GPO l'impose). Le reste est listé « à corriger manuellement ».
Le résultat doit concerner le poste courant.

Bibliothèque d'agents (`agent:` dans `agents.service`) : defender, defender-atp, intune-ime,
sentinelone, crowdstrike, nable-ncentral, nable-nsight, ninjaone, datto-rmm, forticlient, sophos, eset,
glpi-agent, ocs-agent.

## 5. Purge (écrit sur le poste)

```bat
purge.exe plan --profile prudent|standard|poste-recycle [--days 90] [--exclude adm-local,svc-x] [--select "cache.*"]
purge.exe apply --plan rapports\purge_…\plan.json --apply [--no-restore-point] [--scope user|admin]
purge.exe history
purge.exe undo <id> --apply
purge.exe trash list | restore <id> --apply | delete <id> --apply | purge-expired --apply
```

- **Profils** : inactifs depuis N jours (date de déchargement du profil, repli sur `NTUSER.DAT`),
  corrompus (`SID.bak` : réparation guidée), clés sans dossier, dossiers sans clé, comptes supprimés.
  Exclus d'office : profils chargés, spéciaux, utilisateur courant, `--exclude`. Le dossier part dans la
  corbeille (`C:\ProgramData\Purge\Corbeille`, 7 jours) et les clés sont exportées : `purge undo`
  remet tout en place.
- **Résidus** : 10 éditeurs d'antivirus + Office. Les traces noyau (pilotes, minifiltres, WFP) ne sont
  jamais supprimées à la main : poser l'outil officiel de l'éditeur dans `outils\` (Purge l'indique).
  Puis nettoyage des seuls restes non noyau (dossiers, clés, tâches, entrées de désinstallation,
  SecurityCenter2 fantôme). Génériques : entrées de désinstallation, tâches et services orphelins,
  dossiers d'éditeur vides.
- **Caches** : temporaires et rapports WER anciens, Optimisation de la distribution, icônes, polices,
  Windows Update (renommage réversible), Store, DISM + SFC, Windows.old (poste recyclé, irréversible).

Un point de restauration est créé avant toute action de risque moyen ou élevé ; s'il est impossible,
rien n'est exécuté sans `--no-restore-point`. Code 5 si un redémarrage est requis.

## 6. Baluchon

```bat
baluchon.exe detect                          ce qui peut être capturé, tailles, applications ouvertes
baluchon.exe capture --dest E:\ [--items folders,browsers,wifi] [--folders D:\Projets] [--split-go 3] [--team-key age1…]
baluchon.exe inspect E:\PC_user_2026-11-30.baluchon            résumé en clair, sans phrase de passe
baluchon.exe verify E:\PC_user_2026-11-30.baluchon             intégrité complète
baluchon.exe restore E:\PC_user_2026-11-30.baluchon [--user jean.dupont] [--conflict rename|keep|overwrite] [--close-apps] [--apply]
```

Phrase de passe obligatoire (8 caractères minimum) : `--passphrase-file`, variable
`BALUCHON_PASSPHRASE` ou `--passphrase-stdin` ; l'interface la demande et ne l'enregistre jamais.
Clé d'équipe (`--team-key`, clé publique age) : la phrase de passe est mise sous séquestre ;
`--identity cle-equipe.txt` ouvre l'archive sans la phrase.

Catégories : favoris Edge/Chrome/Brave (fusion dans « Importés de <poste> », export HTML sur le
Bureau) et Firefox, extensions et réglages Edge/Chrome/Brave (actions manuelles avec lien du store),
profil Firefox complet hors caches (option, restauré comme profil supplémentaire), signatures Outlook, Wi-Fi (clés en clair seulement en administrateur, uniquement
dans l'archive chiffrée), lecteurs réseau, imprimantes réseau (locales listées), clés SSH (droits
restreints), VPN Windows, OpenVPN, WireGuard (exports ZIP), FortiClient, Cisco Secure Client, dossiers
connus (Bureau, Documents, Images, Téléchargements, Vidéos, Musique, résolus par GUID) et dossiers
choisis, confort (fond d'écran, dictionnaires et modèles Office cochés par défaut ; épingles, accès
rapide en option).

Exclus volontairement : mots de passe des navigateurs, applications et licences, `.ost`, temporaires,
caches, dossiers synchronisés par OneDrive (option `--include-onedrive`), fichiers de plus de 4 Go
(option `--max-file-go`).

Restauration : toujours simulée d'abord (réécriture `C:\Users\ancien` → `C:\Users\nouveau`, conflits,
serveurs injoignables). Un fichier déjà présent est conservé et la copie restaurée renommée
`nom (Baluchon).ext`. Le rapport liste ce qui reste à faire à la main (reconnecter un compte navigateur,
importer les favoris Firefox, réépingler…). Pour un **autre profil** que celui de la session (capture
hors session, restauration vers un autre compte), lancer Baluchon en administrateur et choisir le profil.
