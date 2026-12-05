---
title: 'Story 1.6 : interrupteur de module et flags de livraison'
type: 'feature'
created: '2026-12-05'
status: 'done'
route: 'dispatch'
review_loop_iteration: 0
baseline_commit: '40684cb3d50f307d54aee940d0bdb93c4eeacafd'
context:
  - '{project-root}/docs/bmad/implementation-artifacts/epic-1-context.md'
  - '{project-root}/CLAUDE.md'
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** On ne peut ni éteindre une brique, ni cacher une fonctionnalité inachevée, sans redéployer (FR-25, FR-26, AD-17). Le module `cockpit` n'existe pas encore.

**Approach:** Le noyau gère deux tables : l'interrupteur de chaque brique, allumé à la migration, et les flags, créés désactivés à la migration. L'administration les bascule sous `/api/admin`. Brique éteinte, `/api/cockpit/...` répond 503 `module_disabled`. Une route derrière un flag désactivé répond 404 `feature_disabled`. Un basculement prend effet en 5 s au plus (cache). Le module `cockpit` naît avec son paquet public, enregistré par `cmd`.

## Boundaries & Constraints

**Always:**
- Toutes les routes passent la chaîne `/api` (schéma → session → anti-CSRF). L'interrupteur se contrôle après elle et ne touche que `/api/cockpit/...`. `/api/admin`, `/api/me`, `/api/logout`, `/api/flags` et le futur `/api/sync` restent servis brique éteinte.
- Seuls les modules et les flags **déclarés dans le code** existent pour l'api :
  - un module est enregistré par `cmd` ;
  - un flag est une constante du paquet public de son module, enregistrée par `cmd`.
- Un flag déclaré mais absent de la base compte comme désactivé. Une ligne en base sans déclaration est ignorée.
- Basculer est idempotent : activer un flag actif répond 200 sans rien changer. L'horloge est injectée pour `updated_at`.
- Cache de lecture de 5 s au plus, par processus. Un basculement vide le cache du processus qui le fait. Une panne de base pendant un contrôle donne 503 `database_unavailable`, jamais une ouverture.

- **Décision (démonstration)** : le cockpit déclare le flag `cockpit_preview`, désactivé par la migration, et une seule route, `GET /api/cockpit/preview`, gardée par ce flag : 404 `feature_disabled` désactivé, 200 `{"preview":true}` activé, 503 `module_disabled` brique éteinte. Les deux seront retirés (migration *contract*) quand le premier vrai flag arrivera.
- **Décision (smoke)** : l'image `curlimages/curl` du smoke test est épinglée par digest dans cette story, en commit séparé `chore(ci)`.

**Never:**
- Une valeur de flag ou d'interrupteur venue de l'environnement ou de la configuration.
- La lecture des sources pour une brique éteinte (`SyncConsumer`, epic 2), ni les réglages `cockpit.settings` (epic 4).
- Un écran : l'API seulement.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|---|---|---|---|
| Liste des modules | `GET /api/admin/modules` | 200 `{"modules":[{"name":"cockpit","enabled":true,"updated_at":…}]}` | sans session : 401 |
| Éteindre | `POST /api/admin/modules/cockpit/disable` | 200 ; en 5 s au plus, `/api/cockpit/...` répond 503 `module_disabled`, et `/api/admin/...` reste à 200 | sans en-tête : 403 |
| Rallumer | `POST …/cockpit/enable` | 200 ; en 5 s au plus, le cockpit répond de nouveau | N/A |
| Module inconnu | `POST …/modules/finance/disable` | rien | 404 `module_not_found` |
| Liste des flags | `GET /api/admin/flags` | 200, flags déclarés avec `enabled` et `owner` (module) | N/A |
| Basculer un flag | `POST /api/admin/flags/{name}/enable` ou `/disable` | 200 ; effet en 5 s au plus ; ligne créée si absente | N/A |
| Flag inconnu | nom non déclaré | rien | 404 `flag_not_found` |
| Flags pour le front | `GET /api/flags` | 200 `{"flags":{"<nom>":false}}` | sans session : 401 |
| Route derrière un flag désactivé | base neuve | 404 `feature_disabled` | N/A |

</frozen-after-approval>

## Code Map

