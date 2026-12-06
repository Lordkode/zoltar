---
title: 'Story 1.2 : migrations de schéma hors du démarrage'
type: 'feature'
created: '2026-12-05'
status: 'done'
route: 'dispatch'
review_loop_iteration: 0
baseline_commit: '30d5592968225305dad4280ac324d5840610ab35'
context:
  - '{project-root}/docs/bmad/implementation-artifacts/epic-1-context.md'
  - '{project-root}/docs/adr/0006-contrat-execution-etendu.md'
  - '{project-root}/CLAUDE.md'
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** Le schéma n'est géré nulle part. AD-14 et l'ADR-0006 exigent que seule `zoltar-api migrate` le modifie (l'infra enchaîne sauvegarde, `migrate`, démarrage) et que `serve` refuse de servir sur un schéma trop ancien sans bloquer un rollback d'image.

**Approach:** Un paquet `migrations` embarque des fichiers SQL numérotés et la version minimale acceptée par le binaire. `migrate` les applique ; `serve` lit la version de la base et ferme `/readyz` et `/api` en 503 `schema_incompatible` si elle est trop ancienne. `scripts/ci.sh db-tests` teste tout cela contre un vrai Postgres.

## Boundaries & Constraints

**Always:**
- `migrate` ne charge que `PG*` (fail-fast, erreurs groupées comme `config.Load`) ; aucune valeur de repli.
- Chaque migration s'applique dans sa propre transaction, avec sa ligne de version ; un verrou consultatif Postgres empêche deux `migrate` simultanés.
- `serve` n'écrit jamais dans le schéma ; `/healthz` ne touche jamais la base.
- Une base plus récente que le binaire est acceptée par `serve`.
- `postgres:18` épinglé par digest (`sha256:64c8b0d31e4ab6ea665e8426ea406a94bf52de3c05b3a4a8bf713704eefa9328`) dans `ci.sh db-tests` et `smoke.sh`.
- Tests d'intégration sous `//go:build integration` ; une variable `PG*` manquante fait échouer le test, jamais de `t.Skip`.

**Décisions (humain, 2026-12-05) :**
- Outil : exécuteur maison sur pgx, aucune nouvelle dépendance (goose écarté : dépendance et `database/sql` pour ~100 lignes maîtrisées ; « bibliothèque standard d'abord »).
- `migrate` sur une base plus récente : ne rien faire, avertir, code 0, pour que le rollback vers N-1 passe sans intervention.

**Never:**
- Migrer au démarrage de `serve`, ni proposer un drapeau pour le faire.
- Créer des tables métier (modules, clients, flags) : la story 1.3 et les suivantes s'en chargent.
- Logique de CI dans le `Jenkinsfile` au-delà d'un appel à `scripts/ci.sh db-tests`.
- Toucher à zoltar-infra, au VPS, ou ajouter `ZOLTAR_ENV` aux variables de `migrate`.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|---|---|---|---|
| Base vide | `migrate` | toutes les migrations appliquées, version atteinte journalisée, code 0 | échec d'une migration : rollback de celle-ci, code 1 |
| Base à jour | `migrate` | rien appliqué, « déjà à jour » journalisé, code 0 | N/A |
| `PG*` manquante | `migrate` | code 1, toutes les variables manquantes citées | aucune connexion tentée |
| Base trop ancienne | `serve` | `/healthz` 200 ; `/readyz` et `/api/*` 503 `{"error":{"code":"schema_incompatible","message":"…"}}` | N/A |
| Base compatible | `serve` | `/readyz` 200 | base injoignable : 503 actuel inchangé |
| Base plus récente | `serve` | acceptée, `/readyz` 200 | N/A |
| Base plus récente | `migrate` | rien appliqué, avertissement journalisé (versions base et binaire), code 0 | N/A |

</frozen-after-approval>

## Code Map

- `cmd/zoltar-api/main.go` -- `parseCommand`/`realMain` (story 1.1) : ajouter `cmdMigrate` et son cas explicite ; `run()` crée le pool pgx (`pgxpool.New(ctx, "")`) : y brancher le contrôle de schéma passé à `httpapi.NewHandler`. Mettre à jour `usage` et le commentaire du paquet.
- `cmd/zoltar-api/main_test.go` -- `TestRealMain` injecte `serve`/`health` : étendre la signature pour injecter `migrate` et ajouter ses lignes.
- `internal/config/config.go` -- `requiredDBVars` et `Load` : extraire `DBFrom(getenv) error` réutilisé par `Load` et par `migrate` ; `PortFrom` est le modèle.
- `internal/httpapi/httpapi.go` -- `Pinger`, `NewHandler`, `writeJSON` : ajouter un port de lecture de version de schéma (interface, testable avec un faux) ; `/readyz` et un sous-arbre `/api/` (vide pour l'instant, 404 si compatible) passent par lui. Le 503 « base injoignable » existant ne change pas.
- `migrations/` (nouveau) -- `embed.FS` des `NNNN_nom.sql`, `MinSchemaVersion`, application et lecture de la version. Première migration : uniquement la table de version (aucune table métier).
- `scripts/ci.sh` -- `in_container` ne prend pas de réseau : l'étendre ; ajouter `cmd_db_tests` et l'entrée dans le `case` et l'en-tête.
- `scripts/smoke.sh` -- démarre l'api sur une base vide : vérifier `/readyz` 503 `schema_incompatible`, lancer `migrate` (conteneur éphémère, `PG*` seules), puis `/readyz` 200.
- `Makefile` (`check`), `Jenkinsfile` (stage sur `changeRequest()` appelant `scripts/ci.sh db-tests`).

## Tasks & Acceptance

**Execution:**
- [x] `internal/config/config.go` + test -- `DBFrom` ; `Load` l'utilise -- variables par sous-commande (ADR-0006).
- [x] `migrations/` -- SQL embarqué, `MinSchemaVersion`, `Apply(ctx, conn) (from, to int, err)`, `Version(ctx, q) (int, error)` (0 si table absente), verrou consultatif -- cœur de la story.
- [x] `migrations/*_integration_test.go` -- base neuve, base à jour (deux `Apply`), base trop ancienne (version < min), base plus récente, `PG*` manquante → échec ; une base temporaire par test, supprimée ensuite -- critères de la story.
- [x] `internal/httpapi/` + tests -- contrôle de schéma sur `/readyz` et `/api/` -- matrice.
- [x] `cmd/zoltar-api/` + tests -- `migrate` dans l'aiguillage, journal JSON sans `env` -- AD-13.
- [x] `scripts/ci.sh`, `Makefile`, `Jenkinsfile`, `scripts/smoke.sh` -- `db-tests` et smoke avec `migrate` -- AD-27.

**Acceptance Criteria:**
- Given le dépôt, when `make check` tourne, then `db-tests` s'exécute contre `postgres:18` épinglé et passe.
- Given l'image, when le smoke test démarre l'api sur une base vide puis lance `migrate`, then `/readyz` passe de 503 `schema_incompatible` à 200 sans redémarrer l'api.

## Design Notes

- La version minimale est une constante tenue à la main : en général la dernière migration, puisqu'un *expand* est utilisé dès sa release. Un test vérifie `1 ≤ MinSchemaVersion ≤ dernière version embarquée` et que les numéros se suivent sans trou ni doublon.
- `serve` relit la version à chaque contrôle (`/readyz`, `/api`), sans cache : l'api devient prête dès que `migrate` passe, sans redémarrage, et se referme si une sauvegarde plus ancienne est restaurée (revue : cache retiré).

## Verification

**Commands:**
- `export PATH=/usr/local/go/bin:$PATH && make check` -- expected: tout vert, dont `db-tests` et le smoke test.

## Implementation Notes

- Table de version : `public.schema_migrations (version, name, applied_at)`, créée par `0001_schema_migrations.sql` ;
  chaque migration insère sa ligne dans sa transaction. `Version` lit `to_regclass` puis `max(version)`.
- Verrou consultatif de session (`pg_advisory_lock`, clé fixe) sur la connexion de `migrate`, libéré par
  un contexte détaché même après SIGTERM.
- `httpapi.NewHandler(env, db, schema SchemaReader, minSchema, log)` ; `/readyz` garde son 503 « base
  injoignable » avant tout contrôle de schéma. Version illisible (ping passé, requête en échec) : 503
  `database_unavailable` (code ajouté, absent de la liste de l'epic). `/api` et `/api/` : 404 `http.NotFound`
  quand le schéma est compatible.
- `TestMissingPGVarFails` relance le binaire de test sans `PGHOST` et exige un échec sans `SKIP`.
- `pg_isready -h 127.0.0.1` dans `ci.sh` et `smoke.sh` : sans `-h`, le serveur temporaire de l'initdb
  peut être déclaré prêt trop tôt.
- `make db-tests` utilise `CI_CACHE`, par défaut `~/.cache/zoltar-ci`.

## Spec Change Log

## Review Triage Log

Passe 1 : trois relecteurs, 23 remarques (fusionnées en 20 lignes).


| # | Source | Remarque | Verdict | Preuve | Route |
|---|---|---|---|---|---|
| 1 | Edge, Verif, Blind | Le cache permanent de `schemaGate` laisse `/readyz` et `/api` ouverts après la restauration d'une sauvegarde sous un `serve` en marche | medium | `ok` n'est jamais remis à zéro ; le flux sauvegarde, `migrate`, restauration est prévu par l'ADR-0006 | patch (on relit la version à chaque contrôle ; écart assumé à la Design Note « cache une fois compatible ») |
| 2 | Blind | Smoke : « readyz 200 sur base plus récente » ne relit pas le schéma | low | Même cause que la n° 1 : le cache évite la relecture | patch (réglé par la n° 1) |
| 3 | Edge, Blind | Pas de `lock_timeout` : un `ALTER` en attente derrière les requêtes de `serve` N-1 bloque tout son trafic | medium | `applyOne` exécute `m.sql` sans délai d'attente de verrou | patch |
| 4 | Edge | Le verrou consultatif attend sans fin si un autre `migrate` est bloqué | low | Réel, mais un `migrate` bloqué se voit déjà et SIGTERM l'arrête ; le correctif ajoute une garde | rejet |
| 5 | Edge, Blind | BEGIN, COMMIT et CONCURRENTLY impossibles dans les fichiers de migration, sans contrôle | medium (non vérifié : aucune migration ne le demande encore) | Toutes les migrations tournent dans une transaction ; `CREATE INDEX CONCURRENTLY` sera nécessaire en *expand* | defer |
| 6 | Edge | Un échec partiel de `migrate` ne journalise pas `from` et `to` | low | `runMigrate` renvoie `err` sans eux | patch |
| 7 | Edge | `conn.Close` sans délai | low | `context.WithoutCancel` sans échéance | patch |
| 8 | Edge, Blind | `/readyz` peut répondre avec deux corps 503 différents (ping ou lecture du schéma) | low | Réel, mais la lecture du schéma échoue rarement juste après un ping réussi, et les consommateurs ne lisent que le code HTTP | rejet |
| 9 | Edge | Tableau vide sous `set -u` avec bash < 4.4 | low | Jenkins et le poste utilisent bash 5 ; peu probable | rejet |
| 10 | Edge, Verif, Blind | `TestConcurrentApply` ne force pas la concurrence | medium | Aucune barrière ; le test passe sans verrou | patch |
| 11 | Verif | Aucun test ne vérifie qu'un `migrate` qui échoue sur une base joignable sort en code non nul | medium | Smoke : un seul code 1 vérifié, quand `PG*` manque ; `TestRealMain` utilise un faux | patch |
| 12 | Verif | Le lint ignore les fichiers `integration` | low | `.golangci.yml` ne déclare aucun build tag | patch |
| 13 | Blind | Aucun contrôle de dérive (nom ou empreinte) des migrations déjà appliquées | medium | `apply` saute toute version ≤ `from` sans comparer le nom | defer (durcissement, nouvelle colonne) |
| 14 | Blind | Journal et requêtes à chaque appel tant que le schéma est trop ancien | low | Un seul utilisateur ; sonde de readiness toutes les 10 s | rejet |
| 15 | Blind | Une constante `MinSchemaVersion` oubliée n'est pas détectée | medium | `TestEmbedded` ne vérifie que des bornes | patch (égalité avec `Latest()` ; une exception doit modifier le test) |
| 16 | Blind | `db-tests` rejoue tous les tests unitaires ; noms en `$$` | low | Durée seulement ; `$$` est déjà le motif de `smoke.sh` | rejet |
| 17 | Blind | Commentaire `make check` du README sans `db-tests` | low | Ligne de la section Développement | patch |
| 18 | Blind | Les règles non négociables de `CLAUDE.md` ne citent pas « `serve` ne migre jamais » | low | Fichier de contexte d'agent | defer |
| 19 | Blind | Pas de séparation des droits entre `serve` et `migrate` | false | Déjà reporté par l'architecture (« Rôles Postgres par module », Différé, après l'étape 2) | rejet |
| 20 | Implémenteur | Code `database_unavailable` inventé | low | Absent de la liste des codes ; utilisé seulement quand la lecture du schéma échoue après un ping réussi | rejet (à revoir avec les codes de la story 1.3) |

Correctifs de la passe 1 appliqués par le même sous-agent (lignes patch 1, 2, 3, 6, 7, 10, 11, 12, 15, 17). En plus : un contrôle du smoke test pour la ligne « base plus récente | `migrate` » de la matrice, et la décision correspondante ajoutée à l'ADR-0006. `make check` est vert.
