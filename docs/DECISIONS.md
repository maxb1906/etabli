# Décisions

Journal des choix faits pendant le développement quand le cadrage était ouvert ou ambigu.
Règle (CLAUDE.md) : option la plus prudente et la plus simple.

| Date | Sujet | Choix | Raison |
|---|---|---|---|
| 2026-11-30 | Organisation du dépôt | Racine du dépôt = `suite etabli/` ; cadrage déplacé dans `docs/cadrage/`, `CLAUDE.md` à la racine, réglages Claude dans `.claude/`. Un dossier par outil (`loupe/`, `equerre/`, `purge/`, `baluchon/`, `console/`), chacun paquet `main` + `internal/`. | `CLAUDE.md` cite `docs/cadrage/` ; Wails embarque le front depuis le dossier du paquet `main`, d'où le `main` à la racine de l'outil plutôt que `cmd/<outil>/`. |
| 2026-11-30 | Exécution | Locale uniquement en v1. | Défaut imposé. |
| 2026-11-30 | Helpdesk | Export manuel Markdown/HTML, pas d'API GLPI. | Défaut imposé. |
| 2026-11-30 | Outils tiers | Jamais téléchargés : `cdb.exe`/`kd.exe`, outils officiels des éditeurs d'antivirus et `SaRAcmd.exe` sont détectés à côté de l'exe (ou dans un sous-dossier `outils\`). | Défaut imposé (aucun appel réseau non demandé). |
| 2026-11-30 | Valeurs par défaut | Corbeille Purge 7 jours, inactivité profil 90 jours, échantillonnage Loupe désactivé (options 1 ou 5 min). | Défauts imposés. |
| 2026-11-30 | Construction | `go build -tags desktop,production` avec `CGO_ENABLED=0` (pas le CLI Wails) ; front en HTML/JS sans framework ni npm. | Compilation croisée reproductible depuis Linux ARM64, aucune dépendance npm à auditer ; même convention que Géomètre. |
| 2026-11-30 | GUI + CLI dans un même exe | Sous-système **console** ; en mode GUI lancé depuis l'Explorateur, la console créée pour le processus est détachée et masquée (`GetConsoleProcessList` = 1 → `FreeConsole`). | Les séquences MDT/SCCM/RMM et `cmd` doivent attendre le processus et lire le code de sortie et la sortie standard ; un exe `windowsgui` rend la main immédiatement dans `cmd`. Contrepartie : bref flash de console au double-clic. |
| 2026-11-30 | Enveloppe `result.json` | Alignée sur l'enveloppe Géomètre (`socle/suite`) : `tool`, `version`, `host`, `started`, `ended`, `status`, `summary` FR/EN, `counts`, `findings` (texte FR/EN pré-rendu), `gaps`, `artifacts`, plus `contract: "etabli/1"`, `schema`, `command`, `mode`, `exit_code`, `reboot_required`, `data` (propre à l'outil). | Passerelle future sans recoder ; la console rend les constats dans les deux langues sans connaître les catalogues des outils. |
| 2026-11-30 | Priorité des codes de sortie | erreur (3) > annulé (4) > échec (2) > redémarrage requis (5) > avertissement (1) > OK (0). | Un échec doit rester visible même si un redémarrage est aussi demandé. |
| 2026-11-30 | Dossier de sortie par défaut | `<dossier de l'exe>\rapports\<outil>_<poste>_<horodatage>` si inscriptible, sinon `%LOCALAPPDATA%\Etabli\rapports\…`. | Outil portable sur clé USB : les rapports restent avec l'outil. |
| 2026-11-30 | Données WebView2 | `<dossier de l'exe>\<outil>-data\webview2`, repli sur le dossier temporaire. | Portabilité, rien dans `%APPDATA%` (convention Géomètre). |
