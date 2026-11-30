Tu développes la suite Établi de bout en bout, en autonomie, jusqu'à un produit fini et fonctionnel.

1. Lis `CLAUDE.md`, puis tous les fichiers de `docs/cadrage/` (suite + Baluchon, Loupe, Équerre, Purge).
2. Rédige `docs/PLAN.md` : jalons dans l'ordre du cadrage (socle `pkg/contract`, `pkg/winutil`, `pkg/safety`, `pkg/report`, `pkg/i18n` → Loupe → Équerre → Purge → Baluchon → console Établi → CI, docs, recette), chacun avec ses critères de fin.
3. Initialise le dépôt git, le module Go, le Makefile, la structure, le workflow CI.
4. Enchaîne les jalons sans attendre de validation. À chaque fin de jalon : vet, tests, compilation croisée windows/amd64, mise à jour de `docs/AVANCEMENT.md`, commit.
5. Quand un point est ambigu, applique les défauts de `CLAUDE.md`, consigne-le dans `docs/DECISIONS.md` et continue.
6. Ne t'arrête que lorsque la « Définition de terminé » de `CLAUDE.md` est entièrement remplie. Termine par un récapitulatif : ce qui est livré, comment compiler, ce que Maxime doit tester sur VM Windows.
