# Établi

**Interventiesuite — migratie van pc's, overdracht, opschonen, forensische verzameling.**

[Français](README.md) · [English](README.en.md) · **Nederlands**

Établi beantwoordt "**ik voer een gecontroleerde handeling uit op deze pc**": een gebruiker migreren, een pc
overdragen, opschonen, de sporen van een incident verzamelen. Handelingen die de pc wijzigen verlopen via een
beveiliging (simulatie → bevestiging → vangnet → logboek) en leveren een formeel document op (overdrachtsrapport,
verzegelingsfiche, actielogboek). GPL-3.0, interface in het Frans, Nederlands en Engels, geen telemetrie.

> **Reorganisatie van de suites (december 2026)**: Scellé (uit Géomètre) komt bij Établi; Loupe gaat naar
> [Casse](https://github.com/maxb1906/casse). De console is de **editie Interventie** van de gemeenschappelijke motor
> ([`socle/console`](https://github.com/maxb1906/socle)).

| Overzicht | Hulpmiddelen (volgorde) |
|---|---|
| **Vervanging van een pc** | Baluchon (detectie) → Équerre (conformiteit) |
| **Herinstallatie** | Baluchon (detectie) → Équerre (conformiteit) |
| **Overdracht van een gerecycleerde pc** | Purge (simulatie) → Équerre (conformiteit, rapport) |
| **Opschonen** | Cadastre (analyse en selectie) → Purge (simulatie van de selectie) |
| **Incident** | **Eerst Scellé** → Tamis 5 min → Aplomb → Relevé |

Bevestigde wijzigingen en scenario's over meerdere sessies: **begeleide interventies** (`etabli interventions`).
Starten: download `etabli-suite_<versie>_windows_amd64.zip` (of `arm64`), controleer `SHA256SUMS`, pak uit en
dubbelklik op `etabli.exe`. Afsluitcodes: 0 OK, 1 waarschuwingen, 2 mislukkingen, 3 uitvoeringsfout,
4 onderbroken, 5 onvoldoende rechten, 6 geweigerd, 7 verkeerd gebruik, 8 herstart vereist.

Licentie [GPL-3.0](LICENSE).
