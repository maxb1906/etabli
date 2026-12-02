# Établi

**Intervention suite — computer migration, handover, clean-up, forensic collection.**

[Français](README.md) · **English** · [Nederlands](README.nl.md)

Établi answers "**I am carrying out a controlled operation on this computer**": migrating a user, handing over a
computer, cleaning up, collecting the evidence of an incident. Operations that change the computer go through a
safeguard (simulation → confirmation → safety net → journal) and produce a formal deliverable (handover report,
evidence sheet, action journal). GPL-3.0, French, Dutch and English interface, no telemetry.

> **Suite reorganisation (December 2026)**: Scellé (from Géomètre) joins Établi; Loupe moves to
> [Casse](https://github.com/maxb1906/casse) (troubleshooting). The console is the **intervention edition** of the
> engine shared by the three suites ([`socle/console`](https://github.com/maxb1906/socle)); sister suites:
> [Géomètre](https://github.com/maxb1906/geometre) (audit) and [Casse](https://github.com/maxb1906/casse).

| Tool | Role | Writes to the computer? |
|---|---|---|
| **Établi** (`etabli.exe`) | Console: one-click assessments, intervention file; guided multi-step interventions (`etabli interventions`): ticket sheet, handover report | No (writes only in confirmed guided steps) |
| **Équerre** | Compliance of a computer before handover, against a YAML profile; handover report | No |
| **Purge** | Stale or corrupt profiles, uninstall leftovers, system caches | Yes: simulation → confirmation → safety net |
| **Baluchon** | Capture and restore of the user profile in an encrypted `.baluchon` archive | Yes (restore): simulation → confirmation |
| **Scellé** ([scelle](https://github.com/maxb1906/scelle)) | First responder: read-only volatile collection, hashing, encrypted archive, evidence sheet, 48 h timeline | No |

## Assessments

| Assessment | Tools (order) |
|---|---|
| **Computer replacement** | Baluchon (detection) → Équerre (compliance) |
| **Reinstallation** | Baluchon (detection) → Équerre (compliance) |
| **Handing over a recycled computer** | Purge ("recycled computer" simulation) → Équerre (compliance, report) |
| **Clean-up** | Cadastre (analysis and selection, Géomètre suite) → Purge (simulation of the selection) |
| **Incident** | **Scellé first** → Tamis 5 min → Aplomb → Relevé (tools of the three suites) |

Assessments are read-only or simulations; confirmed writes and multi-session scenarios are in the **guided
interventions** (`etabli interventions`). Local diagnosis by default (only Incident accepts a remote target).

Getting started: download `etabli-suite_<version>_windows_amd64.zip` (or `arm64`; `suite-complete` for Incident and
Clean-up), check `SHA256SUMS`, unzip, double-click `etabli.exe`. Exit codes (suite contract v2): 0 OK, 1 warnings,
2 failures, 3 execution error, 4 interrupted, 5 insufficient rights, 6 refused / cancelled, 7 usage error,
8 restart required (5 before 2.0).

Build: `make dist test vet` (Go, no cgo, no npm). License: [GPL-3.0](LICENSE).
