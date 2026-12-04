# Recette sur VM Windows — checklist

À dérouler par Maxime sur le banc Proxmox, **toujours sur snapshot** (Purge et Baluchon écrivent).
Pour chaque ligne : ✅ conforme, ⚠️ réserve (noter), ❌ anomalie (noter la commande, le code de sortie,
joindre le dossier `rapports\…`).

## 0. Banc

| VM | Rôle | Préparation |
|---|---|---|
| W11-AD | Win11 jointe au domaine | Lecteurs réseau, imprimante partagée, GPO avec script de session lent (`Start-Sleep 20`), BitLocker + sauvegarde AD |
| W11-ENTRA | Win11 Entra ID + Intune | Inscription MDM, Windows LAPS, OneDrive actif (Documents redirigés) |
| W10-SALE | Win10 22H2 « sale » | 3 profils dont un inactif (changer la date système ou copier un vieux profil), un `SID.bak` (renommer la clé ProfileList d'un profil de test), restes McAfee/Avast désinstallés, `Windows.old`, service et tâche vers un exe supprimé |

Copier `dist\windows-amd64\` dans `C:\Etabli\` (ou sur une clé) : `etabli.exe` à la racine, les outils dans `outils\`. Les commandes ci-dessous se lancent depuis `C:\Etabli\outils\` (sauf `etabli`). Snapshot « avant recette ».

## 1. Généralités (chaque outil)

- [ ] `<outil>.exe --contract` renvoie un JSON `"contract": "etabli/1"` avec les commandes.
- [ ] Double-clic : l'interface s'ouvre (la console noire disparaît aussitôt), en français ; le
      sélecteur passe en anglais et revient.
- [ ] Depuis `cmd` : `<outil>.exe --help` affiche l'aide ; `echo %ERRORLEVEL%` correspond au contrat.
- [ ] Utilisateur standard : badge « Utilisateur standard », bouton « Relancer en administrateur »
      → invite UAC → relance élevée.
- [ ] Chaque dossier de sortie contient `manifest.json`, `result.json`, `report.html`, `ticket.md` ;
      `report.html` s'ouvre hors ligne (aucune ressource externe) et s'imprime proprement.
- [ ] Aucun dossier créé hors `--out` et `<outil>-data\` (sauf Purge : `C:\ProgramData\Purge`).
- [ ] Aucun accès réseau sortant pendant les exécutions (pare-feu en journalisation), hormis : test SMB
      des lecteurs réseau (Loupe, Baluchon), DNS/DC/heure (Équerre), recherche WUA si `maj.manquantes`.

## 2. Loupe

Loupe a rejoint la suite Casse et son propre dépôt : sa recette est dans `loupe/docs/RECETTE.md`.
Pour les scénarios de la console ci-dessous, copier `loupe.exe` dans `outils\`.

## 3. Équerre

- [ ] `equerre validate --profile poste-hybride` : chaîne d'héritage et empreintes affichées.
- [ ] W11-AD avec `poste-hybride.yaml` adapté (domaine, OU, imprimante, nom d'hôte) : verdict
      cohérent ; chaque contrôle vérifié à la main au moins une fois :
  - [ ] jonction (`dsregcmd /status`), OU, canal sécurisé (`Test-ComputerSecureChannel`)
  - [ ] Windows activé / édition ; Office : canal, architecture, activation (indéterminé si non lisible)
  - [ ] agent RMM : arrêter le service → écart bloquant ; noms de service de la bibliothèque à confirmer
  - [ ] antivirus actif et à jour (Defender, puis un AV tiers si disponible)
  - [ ] DNS internes + SRV du domaine, DC joignable, écart d'heure (`w32tm /stripchart`)
  - [ ] proxy utilisateur / WinHTTP (`netsh winhttp set proxy x:3128` → écart)
  - [ ] imprimantes attendues et imprimante par défaut
  - [ ] build/UBR, dernière mise à jour, redémarrage en attente (installer une MAJ sans redémarrer)
  - [ ] BitLocker + sauvegarde AD (journal BitLocker Management, événement 784) / Entra (845)
  - [ ] Secure Boot, TPM 2.0, administrateurs locaux (ajouter un compte → écart), LAPS, pare-feu
        (désactiver le profil public → écart bloquant)
  - [ ] périphérique en erreur (désactiver un pilote), disque libre, RAM
  - [ ] logiciels présents/interdits (installer CCleaner → écart)
  - [ ] perso : registre, fichier, service, script PowerShell
- [ ] W11-ENTRA avec `poste-entra.yaml` : jonction Entra, MDM, LAPS Windows, sauvegarde Entra.
- [ ] `--retry` ne relance que les écarts ; le PV final fusionne les résultats.
- [ ] `equerre pv --from … --utilisateur … --ticket …` : PV avec signatures, imprimable en PDF.
- [ ] Profil signé (`.sha256`) accepté ; modifié → refus code 3.
- [ ] Éditeur de profils : ouvrir un exemple, ajouter un contrôle, enregistrer, `validate` OK.
- [ ] Code de sortie exploité en fin de séquence MDT/Autopilot (ou tâche planifiée) : 0/1/2.
- [ ] `fix --from` sur un poste en écart (valeur de registre, Spooler à désactiver, agent arrêté, pare-feu public coupé) :
      simulation sans écriture, puis `--apply` : point de restauration, `avant.reg`, `etat-avant.json` ; services
      réellement arrêtés/démarrés (attente ≤ 30 s) ; pare-feu réactivé sans redémarrage (`Get-NetFirewallProfile`).
- [ ] Pare-feu imposé par GPO : correction refusée (manuelle). Résultat d'un autre poste : refus code 3.
- [ ] `check --retry` après correction : PV conforme sur les points corrigés. `undo --apply` : état antérieur exact.

## 4. Purge (snapshot obligatoire)

- [ ] W10-SALE : `purge plan --profile standard` : profil inactif, `SID.bak`, clé sans dossier,
      dossier sans clé, restes McAfee/Avast (outil officiel absent signalé, traces noyau listées),
      entrée de désinstallation orpheline, tâche/service orphelins, caches ; rien n'est modifié.
- [ ] Profil chargé (utilisateur connecté en changement rapide) et utilisateur courant jamais proposés.
- [ ] GUI non élevée : cocher un profil inactif + cache temp → Exécuter → **une** invite UAC → point de
      restauration créé (vérifier `rstrui`) → profil dans `C:\ProgramData\Purge\Corbeille\…`, clés
      exportées dans `artefacts\reg\`.
- [ ] Historique → Annuler la suppression du profil → dossier et clés `ProfileList`/`ProfileGuid`
      restaurés ; l'utilisateur ouvre sa session normalement.
- [ ] Réparation `SID.bak` → redémarrage → l'utilisateur retrouve son profil (plus de profil temporaire).
- [ ] Cache Windows Update : `SoftwareDistribution.purge-…` créé, services relancés, une recherche WU
      fonctionne ; annulation possible.
- [ ] Icônes : Explorateur relancé ; polices : code 8 (redémarrage requis, contrat v2).
- [ ] DISM + SFC : durée affichée, résumé dans le journal.
- [ ] Outil officiel (ex. `avastclear.exe` dans `outils\`) : lancé depuis l'action, redémarrage demandé.
- [ ] Protection système désactivée : exécution refusée sans la case « continuer sans point de
      restauration » ; avec la case, exécution et mention dans le rapport.
- [ ] Poste recyclé : tous les profils de l'ancien utilisateur, archives `.baluchon`, Windows.old
      (taille affichée, irréversible).
- [ ] Corbeille : restaurer, supprimer définitivement, `purge-expired` après 7 jours (avancer l'horloge).
- [ ] **Sélection Cadastre** (réorganisation) : dans Cadastre, cocher `temp` 🟢 et un élément 🟠 → *Exporter pour
      Purge* (case orange cochée) → dans Purge, *Importer une sélection Cadastre…* → seules les actions « Sélection
      Cadastre » sont cochées → Exécuter → éléments dans la corbeille de Purge (ou supprimés en mode définitif) ;
      modifier un fichier entre l'export et l'exécution : il est écarté (« modifié depuis l'analyse »).
- [ ] Action officielle exportée par Cadastre (cache Windows Update) : arrêt des services, vidage, redémarrage,
      point de restauration créé avant.
- [ ] `suite run --profile simulation --params {"selection_cadastre": "…"}` : plan produit, rien modifié ;
      `--profile application` sans `apply: true` : simulation seulement.

## 5. Baluchon

- [ ] W11-AD (ancien poste), session de l'utilisateur, Edge et Outlook ouverts : `detect` liste les
      catégories, tailles, applications ouvertes, clé SSH non protégée.
- [ ] Capture GUI vers une clé USB (FAT32 : scission 3 Go si > 4 Go), phrase de passe saisie deux
      fois ; archive `POSTE_utilisateur_date.baluchon` ; `inspect` lisible sans phrase de passe ;
      aucun secret Wi-Fi lisible dans le fichier (`findstr /m keyMaterial` négatif).
- [ ] Capture en administrateur d'un **autre** profil hors session (ruche chargée puis déchargée,
      fichiers verrouillés lus via VSS).
- [ ] `verify` avec la bonne et une mauvaise phrase ; archive altérée (un octet modifié) → refus.
- [ ] Clé d'équipe : capture `--team-key`, restauration `--identity`.
- [ ] W11-ENTRA (nouveau poste, autre nom d'utilisateur, Windows en anglais si possible) : simulation →
      chemins réécrits, conflits annoncés, serveurs injoignables signalés ; aucun fichier écrit.
- [ ] Restauration : documents dans les dossiers connus (même redirigés vers OneDrive), favoris Edge
      fusionnés dans « Importés de … » (Edge fermé automatiquement), HTML de secours sur le Bureau,
      Firefox (backup + action manuelle), signatures et signature par défaut Outlook, Wi-Fi
      (connexion automatique), lecteurs réseau, imprimantes réseau, `.ssh` avec ACL restreintes
      (`icacls`), VPN Windows, fond d'écran, modèles et dictionnaires Office.
- [ ] Restauration vers un autre compte (administrateur) : lecteurs écrits dans sa ruche, imprimantes
      en action manuelle.
- [ ] Rapport : « Reste à faire à la main » exploitable par un N1.
- [ ] Extensions Edge/Chrome (`Preferences` et `Secure Preferences`, profils multiples) : une action manuelle par
      extension avec le lien du store, pages de démarrage et moteur de recherche ; composants intégrés absents.
- [ ] Profil Firefox complet (catégorie confort cochée à la main), Firefox ouvert à la capture (fichiers verrouillés
      lus via VSS) : restauré en `Profiles\<profil>.baluchon`, section ajoutée à `profiles.ini` (copie `.baluchon.bak`),
      `about:profiles` → lancer le profil : extensions, mots de passe (sans mot de passe principal) et réglages présents.

## 6. Console Établi (édition Intervention du moteur commun)

Bundle `etabli-suite` (ou `suite-complete` pour Incident et Nettoyage) extrait dans `C:\Etabli\`.

- [ ] Double-clic : fenêtre « Établi · Intervention » (accent brun), console noire masquée ; FR / NL / EN.
- [ ] Onglet Outils : Baluchon, Équerre, Purge, Scellé ; outils d'autres suites présents marqués ; section « Hors bilan » : Interventions guidées, Feuillet.
- [ ] Bilan « Remise d'un poste recyclé » sur W10-SALE : Purge simulation (profils inactifs proposés, rien supprimé), Équerre + PV dans le dossier d'intervention.
- [ ] Bilan « Nettoyage » : `cadastre-selection.json` dans `machines\<poste>\cadastre\`, Purge simule cette sélection (journal de la console : paramètre `selection_cadastre`) ; rien supprimé.
- [ ] Bilan « Incident » (bundle `suite-complete`) : Scellé en premier, puis Tamis 5 min, Aplomb, Relevé ; avertissement d'empreinte forensic.
- [ ] Cible distante sur un autre bilan : bloqué « Le distant est désactivé dans cette console ».
- [ ] Interventions guidées (bouton ou `etabli interventions`) : scénario « Remplacement de poste » sur clé : capture sur W11-AD, reprise sur W11-ENTRA, Équerre, restauration, Équerre final, livrables.
- [ ] Scénario « Poste lent » sur W10-SALE (`loupe.exe` dans `outils\amd64\`) : propositions Purge, exécution confirmée (UAC), redémarrage, reprise, Loupe de contrôle, comparaison.
- [ ] Scénarios « Réinstallation », « Poste recyclé », « Ticket récurrent » ; livrables (fiche ticket, PV PDF, `index.html`, `etabli interventions verify`).
- [ ] Mêmes scénarios en CLI (`etabli interventions new`, `step … next`, `deliver`).

## 7. Clôture

- [ ] Revenir au snapshot « avant recette » de chaque VM.
- [ ] Remonter les anomalies avec la commande, le code de sortie et le dossier de sortie zippé.
