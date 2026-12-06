# CLAUDE.md — zoltar

Code applicatif de Zoltar. L'api `zoltar-api` (Go) est déployée par le repo `zoltar-infra`,
dans deux environnements sur un VPS unique : staging (`develop`) et prod (`main`).

## Arborescence
- `cmd/zoltar-api/` : point d'entrée ; sous-commandes `serve` (par défaut), `healthcheck` (HEALTHCHECK Docker)
  et `migrate` (lancée par le déploiement, PG* seules),
  toute autre rejetée avec le code 2 avant lecture de la configuration (ADR-0006)
- `internal/config/` : variables d'environnement, fail-fast ; `serve` exige aussi `ZOLTAR_PUBLIC_URL`,
  `ZOLTAR_ALLOWED_EMAIL`, `ZOLTAR_LOGIN_OAUTH_CLIENT_ID`, `ZOLTAR_LOGIN_OAUTH_CLIENT_SECRET`,
  `ZOLTAR_TOKEN_KEY` (64 caractères hexadécimaux), `ZOLTAR_GOOGLE_SOURCE_OAUTH_CLIENT_ID`, `ZOLTAR_GOOGLE_SOURCE_OAUTH_CLIENT_SECRET`
- `internal/httpapi/` : routes (`/healthz`, `/readyz`, `/version`, `/auth/login`, `/auth/callback`, `/api/`) ;
  `/readyz`, `/auth` et `/api` en 503 `schema_incompatible` sous `migrations.MinSchemaVersion` ; `/api` fermée par
  défaut (schéma → session → anti-CSRF `X-Zoltar-Request: 1` sur les écritures), session dans le contexte,
  `GET /api/me`, `POST /api/logout`, `GET /api/flags`, `GET`/`POST /api/admin/clients`,
  `POST /api/admin/clients/{id}/retire` et `…/reactivate`, `GET /api/admin/modules`,
  `POST /api/admin/modules/{module}/enable|disable`, `GET /api/admin/flags`, `POST /api/admin/flags/{name}/enable|disable`,
  `GET`/`POST /api/admin/sources`, `POST /api/admin/sources/{id}/enable|disable`, `GET /api/admin/sources/{id}/oauth/start`
  et le retour fixe `GET /api/admin/sources/oauth/callback` (ces deux derniers derrière le flag `source_google_calendar`) ;
  `/api/<brique>/` (type `Brick`) derrière l'interrupteur, après la chaîne : 503 `module_disabled` brique éteinte ;
  `/webhooks` en 404 ; les routes du noyau sous `/api` sont la seule table `coreRoutes`, dont `CoreAPIPrefixes()`
  tire les préfixes : un test de `cmd` exige que chacun soit un nom réservé (`noyau.ReservedBrickNames()`)
- `internal/platform/` : technique, sans domaine ; `httpx` est l'unique traducteur d'erreurs typées en JSON
  `{"error":{"code","message"}}` et porte le catalogue des erreurs transverses (`ErrDatabaseUnavailable`,
  `ErrNotFound`, `ErrUnauthenticated`, à réutiliser plutôt que reconstruire) et `DBTimeout` (2 s, requêtes en base
  d'un appel HTTP) ; tout code d'erreur construit avec `httpx` doit figurer dans le README (vérifié par test) ;
  `crypto` chiffre les jetons des sources (AES-256-GCM, id de la source en données associées, clé à usage unique)
- `internal/noyau/` : module noyau ; paquet public (ports `Sessions` et `Access`, `NewAccess`, `WithSession`,
  `SessionFrom`, `LoginBudget` (5 s pour tout `/auth/callback`, tenu sous le budget d'arrêt par test) ; `Clients`
  (lecture, retirés compris), `Admin`, `NewClients`, `NewAdmin`, `PersonalClientID()` ; `Flag`, ports `Flags` et
  `Modules`, `Brick`, `NewSwitches` (registre déclaré par `cmd`), `ReservedBrickNames()`, `RequireFlag`
  (404 `feature_disabled`) ; `SourceGoogleCalendar`, premier flag du noyau, et `NewSources`), détails sous `internal/noyau/internal/` : `access` (OIDC Google, tables
  `noyau.oauth_transactions` et `noyau.sessions`, identifiants hachés, horloge injectée), `clients` (domaine pur,
  horloge et UUIDv7 injectés), `clientsdb` (pgx, `noyau.clients`), `switches` (domaine pur : registre, absent →
  désactivé, cache de 5 s, horloge injectée), `switchesdb` (pgx, `noyau.modules` et `noyau.flags`), `sources` (domaine pur), `sourcesdb` (pgx, `noyau.sources`), `sourceauth`
  (OAuth des sources : `noyau.source_oauth_transactions` liée à la session, jeton chiffré dans `noyau.source_tokens`,
  jamais sorti du noyau) et `admin` (HTTP `/api/admin/...` et `GET /api/flags`)
- `internal/cockpit/` : brique cockpit ; paquet public (`Name`, flag `Preview` = `cockpit_preview`, `Flags()`,
  `Routes`), enregistré par `cmd` ; n'importe que le paquet public du noyau et `platform`
- `internal/platform/pgtest/` : base temporaire migrée pour les tests d'intégration (réservé aux tests)
- `internal/archtest/` : test d'architecture (AD-1) ; noyau n'importe aucune brique, une brique aucune autre,
  platform aucun module, personne le `internal/` d'un autre module, seul `cmd` importe `httpapi`,
  config et buildinfo aucun paquet de `internal/` ; tests compris ; fixtures dans `testdata/`
- `migrations/` : SQL embarqué `NNNN_nom.sql` (séquence unique, expand/contract), `MinSchemaVersion`,
  `Apply` (seule `migrate` l'appelle), `Version` ; tests d'intégration sous `//go:build integration`
- `internal/buildinfo/` : hash d'arbre et commit, injectés par `-ldflags`
- `Dockerfile` : distroless static, non root, bases épinglées par digest
- `Jenkinsfile` : pipeline (Jenkins de zoltar-infra, ADR-0002) ; aiguille vers `scripts/ci.sh`
- `scripts/ci.sh` : étapes de CI (go, lint, db-tests, compat, promotion, image, require, release), rejouables en local ;
  `compat` : migrate de l'arbre courant, puis l'image de `main` doit encore servir (compatibilité N-1)
- `scripts/smoke.sh` : smoke test de l'image (local et CI)
- `scripts/run-local.sh` : `make run`, api locale avec les variables de `.env` (jamais commité)
- `bruno/` : collection Bruno des routes (format `.bru`), environnement `local`, session en variable secrète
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
make check     # gofmt, vet, golangci-lint (Docker), tests -race, db-tests (Postgres jetable), shellcheck (Docker), smoke test, compat (N-1, réseau)
git status
```

## Ne jamais faire
- Commiter un secret ou un `.env`.
- Pousser un tag `v*`, merger vers `main` ou déployer : c'est l'humain qui le fait.
- Toucher au VPS (ssh, docker distant) ou lancer Ansible depuis ce repo.
- Ajouter une valeur par défaut à une variable requise pour « faire passer » un test.