- `migrations/0004_noyau_interrupteurs_flags.sql` (nouveau, *expand*) :
  - `noyau.modules(name text PK, enabled boolean NOT NULL, updated_at timestamptz NOT NULL)`, avec la ligne `cockpit` allumée ;
  - `noyau.flags(name text PK, enabled boolean NOT NULL, updated_at timestamptz NOT NULL)`, avec les lignes des flags déclarés, désactivées.

  Les instants de la migration viennent de `now()`, comme `Perso` en 0003. `migrations.MinSchemaVersion` passe à 4.
- `internal/noyau/internal/switches/` (nouveau) -- domaine pur. Registre des modules et flags déclarés, règles « inconnu → erreur » et « absent → désactivé », cache de 5 s avec horloge injectée.
- `internal/noyau/internal/switchesdb/` (nouveau) -- pgx. Lecture des deux tables ; basculement par `INSERT … ON CONFLICT (name) DO UPDATE`, sans écriture si l'état ne change pas.
- `internal/noyau/internal/admin/` -- ajouter les handlers modules et flags, sur le modèle des handlers clients (`fail`, `httpx`, timeout de 2 s).
- `internal/noyau/` (paquet public) :
  - type `Flag` (nom) et port `Flags` : `Enabled(ctx, Flag) (bool, error)` ;
  - port `Modules` : `Enabled(ctx, name) (bool, error)` ;
  - `Admin` gagne les handlers modules et flags, et un handler `GET /api/flags` ;
  - constructeur qui reçoit les modules et flags déclarés.
- `internal/cockpit/cockpit.go` (nouveau) -- paquet public : `const Name = "cockpit"`, le flag `Preview noyau.Flag = "cockpit_preview"`, la liste de ses flags et `Routes(flags noyau.Flags, log) http.Handler`. Il n'importe que le paquet public du noyau et `platform`.
- `internal/httpapi/httpapi.go` -- monter :
  - les nouvelles routes admin et `GET /api/flags` ;
  - `/api/cockpit/` derrière un intercepteur d'interrupteur (port `noyau.Modules`), à l'intérieur de la chaîne `closedAPI`.

  `NewHandler` reçoit le handler du cockpit.
- `cmd/zoltar-api/main.go` -- déclarer le cockpit et ses flags auprès du noyau, puis passer ses routes à `httpapi`.
- `internal/archtest/archtest_test.go` -- ajouter `internal/cockpit/cockpit.go` aux fichiers dont `TestRepository` exige l'analyse. Les règles de brique s'appliquent déjà à tout dossier hors noyau.
- `scripts/smoke.sh` -- épingler `curlimages/curl` par digest (commit `chore(ci)` à part) ; puis, sur la session posée par `psql` : `GET /api/flags` (tous les flags déclarés à `false`), route du flag refusée en 404 `feature_disabled`, `disable` du cockpit puis 503 `module_disabled`, `enable` puis retour.
- `bruno/6-modules-flags/` (nouveau), `README.md`, `CLAUDE.md` (arborescence, routes).

## Tasks & Acceptance

**Execution:**
- [x] Migration 0004 et `MinSchemaVersion` -- tables et lignes initiales.
- [x] `switches` et ses tests sans base -- registre, absent → désactivé, cache (horloge factice), inconnu → erreur.
- [x] `switchesdb` et ses tests d'intégration -- lecture, basculement idempotent, ligne créée si absente.
- [x] `admin` et paquet public du noyau, avec leurs tests -- une ligne par cas de la matrice.
- [x] `internal/cockpit`, `httpapi`, `cmd` et leurs tests -- 503 brique éteinte, admin et session toujours servis, 404 `feature_disabled`.
- [x] Smoke, Bruno, README, CLAUDE.md, archtest.

**Acceptance Criteria:**
- Given une base neuve après `migrate`, when le smoke test lit `/api/flags` puis appelle la route de chaque flag déclaré, then chaque flag est désactivé et chaque route répond 404 `feature_disabled`.
- Given le cockpit éteint, when on appelle `/api/admin/modules` et `/api/me`, then ils répondent 200, tandis que `/api/cockpit/...` répond 503 `module_disabled`.
- Given un basculement fait par un autre processus, when 5 s se sont écoulées, then l'api en tient compte (test du cache avec horloge factice).

## Implementation Notes

## Spec Change Log

## Review Triage Log

