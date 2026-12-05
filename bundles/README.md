# Bundle de la suite Établi

`etabli.json` décrit le bundle portable (console `etabli.exe`, outils dans `outils\<arch>\`, `manifest.json`,
profils d'exemple d'Équerre) pour l'outil `bundle` du socle :

```sh
go run github.com/maxb1906/socle/v2/console/cmd/bundle -lock bundles/etabli.json -version 2.1.1 -out bundle
```

- Console, Baluchon, Équerre et Purge sont construits depuis ce dépôt (windows/amd64 et arm64) à la version du bundle.
- Scellé (v2.1.0) et les outils des pistes — Rabot, Calque, Assise, Étau, Brouette, Furet (v0.1.0) — sont clonés depuis
  leur dépôt au tag indiqué (`repo` + `ref`). Scellé exige Node/npm (interface compilée par `make frontend`).
- Les outils d'autres suites utilisés par certains bilans (Aplomb, Cadastre, Tamis, Relevé, Loupe) ne sont pas
  embarqués : les déposer dans `outils\<arch>\` et le manifeste, ou utiliser le bundle de leur suite.

Pour monter de version un outil : changer `ref` et `version` de son entrée.
