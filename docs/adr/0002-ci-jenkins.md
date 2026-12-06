# ADR-0002 — CI sur Jenkins (zoltar-infra) plutôt que GitHub Actions

- Statut : accepté
- Date : 2026-12-04
- Amende : ADR-0001 (partie « Git flow et promotion » : les workflows GitHub sont remplacés)

## Contexte
Le compte GitHub est verrouillé pour un problème de facturation : les workflows `ci.yml`, `image.yml` et `release.yml` ne démarrent plus. GHCR accepte toujours les push avec un jeton personnel. La CI passe sur un Jenkins auto-hébergé, décrit par l'ADR-0007 de `zoltar-infra`.

## Décision
- **`Jenkinsfile`** (pipeline déclaratif, job multibranche) : il ne fait qu'aiguiller selon le type de build. Les règles sont les mêmes qu'avant :
  - PR vers `develop` ou `main` : gofmt, vet, tests `-race`, golangci-lint, smoke test ;
  - PR vers `main` : source `develop` ou `hotfix/*`, `main` ancêtre ; image exigée (develop) ou construite (hotfix) ;
  - `develop` : `tree-<hash>` construite et poussée si absente ;
  - `main` : image exigée, **jamais de rebuild** ;
  - tag `vX.Y.Z` : même digest, par `docker buildx imagetools create` (avant le 2026-12-06 : `skopeo copy --preserve-digests`, dont le digest épinglé n'existait plus chez quay.io au premier tag).
- **`scripts/ci.sh`** porte la logique de chaque étape. Il est rejouable en local (`CI_CACHE=/tmp/zoltar-ci scripts/ci.sh go`), et vérifié par ShellCheck dans `make check`.
- Les commandes Go tournent dans l'image `golang` du `Dockerfile` (même version que le build de l'image), sur le démon de build de Jenkins.
- Le digest à reporter dans `zoltar-infra` est affiché dans la description du build Jenkins.
- Jenkins ne construit jamais les PR venant de forks.
- Les workflows GitHub sont supprimés. Dependabot (gomod, docker) reste configuré mais inactif tant que le compte est bloqué.

## Conséquences
- (+) La CI ne dépend plus de la facturation GitHub, et ses étapes sont reproductibles hors de Jenkins.
- (+) Jenkins publie ses statuts sur les commits et les PR : ils pourront être exigés par la protection des branches.
- (−) Build déclenché 0 à 2 minutes après un push (interrogation de GitHub, pas de webhook).
- (−) La qualité (tests, lint, smoke) ne tourne que sur les PR, comme avant : un push direct sur `develop` n'est pas testé. La protection de branche devra l'empêcher.
- (−) Pas de mises à jour automatiques des dépendances tant que Dependabot est inactif : à surveiller à la main.
