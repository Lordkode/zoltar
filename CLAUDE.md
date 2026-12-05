# CLAUDE.md — zoltar

Code applicatif de Zoltar. L'api `zoltar-api` (Go) est déployée par le repo `zoltar-infra`,
dans deux environnements sur un VPS unique : staging (`develop`) et prod (`main`).

## Arborescence
- `cmd/zoltar-api/` : point d'entrée ; sous-commandes `serve` (par défaut) et `healthcheck` (HEALTHCHECK Docker),
  toute autre rejetée avec le code 2 avant lecture de la configuration (ADR-0006)
- `internal/config/` : variables d'environnement, fail-fast
- `internal/httpapi/` : routes (`/healthz`, `/readyz`, `/version`)
- `internal/buildinfo/` : hash d'arbre et commit, injectés par `-ldflags`
- `Dockerfile` : distroless static, non root, bases épinglées par digest
- `Jenkinsfile` : pipeline (Jenkins de zoltar-infra, ADR-0002) ; aiguille vers `scripts/ci.sh`
- `scripts/ci.sh` : étapes de CI (go, lint, promotion, image, require, release), rejouables en local
- `scripts/smoke.sh` : smoke test de l'image (local et CI)
- `_bmad/`, `.claude/skills/bmad-*` : méthode BMAD v6.12.4 (ADR-0003), générés par l'installeur,
  personnalisation dans `_bmad/custom/` uniquement
- `docs/bmad/` : livrables BMAD (brief, PRD, architecture, stories) ; les ADR font référence

## Règles non négociables
- Contrat avec zoltar-infra (ADR-0001) : variables requises sans valeur de repli,
  `/healthz` sans dépendance à la base, HEALTHCHECK dans l'image, arrêt propre sur SIGTERM.
- Image identifiée par `git rev-parse HEAD^{tree}` (tag `tree-<hash>`) ; **jamais de rebuild pour la prod**.
- Git flow : feature/* → develop ; develop → main par PR de release ; hotfix/* depuis main puis back-merge.
- `develop` et `main` protégées (ADR-0004) : PR obligatoire, statut `continuous-integration/jenkins/pr-head` exigé,
  ni force-push ni suppression, admins compris.
- Images de base et outils de CI épinglés (digest ou version exacte).
- Logique de CI dans `scripts/ci.sh`, pas dans le `Jenkinsfile` ; aucun secret interpolé par Groovy
  (`withCredentials` + variables shell entre apostrophes).
- Dépendances minimales : bibliothèque standard d'abord.
- Docs, ADR, commentaires et commits en français ; Conventional Commits, un commit par étape logique.

## Validation (obligatoire avant chaque commit)
```bash
export PATH=/usr/local/go/bin:$PATH
make check     # gofmt, vet, golangci-lint (Docker), tests -race, shellcheck (Docker), smoke test
git status
```

## Ne jamais faire
- Commiter un secret ou un `.env`.
- Pousser un tag `v*`, merger vers `main` ou déployer : c'est l'humain qui le fait.
- Toucher au VPS (ssh, docker distant) ou lancer Ansible depuis ce repo.
- Ajouter une valeur par défaut à une variable requise pour « faire passer » un test.