Passe 1 : trois relecteurs, 24 remarques (Blind 13, Edge 8, Verif 3), 19 après fusion des doublons.

| # | Source | Remarque | Verdict | Preuve | Route |
|---|---|---|---|---|---|
| 1 | Edge, Blind, Verif | `moduleGate` traite une brique montée mais non déclarée comme une panne de base (503 `database_unavailable`), alors que `RequireFlag` répond 500 | medium | `ErrModuleNotFound` tombe dans `case err != nil` | patch |
| 2 | Verif | Le vidage du cache sur un basculement en échec n'est couvert par aucun test | gap | `TestStoreError` vide le cache par des lectures en échec avant le `Set` | patch |
| 3 | Edge, Blind | Aucun nom de brique réservé : une brique `admin`, `flags`, `me`, `logout`, `sync` ou `noyau` capterait des routes du noyau | medium | `"/api/flags"` coexiste avec `"GET /api/flags"` dans le `ServeMux` | patch |
| 4 | Blind | `const minSchema = 3` dans `httpapi_test.go` alors que le schéma passe à 4 | low | Trompeur pour le lecteur | patch |
| 5 | Edge, Blind | Le verrou du cache est tenu pendant la lecture en base et ignore le contexte ; pas d'amortissement en panne | medium | Une requête attend le détenteur, puis lit à son tour | defer |
| 6 | Verif | Rien ne teste qu'une lecture commencée avant un basculement n'écrase pas le cache vidé | gap | Garantie actuelle tenue par le verrou ; test utile si `read` change (lié à la n° 5) | defer |
| 7 | Blind | `GET /api/flags` n'expose pas l'état des briques au front | low | Pas encore de front ; à trancher avec la SPA (epic 6) | defer |
| 8 | Edge, Blind | `Set` relit hors transaction quand l'upsert ne change rien : un basculement opposé simultané peut être renvoyé | low | Utilisateur unique ; l'état renvoyé reste l'état réel | rejet |
| 9 | Edge | Ligne supprimée entre l'upsert et la relecture | low | Seule une migration *contract* supprime, hors `serve` | rejet |
| 10 | Edge | Une annulation côté client vide le cache | low | Coût : une lecture de plus | rejet |
| 11 | Edge | `NewAdmin` accepte des services nil | low | Seul `cmd` l'appelle, avec des services construits | rejet |
| 12 | Blind | Deux constantes de 2 s | low | Même valeur, contextes distincts | rejet |
| 13 | Blind | Trois registres alignés à la main (`declaredBricks`, `mountedBricks`, migration) | low | Deux tests les tiennent alignés | rejet |
| 14 | Blind | Test migration/registre dans un seul sens | low | Une ligne orpheline est ignorée par conception | rejet |
| 15 | Blind | Pas d'acteur ni d'ancien état dans le journal d'un basculement | low | Utilisateur unique | rejet |
| 16 | Blind | `FrontFlags` porté par l'interface `Admin` | low | Découpage de port, sans effet | rejet |
| 17 | Blind | 503 `module_disabled` sans `Retry-After` | low | Code imposé par AD-17 | rejet |
| 18 | Blind | Bruno : « en 5 s au plus » alors que l'effet est immédiat localement ; collection dépendante de l'ordre | low | Borne correcte ; ordre voulu | rejet |
| 19 | Edge | Doublon de la n° 1 (`moduleGate`) | — | Voir la n° 1 | rejet |

## Design Notes

**Pourquoi un registre dans le code ?** Une ligne en base ne suffit pas : un flag n'existe que si du code le vérifie. Le registre permet de répondre 404 `flag_not_found` à une faute de frappe, au lieu d'activer un flag que personne ne lit. Il permet aussi au smoke de vérifier tous les flags déclarés. La migration crée les lignes pour que la liste et l'état soient lisibles en SQL. Le code ne dépend pas de leur présence.

**Cache.** Une lecture en base par requête pour chaque contrôle serait correcte, mais AD-17 autorise 5 s de retard. Les tâches `sync` sont d'autres processus : le cache local ne peut pas être invalidé d'un processus à l'autre, d'où la borne de 5 s plutôt qu'un effet immédiat partout.

## Verification

**Commands:**
- `export PATH=/usr/local/go/bin:$PATH && make check` -- expected: tout vert, `db-tests` et smoke compris.
