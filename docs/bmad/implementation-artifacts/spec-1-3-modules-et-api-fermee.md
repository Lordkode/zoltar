---
title: 'Story 1.3 : modules et API fermée par défaut'
type: 'feature'
created: '2026-12-05'
status: 'done'
route: 'dispatch'
review_loop_iteration: 0
baseline_commit: '13904fbc00b4a71c28490d65033ccdc05c33d286'
context:
  - '{project-root}/docs/bmad/implementation-artifacts/epic-1-context.md'
  - '{project-root}/CLAUDE.md'
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** `/api` n'est protégée par rien et chaque route écrit ses erreurs à sa façon ; la structure en modules d'AD-1 n'existe pas encore, donc rien n'empêche une dépendance dans le mauvais sens (NFR-1, NFR-10).

**Approach:** Créer `internal/platform` (dont `httpx`, l'unique traducteur d'erreurs typées en réponse JSON) et `internal/noyau` (paquet public + `internal/`). Toute route `/api` passe par une chaîne schéma → session → anti-CSRF ; la session est un port fourni par le noyau, qui refuse tout tant que la story 1.4 n'a pas livré la vraie. Un test d'architecture verrouille le sens des imports.

## Boundaries & Constraints

**Always:**
- Format d'erreur unique `{"error":{"code","message"}}`, message en français, produit uniquement par `platform/httpx`.
- Ordre sur `/api/...` : schéma trop ancien (503 `schema_incompatible`) → pas de session (401 `unauthenticated`) → écriture sans `X-Zoltar-Request: 1` (403 `csrf_header_missing`) → route inconnue (404 `not_found`).
- « Écriture » = toute méthode autre que GET, HEAD, OPTIONS (AD-21 n'emploie que POST, on ferme aussi PUT, PATCH, DELETE).
- `/healthz`, `/readyz`, `/version` restent publics et inchangés ; `/webhooks` et `/webhooks/...` répondent 404 au format d'erreur.
- Une erreur non typée devient 500 `internal`, message générique, détail seulement dans le journal.
- Bibliothèque standard uniquement ; le test d'architecture lit les imports avec `go/parser`.

**Never:**
- Table, migration ou cookie de session (story 1.4) ; aucune route métier.
- `noyau` qui importe une brique, `platform` qui importe un module, un paquet qui importe le `internal/` d'un autre module.
- Exemption de session par variable ou mode « dev ».

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|---|---|---|---|
| Lecture anonyme | `GET /api/x`, schéma à jour, sans session | 401 `unauthenticated` | N/A |
| Écriture anonyme | `POST /api/x` sans en-tête | 401 `unauthenticated` | N/A |
| Écriture sans en-tête | `POST /api/x`, session valide | 403 `csrf_header_missing` | N/A |
| Écriture complète | `POST /api/x`, session, `X-Zoltar-Request: 1` | 404 `not_found` (aucune route) | N/A |
| En-tête faux | `X-Zoltar-Request: 0` ou absent sur `DELETE` | 403 `csrf_header_missing` | N/A |
| Schéma trop ancien | toute requête `/api`, avec ou sans session | 503 `schema_incompatible` | N/A |
| Webhooks | `GET`/`POST /webhooks`, `/webhooks/x` | 404 `not_found` | N/A |
| Routes publiques | `/healthz`, `/readyz`, `/version` sans session | comportement actuel | N/A |
| Erreur inattendue | port de session en erreur | 500 `internal`, détail journalisé | message générique |

</frozen-after-approval>

## Code Map

- `internal/httpapi/httpapi.go` -- `NewHandler(env, db, schema, minSchema, log)`, `schemaGate`, `writeError`, `writeJSON` : la chaîne `/api` remplace le handler actuel (`http.NotFound`) ; `writeError` disparaît au profit de `httpx`. Le 503 `{"status":"unavailable","database":"down"}` de `/readyz` reste tel quel. Ajouter un port de session en paramètre.
- `internal/httpapi/httpapi_test.go` -- `do`, `fakeDB`, `TestSchemaGate*` : réutiliser ; un faux port de session pour les cas « avec session ».
- `internal/platform/httpx/` (nouveau) -- type d'erreur typée (genre → statut HTTP, `code` stable, message français), constructeurs, `WriteError(w, log, err)` qui reconnaît l'erreur typée via `errors.As` (y compris enveloppée avec `%w`) et sinon répond 500 `internal`.
- `internal/noyau/` (nouveau) -- paquet public : le port de session (`Authenticate(*http.Request) (bool, error)` ou équivalent) et `ClosedSessions`, l'implémentation qui refuse tout jusqu'à la 1.4. `internal/noyau/internal/` : paquet de doc qui réserve l'emplacement (sessions, OAuth en 1.4).
- `internal/archtest/` (nouveau) -- test d'architecture : règles d'AD-1 appliquées à l'arbre réel et prouvées sur des fixtures `testdata/` (une violation par règle) pour ne jamais passer à vide. Modules = dossiers de `internal/` hors `config`, `buildinfo`, `httpapi`, `platform`, `archtest` ; briques = modules hors `noyau`.
- `cmd/zoltar-api/main.go` -- `run()` : passe `noyau.ClosedSessions{}` à `NewHandler`.
- `scripts/smoke.sh` -- l'étape « après migrate, `/api/x` 404 » devient 401 `unauthenticated` ; ajouter `POST /api/x` → 401 et `/webhooks` → 404.
- `README.md`, `CLAUDE.md` (arborescence seulement) -- `platform/`, `noyau/`, `/api` fermée.

## Tasks & Acceptance

**Execution:**
- [x] `internal/platform/httpx/` + tests -- erreur typée, `WriteError`, cas enveloppé et non typé -- AD-21, AC « un seul utilitaire ».
- [x] `internal/noyau/` -- port de session, `ClosedSessions`, `internal/` réservé -- structure AD-1.
- [x] `internal/httpapi/` + tests -- chaîne `/api`, `/webhooks`, migration de `writeError` vers `httpx` ; un test par ligne de la matrice -- NFR-1.
- [x] `internal/archtest/` + fixtures -- les trois règles d'AD-1 -- AC architecture.
- [x] `cmd/zoltar-api/main.go`, `scripts/smoke.sh`, `README.md`, `CLAUDE.md` -- câblage et vérifications sur l'image.

**Acceptance Criteria:**
- Given une fixture où `noyau` importe une brique (ou `platform` un module, ou un module le `internal/` d'un autre), when le test d'architecture tourne dessus, then il échoue en nommant le fichier et l'import fautifs ; sur le vrai dépôt, il passe.
- Given l'image après `migrate`, when le smoke test appelle `/api/x` et `/webhooks`, then il obtient 401 `unauthenticated` et 404.

## Design Notes

Le port de session vit dans le paquet public `noyau` parce que c'est le noyau qui possédera `noyau.sessions` (AD-16) ; `httpapi` dépend du port, pas de l'implémentation. La 1.4 remplacera `ClosedSessions` par l'implémentation en base sans toucher à `httpapi`.

## Verification

**Commands:**
- `export PATH=/usr/local/go/bin:$PATH && make check` -- expected: tout vert, smoke compris.

## Implementation Notes

- `httpx` : `Error{Kind, Code, Message}`, constructeurs `NotFound`, `Unauthenticated`, `Forbidden`, `Conflict`, `Unavailable` ; une `Error` sans genre (valeur zéro) ou nil sort en 500 `internal`. `WriteJSON` exporté remplace le `writeJSON` local de httpapi. Les erreurs typées ne sont pas journalisées par `WriteError` (l'appelant le fait au besoin, comme `schemaGate`).
- `schemaGate.check` renvoie désormais une erreur typée au lieu d'écrire la réponse ; la lecture de version en échec reste 503 `database_unavailable`.
- Port : `noyau.Sessions.Authenticate(*http.Request) (bool, error)` ; `NewHandler(env, db, schema, minSchema, sessions, log)`. La session est lue avec le contexte borné à 2 s de la chaîne, après le schéma (jamais lue sur un schéma trop ancien, testé).
- `/api` sans route : 404 `not_found` JSON (plus `http.NotFound` texte). Les 404/405 du routeur hors `/api` (ex. `POST /healthz`, `/inconnu`) restent en texte brut, inchangés.
- `archtest` : `Check(root, modulePath)` parcourt tout le dépôt, `_test.go` compris (y compris `cmd`, `migrations`), ignore `testdata`, `.*` et `_*` comme l'outil go. Six règles : les trois d'AD-1 de la spec, plus « une brique n'importe aucune autre », « seul `cmd` importe `httpapi` », « config et buildinfo n'importent rien de `internal/` ». Une fixture par règle (une violation chacune), plus `noyau-internal-importe-brique`, `fichier-de-test` (violation dans un `_test.go`) et `conforme` (aucune). Garde anti-vide : au moins un import interne au module examiné, fichiers clés présents, aucun fichier de `testdata/` compté ; `ModulePath` retire le commentaire de fin de ligne.
- `WriteJSON` pose `Cache-Control: no-store` et `X-Content-Type-Options: nosniff` sur toute réponse JSON. Vérifié par mutation : un import de `noyau` ajouté dans `platform/httpx` fait échouer `TestRepository` en nommant fichier et import.

## Spec Change Log

## Review Triage Log

Passe 1 : trois relecteurs, 28 remarques (fusionnées en 21 lignes).

| # | Source | Remarque | Verdict | Preuve | Route |
|---|---|---|---|---|---|
| 1 | Verif | `database_unavailable` vérifié par aucun test | medium | `TestSchemaReadError` ne lit que le statut | patch |
| 2 | Verif, Blind | Le délai de 2 s sur la lecture de session n'est vérifié par aucun test | low | `fakeSessions` ignore la requête | patch (correctif trivial) |
| 3 | Edge, Verif, Blind | archtest ne couvre pas tout AD-1 : imports de `httpapi`, `config` et `buildinfo` qui importent des modules, brique vers brique | medium | `notModules` exclut `httpapi`, `config` et `buildinfo` des contrôles ; AD-1 ne permet que brique → noyau → platform → config, buildinfo | patch |
| 4 | Blind | Fixtures manquantes : `noyau/internal` vers une brique, `_test.go`, `internal/` imbriqué | low | `locate` ne regarde que `parts[2]` | patch (groupé avec la n° 3) |
| 5 | Edge, Blind | `ModulePath` garde un commentaire en fin de ligne : contrôle désactivé sans bruit | medium | `TestRepository` compte les fichiers, pas les imports vérifiés | patch |
| 6 | Blind | Tests d'archtest fragiles (nombres de fichiers figés) | low | « exactement 2 », « exactement 5 », « < 10 » | patch (groupé avec la n° 5) |
| 7 | Edge, Blind | 404 et 405 en texte brut hors de `/api` et `/webhooks`, alors que le README annonce un format unique | low | `TestMethodAndPath` attend du texte brut | patch (README restreint, sans nouveau code) |
| 8 | Blind | Chaîne de dépendances du README sans `httpapi` ni `cmd` | low | Section README | patch |
| 9 | Blind | Réponses sans `Cache-Control: no-store` ni `nosniff` | low | `WriteJSON` | patch (deux en-têtes) |
| 10 | Edge | `X-Zoltar-Request` en double accepté | false | Un site tiers ne peut poser aucun en-tête personnalisé sans pré-vol CORS ; l'anti-CSRF repose sur sa présence | rejet |
| 11 | Edge | OPTIONS traité comme une lecture | low | Les routes métier seront déclarées par méthode (`POST /api/...`) | rejet |
| 12 | Edge | `WriteError(nil)` | low | Erreur de l'appelant, aucun chemin ne le fait | rejet |
| 13 | Edge, Blind | Code vide accepté par les constructeurs | low | Constructeurs appelés avec des littéraux | rejet |
| 14 | Blind | Spec absente du patch | false | Exclusion volontaire de `implementation-artifacts` dans le diff de revue | rejet |
| 15 | Blind | Panne de base : 500 si la lecture de session échoue, 503 si c'est le schéma | medium (non vérifié : la session ne lit rien avant la 1.4) | `closedAPI` enveloppe l'erreur de session sans la typer | defer (1.4) |
| 16 | Blind | Le port de session ne renvoie qu'un booléen, sans identité | low | Un seul utilisateur ; à revoir avec la vraie session | defer (groupé avec la n° 15) |
| 17 | Blind | `noyau` importe `net/http` | false | Le paquet public est une frontière d'adaptateur ; le domaine pur vivra dans `internal/domain` (AD-3) | rejet |
| 18 | Blind | La règle 3 double le compilateur | low | Exigée par le critère d'acceptation, c'est un filet lisible | rejet |
| 19 | Blind | Journal de l'erreur 500 sans méthode ni chemin | low | Changerait la signature ; usage rare pour un seul utilisateur | rejet |
| 20 | Blind | Ni 400 ni 422 dans `httpx` | low | Pas encore de route métier | rejet |
| 21 | Blind | `curlimages/curl:latest` non épinglé dans le smoke test | medium | Antérieur à cette story ; contraire à la règle des outils épinglés de `CLAUDE.md` | defer |
| 22 | Blind | Smoke : seulement GET et POST, et un seul budget de 2 s | low | Couvert par les tests unitaires | rejet |

Correctifs de la passe 1 appliqués par le même sous-agent (lignes patch 1 à 9). `make check` est vert.
