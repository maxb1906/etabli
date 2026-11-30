---
projet: Baluchon
type: outil
suite: "[[Etabli/Structure projet|Établi]]"
statut: cadrage
date: 2026-11-30
stack: Go + Wails (GUI + CLI)
licence: GPL-3.0
langues: [fr, en]
ecrit_sur_le_poste: oui (restauration)
---

# Baluchon — capture et restauration de profil utilisateur

> Sauvegarde sélective et rapide de l'environnement d'un utilisateur avant un changement de poste ou une réinstallation, puis restauration propre sur la nouvelle machine.

## 1. Objectifs
- Capturer en quelques minutes ce qui fait « le poste de l'utilisateur », hors applications.
- Produire **une archive unique, chiffrée et vérifiable** (`.baluchon`) transportable sur clé USB, partage réseau ou NAS.
- Restaurer sur un autre poste, **même si le nom d'utilisateur, le SID, le domaine ou la langue de Windows changent**.
- Simulation de la restauration, avec rapport de ce qui a été restauré, ignoré ou en échec.

## 2. Hors périmètre (non-objectifs)
- Migrer des **applications** ou leurs licences (on s'appuie sur [[Relevé]] pour l'inventaire, pas pour l'installation).
- Migrer les **mots de passe navigateur** : ils sont chiffrés par DPAPI et liés au profil. On les exclut volontairement et le rapport recommande la synchro du compte navigateur ou l'export manuel par l'utilisateur.
- Remplacer USMT pour des migrations de masse en ligne de commande (USMT reste la référence ; Baluchon vise l'intervention unitaire, guidée et lisible).
- Copier les données déjà synchronisées par OneDrive (détectées et sautées par défaut).

## 3. Catalogue de capture (v1 complète)

| Catégorie | Source | Restauration | Remarques |
|---|---|---|---|
| **Favoris Edge / Chrome / Brave** | `%LOCALAPPDATA%\<éditeur>\User Data\<profil>\Bookmarks` (JSON) | Fusion dans le profil cible (navigateur fermé) + export HTML de secours | Tous les profils navigateur détectés |
| **Favoris Firefox** | `bookmarkbackups\*.jsonlz4` du profil | Export HTML importable + copie du backup | `places.sqlite` verrouillé si Firefox ouvert |
| **Signatures Outlook** | `%APPDATA%\Microsoft\Signatures` (htm/rtf/txt + dossiers d'images) | Copie + signature par défaut (clé `MailSettings`) | Le nouvel Outlook stocke les signatures dans le cloud : détecté et signalé |
| **Profils Wi-Fi** | API WLAN (`WlanGetProfile`, clé en clair si admin) | `WlanSetProfile` | Clés stockées uniquement dans l'archive chiffrée ; profils 802.1X : config seule, sans secrets |
| **Lecteurs réseau** | `HKCU\Network\<lettre>` + connexions actives | `WNetAddConnection2` en persistant | Chemins UNC vérifiés joignables en simulation |
| **Imprimantes** | Connexions réseau `HKCU\Printers\Connections`, imprimante par défaut | `AddPrinterConnection` + `SetDefaultPrinter` | Imprimantes locales/USB : listées seulement (pilote requis) |
| **Clés SSH** | `%USERPROFILE%\.ssh` (clés, `config`, `known_hosts`) | Copie + **ACL restreintes** à l'utilisateur cible | Avertissement sur les clés privées non protégées par phrase de passe |
| **VPN Windows** | `%APPDATA%\Microsoft\Network\Connections\Pbk\rasphone.pbk` | Copie / fusion du `.pbk` | Pas les identifiants |
| **VPN tiers** | Greffons : OpenVPN (`config`), WireGuard (tunnels exportés), FortiClient, Cisco Secure Client (profils XML) | Selon greffon | Architecture de greffons (cf. §6) |
| **Dossiers utilisateur** | Known Folders (Bureau, Documents, Images, Téléchargements, Vidéos, Musique) + dossiers choisis | Copie vers les Known Folders cibles (même redirigés) | Exclusions par défaut : `*.ost`, `*.tmp`, caches, `node_modules`, > N Go sur confirmation |
| **Confort** (optionnel) | Fond d'écran, épingles barre des tâches, dictionnaires Office, modèles Office, `Normal.dotm`, Quick Access | Copie / clé registre | Coché par défaut pour fond d'écran, dictionnaires et modèles |

Chaque élément capturé apparaît dans le **manifeste** avec sa taille, son SHA-256, sa source et la méthode de restauration.

## 4. Parcours

### Capture (ancien poste)
1. Détection : utilisateur courant ou **profil hors session** (admin : `reg load` du `NTUSER.DAT`, copie via VSS des fichiers verrouillés)
2. Écran de sélection (cases par catégorie, taille estimée, temps estimé)
3. Fermeture assistée des navigateurs et d'Outlook si nécessaire
4. Copie parallélisée, avec VSS si admin, pour les fichiers ouverts
5. Chiffrement + manifeste + vérification d'intégrité → `NOM-POSTE_utilisateur_2026-11-30.baluchon`

### Restauration (nouveau poste)
1. Ouverture de l'archive (phrase de passe) + vérification SHA-256
2. Choix de l'utilisateur cible (courant, ou autre profil existant si admin)
3. **Simulation** : réécriture des chemins (`C:\Users\jdupont` → `C:\Users\jean.dupont`), conflits (fichier déjà présent : garder / écraser / renommer), UNC injoignables, imprimantes introuvables
4. Confirmation → application → **rapport de restauration**, plus les actions manuelles restantes (ex. « reconnecter le compte Chrome »)

## 5. Format `.baluchon`
- Conteneur : tar + compression zstd, en flux (pas de limite de 4 Go façon ZIP)
- Chiffrement : **age** (`filippo.io/age`), avec phrase de passe (scrypt) ou clé publique de l'équipe support
- `manifest.json` en clair, signé, sans données sensibles (pour savoir ce que contient l'archive sans la déchiffrer)
- Option « archive scindée » (morceaux de N Go) pour les clés FAT32

## 6. Architecture
```
baluchon/
  cmd/baluchon/            # point d'entrée CLI + Wails
  internal/capture/        # orchestrateur, planification, estimation
  internal/restore/        # simulation, réécriture des chemins, conflits
  internal/archive/        # tar+zstd+age, manifeste, scission
  internal/items/          # un paquet par catégorie, interface commune :
      browser/ outlook/ wifi/ netdrives/ printers/ ssh/ vpn/ folders/ comfort/
  internal/vss/            # cliché instantané (admin)
  internal/hive/           # chargement de ruches hors session
  frontend/                # UI Wails
```
Interface d'un élément :
```go
type Item interface {
    ID() string
    Detect(ctx Context) ([]Entry, error)        // quoi, combien, quelle taille
    Capture(ctx Context, w ArchiveWriter) error
    PlanRestore(ctx Context, r ArchiveReader) (Plan, error) // simulation
    Restore(ctx Context, p Plan) (Result, error)
}
```
Les greffons VPN tiers et les applis métier s'ajoutent sans toucher au cœur.

## 7. Sécurité
- L'archive contient des secrets (clés Wi-Fi, clés SSH) : **chiffrement obligatoire**, pas d'option « sans mot de passe »
- Les fichiers temporaires restent en mémoire ou dans un dossier temporaire aux ACL restreintes, nettoyé à la fin
- Les ACL sont posées pour l'utilisateur cible à la restauration (`.ssh` notamment)
- Le journal ne contient ni clés ni mots de passe

## 8. Livrables
- `report.html` de capture et de restauration (ce qui est passé, ce qui reste à faire à la main)
- `result.json` selon le contrat [[Etabli/Structure projet|Établi]]
- Section « Baluchon » du PV de remise

## 9. Risques
| Risque | Parade |
|---|---|
| Fichiers verrouillés (OST, navigateur ouvert) | VSS en admin, fermeture assistée, exclusion des OST (reconstruits par Outlook) |
| Changement de nom d'utilisateur ou de domaine | Moteur de réécriture des chemins + simulation |
| Volumes énormes (Téléchargements de 200 Go) | Estimation préalable, seuils, exclusions, rapport des gros dossiers |
| Formats navigateur qui évoluent | Fusion JSON tolérante + export HTML systématique en secours |
| Restauration sur Windows d'une autre langue | Known Folders résolus par GUID, jamais par nom |

## 10. Questions ouvertes
- [ ] Clé publique d'équipe (age) en plus de la phrase de passe dès la v1 ?
- [ ] Mode **poste à poste par le réseau** (capture en flux directement vers le nouveau PC) en v1 ou v2 ?
- [ ] Greffons VPN tiers prioritaires : lesquels rencontres-tu le plus ?
