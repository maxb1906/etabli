---
projet: Équerre
type: outil
suite: "[[Etabli/Structure projet|Établi]]"
statut: cadrage
date: 2026-11-30
stack: Go + Wails (GUI + CLI)
licence: GPL-3.0
langues: [fr, en]
ecrit_sur_le_poste: non (lecture seule)
---

# Équerre — vérification de conformité avant remise du poste

> Contrôle qu'un poste fraîchement installé respecte le cahier des charges **avant** de le remettre à l'utilisateur, et produit un PV de recette.

## 1. Objectifs
- Transformer le cahier des charges d'un client ou d'un master en **profil YAML versionné**.
- Vérifier le poste en moins d'une minute : vert, orange ou rouge par contrôle, et verdict global.
- Fournir un **PV de remise** imprimable, et un code de sortie exploitable en fin de séquence MDT, SCCM, Autopilot ou RMM.

## 2. Hors périmètre
- Corriger les écarts (lecture seule ; l'écran indique la commande ou la procédure de correction)
- Audit de sécurité approfondi (c'est le rôle d'[[Aplomb]])
- Gestion des profils côté serveur (fichiers YAML dans un dépôt git, c'est tout)

## 3. Catalogue de contrôles (v1 complète)

| Famille | Contrôle | Source |
|---|---|---|
| **Identité** | Nom d'hôte conforme à une regex (ex. `^PC-[A-Z]{3}-\d{4}$`) | API |
| | Jonction domaine AD / Entra ID / hybride / groupe de travail, selon l'attendu | `dsregcmd /status` (`DomainJoined`, `AzureAdJoined`), `NetGetJoinInformation` |
| | OU attendue (AD) | DN de l'ordinateur via LDAP / `GetComputerObjectName` |
| | Inscription MDM Intune | `dsregcmd` + `HKLM\SOFTWARE\Microsoft\Enrollments` |
| | Canal sécurisé avec le domaine | `NetLogon` / test du secure channel |
| **Licences** | Windows activé, édition attendue (Pro/Enterprise) | WMI `SoftwareLicensingProduct` (`LicenseStatus = 1`) |
| | Office activé | Microsoft 365 Apps : config Click-to-Run + état de licence (vNext) ; volume : `ospp.vbs /dstatus` |
| | Version, canal et architecture d'Office | `HKLM\SOFTWARE\Microsoft\Office\ClickToRun\Configuration` |
| **Agents obligatoires** | Présent, service en cours d'exécution, version minimale | Services + registre Uninstall + fichiers ; règles par agent |
| | Antivirus actif et à jour | `root\SecurityCenter2\AntiVirusProduct` (postes clients) ; Defender : `MSFT_MpComputerStatus` |
| | Client VPN, agent RMM, EDR, agent d'inventaire | Définitions dans le profil (nom de service, chemin, version min) |
| **Réseau** | Résolution DNS interne | Noms à résoudre listés dans le profil + `_ldap._tcp.dc._msdcs.<domaine>` (SRV) |
| | Contrôleur de domaine joignable, synchro de l'heure | `nltest /dsgetdc`, `w32tm /query /status`, écart < N s |
| | Proxy / PAC conformes | WinHTTP + paramètres utilisateur |
| **Impression** | Imprimantes attendues présentes, imprimante par défaut | Spooler / `EnumPrinters` |
| **Mises à jour** | Build et UBR ≥ minimum du profil | `CurrentBuild` + `UBR` |
| | Dernière installation de mises à jour < N jours, aucun redémarrage en attente | WUA (`IUpdateSearcher` historique), clés `RebootRequired` / `PendingFileRenameOperations` |
| | Mises à jour manquantes (option, lent) | Recherche WUA en ligne |
| **Sécurité de base** | BitLocker actif sur C:, clé sauvegardée (AD / Entra) | `Win32_EncryptableVolume`, `manage-bde` |
| | Secure Boot, TPM 2.0 | `Confirm-SecureBootUEFI` équivalent, `Win32_Tpm` |
| | Comptes admin locaux attendus uniquement, LAPS actif | Groupe Administrateurs, stratégie LAPS (Windows LAPS / legacy) |
| | Pare-feu actif sur les trois profils | API pare-feu |
| **Matériel / pilotes** | Aucun périphérique en erreur | `Win32_PnPEntity` (`ConfigManagerErrorCode ≠ 0`) |
| | Espace disque libre ≥ N Go, RAM ≥ attendu | API |
| **Applications** | Logiciels attendus présents (version min), logiciels interdits absents | Uninstall (HKLM/HKCU, Wow6432), Appx |
| **Personnalisé** | Clé registre = valeur, fichier présent, service dans un état donné, script PowerShell renvoyant 0 | Types génériques du moteur |

## 4. Profils YAML
```yaml
profil: "Client ACME — poste standard"
version: 3
herite: base-entreprise.yaml        # héritage pour éviter la duplication
controles:
  - id: identite.hostname
    regle: { regex: "^ACME-PC-\\d{4}$" }
    gravite: bloquant
  - id: identite.jonction
    attendu: hybride                 # ad | entra | hybride | workgroup
  - id: agents.service
    nom: "Agent RMM"
    service: "AdvancedMonitoringAgent"
    version_min: "4.2"
    gravite: bloquant
  - id: reseau.dns
    noms: [intranet.acme.local, fs01.acme.local]
  - id: maj.build_min
    build: 26100
    ubr_min: 2605
    gravite: avertissement
  - id: perso.registre
    cle: 'HKLM\SOFTWARE\ACME\Master'
    valeur: Version
    attendu: "2026.11"
```
- Gravités : `bloquant` (PV refusé), `avertissement`, `info`
- Profils signés possibles (SHA-256 dans le PV) pour prouver quel cahier des charges a été appliqué
- Éditeur de profils dans la GUI (formulaire), mais le YAML reste la source de vérité

## 5. Parcours
1. Choisir le profil (liste locale, ou fichier passé en `--profile`)
2. Lancer → progression contrôle par contrôle (en parallèle quand c'est possible)
3. Résultat : verdict global **CONFORME / CONFORME AVEC RÉSERVES / NON CONFORME**, liste des écarts avec la correction suggérée
4. Relancer seulement les contrôles en échec après correction
5. Générer le PV (nom du technicien, utilisateur destinataire, n° de ticket, signatures)

## 6. Architecture
```
equerre/
  cmd/equerre/
  internal/engine/      # chargement YAML, héritage, exécution parallèle, verdict
  internal/checks/      # un paquet par famille, interface Check
      identity/ licensing/ agents/ network/ printing/ updates/ security/ hardware/ apps/ custom/
  internal/profiles/    # schéma JSON du YAML, validation, signature
  internal/pv/          # gabarit du PV
  profiles/examples/    # base-entreprise.yaml, poste-entra.yaml, poste-hybride.yaml
  frontend/
```
```go
type Check interface {
    ID() string
    Run(ctx Context, params map[string]any) Result // Status: pass|warn|fail|skip|error, Evidence, Remediation
}
```

## 7. Livrables
- **PV de remise** (HTML imprimable en PDF), avec en-tête client, profil et version, verdict, tableau des contrôles, preuves, signatures
- `result.json` selon le contrat de la suite, et code de sortie 0 / 1 / 2
- Mode `--quiet` pour les séquences de tâches (aucune fenêtre, résultats dans `--out`)

## 8. Risques
| Risque | Parade |
|---|---|
| L'activation d'Office est complexe à lire (abonnement, appareil, activation partagée) | Module dédié, testé sur chaque mode ; statut « indéterminé » plutôt qu'un faux vert |
| SecurityCenter2 absent sur Windows Server | Repli sur les services et Defender ; contrôle marqué « non applicable » |
| Recherche WUA en ligne lente | Désactivée par défaut, contrôle de build/UBR à la place |
| Les profils dérivent entre clients | Héritage + versionnement git + version du profil dans le PV |

## 9. Questions ouvertes
- [ ] Faut-il un mode « recette continue » (relance planifiée, détection de dérive) ou rester ponctuel ?
- [ ] Format PDF natif ou seulement HTML imprimable ?
- [ ] Bibliothèque de définitions d'agents courants (Defender, SentinelOne, CrowdStrike, N-able, NinjaOne, Datto, FortiClient…) fournie d'office ?
