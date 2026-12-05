---
title: 'Story 1.5 : déclarer et retirer des clients'
type: 'feature'
created: '2026-12-05'
status: 'done'
route: 'dispatch'
review_loop_iteration: 0
baseline_commit: 'd372dc7c4d28accb56266015fffa5e1786c44b60'
context:
  - '{project-root}/docs/bmad/implementation-artifacts/epic-1-context.md'
  - '{project-root}/CLAUDE.md'
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** Aucun client n'existe : l'utilisateur ne peut ni déclarer un client, ni le retirer, sans toucher au code (FR-1, AD-26). Les epics suivants ont besoin d'un `client_id` jamais nul, contexte perso compris.

**Approach:** Le noyau crée la table `noyau.clients`. Le contexte perso y est une ligne `kind = personal`, créée par migration avec un identifiant fixe, ni retirable ni réactivable. Des commandes `POST` sous `/api/admin/clients` déclarent, retirent et réactivent un client ; `GET` les liste, retirés compris. Le paquet public du noyau expose la lecture des clients, retirés compris.

## Boundaries & Constraints

**Always:**
- Routes derrière la chaîne `/api` des stories 1.3 et 1.4 (schéma → session → anti-CSRF), sans exception. Les écritures sont des `POST` nommés d'après l'intention (AD-21) et les clés JSON en `snake_case`.
- Un client a :
  - un identifiant UUIDv7, produit par un générateur injecté ;
  - un `kind` (`personal` ou `client`), un `name` et un `created_at` ;
  - un `retired_at`, nul s'il est actif.
- Les dates viennent de l'horloge injectée, jamais de `now()` SQL ni de `time.Now()` dans le domaine.
- Nom : espaces de début et de fin retirés, de 1 à 100 caractères, sans caractère de contrôle.
- Les règles (nom valide, contexte perso immuable) sont en Go pur, testées sans base. Le domaine n'importe ni `net/http`, ni `pgx`, ni `platform` (AD-3).
- Retirer un client déjà retiré, ou réactiver un client actif, réussit sans rien changer : `retired_at` garde sa première valeur.
- Aucun nom de client réel dans le repo : tests, smoke et collection Bruno n'emploient que des noms fictifs.

- **Décision (perso)** : le contexte perso s'appelle `Perso`.
- **Décision (unicité)** : un nom est unique sans tenir compte de la casse, contre tous les clients, retirés compris. Un nom retiré se réactive, il ne se redéclare pas.
- **Décision (ordre)** : la liste donne le contexte perso d'abord, puis les clients par nom sans tenir compte de la casse, actifs et retirés mêlés.

**Never:**
- Effacement définitif (epic 10), rattachement de sources (epic 2), renommage d'un client.
- `DELETE`, `PUT` ou `PATCH` sur un client.
- Un `client_id` nul, ou un second contexte perso.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|---|---|---|---|
| Liste, base migrée | `GET /api/admin/clients` | 200, le contexte perso y figure, seul de son `kind` | sans session : 401 |
| Déclarer | `POST /api/admin/clients` `{"name":"  Client A "}` | 201, client `Client A`, UUIDv7, actif ; il apparaît dans la liste | sans en-tête : 403 |
| Nom vide | `{"name":"   "}` ou champ absent | rien de créé | 400 `client_name_invalid` |
| Nom trop long ou avec contrôle | 101 caractères, ou `\n` | rien de créé | 400 `client_name_invalid` |
| Corps illisible | JSON invalide, champ inconnu, plus de 4 Kio | rien de créé | 400 `invalid_body` |
| Nom en double | nom déjà pris, à la casse près, même par un client retiré (`Perso` compris) | rien de créé | 409 `client_name_taken` |
| Retirer | `POST …/{id}/retire`, client actif | 200, `retired_at` posé ; toujours listé et exposé par le paquet public | N/A |
| Réactiver | `POST …/{id}/reactivate`, client retiré | 200, `retired_at` nul | N/A |
| Contexte perso | `retire` ou `reactivate` sur le perso | inchangé | 409 `personal_context_immutable` |
| Inconnu | `{id}` absent ou mal formé | rien | 404 `client_not_found` |

</frozen-after-approval>

## Code Map

- `migrations/0003_noyau_clients.sql` (nouveau) -- `noyau.clients(id uuid PK, kind text CHECK IN ('personal','client'), name text NOT NULL, created_at timestamptz NOT NULL, retired_at timestamptz)`, plus :
  - un index unique partiel qui garantit un seul `kind = 'personal'` ;
  - `CHECK (kind = 'client' OR retired_at IS NULL)` ;
  - un index unique sur `lower(name)` ;
  - l'insertion du contexte perso avec l'identifiant fixe `00000000-0000-7000-8000-000000000001`. Son `created_at` est le seul instant pris par la migration elle-même, car aucune horloge n'est injectée dans `migrate`.

  `MinSchemaVersion` passe à 3. C'est un *expand*.
- `internal/noyau/internal/clients/` (nouveau) -- domaine pur : type `Client`, `NormalizeName`, règles de retrait et de réactivation, erreurs de domaine (`ErrNameInvalid`, `ErrNameTaken`, `ErrPersonalImmutable`, `ErrNotFound`). Ports `IDs` (UUIDv7, standard `uuid.NewV7` dans l'adaptateur seulement) et horloge.
- `internal/noyau/internal/clientsdb/` (nouveau) -- adaptateur pgx. La violation de l'index d'unicité (SQLSTATE 23505) devient `ErrNameTaken`, ce qui couvre aussi deux déclarations simultanées. Retrait et réactivation se font en un `UPDATE … RETURNING`.
- `internal/noyau/internal/admin/` (nouveau) -- adaptateur HTTP `/api/admin/clients`. Il décode le corps (`DisallowUnknownFields`, `MaxBytesReader` de 4 Kio) et traduit les erreurs de domaine en `httpx`. Réponse : `{"clients":[…]}` pour la liste, le client seul pour les commandes, `retired_at` en RFC 3339 UTC ou `null`.
- `internal/noyau/noyau.go` -- paquet public :
  - type `Client` et port `Clients` (`List(ctx) ([]Client, error)`, retirés compris) ;
  - fonction `PersonalClientID()`, qui renvoie l'identifiant fixe ;
  - `Access` gagne les handlers admin, ou un nouveau port `Admin` monté par `httpapi`. Choisir le plus simple sans casser l'archtest.
- `internal/httpapi/httpapi.go` -- monter `GET /api/admin/clients`, `POST /api/admin/clients`, `POST /api/admin/clients/{id}/retire` et `POST /api/admin/clients/{id}/reactivate` dans le mux `routes` existant (derrière `closedAPI`). Faux noyau dans les tests.
- `cmd/zoltar-api/main.go` -- injecter l'horloge et le générateur d'UUIDv7.
- `internal/platform/pgtest`, `internal/noyau/access_integration_test.go` -- modèles pour les tests d'intégration (`pgtest.New`, horloge factice).
- `scripts/smoke.sh` -- après `migrate`, créer une session par `psql` : une ligne `noyau.sessions` dont `id_hash = sha256('<valeur du cookie>')`, avec l'adresse autorisée du smoke. Vérifier ensuite :
  - `GET /api/admin/clients` sans session → 401, avec session → 200 et le contexte perso ;
  - `POST` d'un client fictif → 201 ;
  - `retire` du perso → 409.
- `bruno/5-admin-clients/` (nouveau) -- liste, déclarer, retirer, réactiver, perso immuable, nom en double. L'identifiant du client déclaré passe d'une requête à l'autre par une variable posée en script.
- `README.md`, `CLAUDE.md` (arborescence) -- routes et paquets.

## Tasks & Acceptance

**Execution:**
- [x] `migrations/0003_noyau_clients.sql`, `MinSchemaVersion` -- table, contraintes et contexte perso.
- [x] `internal/noyau/internal/clients/` + tests sans base -- normalisation du nom, règles du perso, idempotence.
- [x] `internal/noyau/internal/clientsdb/` + tests d'intégration -- création, liste ordonnée, unicité (y compris en concurrence), retrait, réactivation, perso unique (un second `INSERT` `personal` échoue).
- [x] `internal/noyau/internal/admin/` + tests -- une ligne par cas de la matrice.
- [x] `internal/noyau/noyau.go`, `internal/httpapi/`, `cmd/zoltar-api/main.go` + tests -- port public, montage derrière la chaîne, câblage.
- [x] `scripts/smoke.sh`, `bruno/5-admin-clients/`, `README.md`, `CLAUDE.md` -- vérification sur l'image, requêtes, documentation.

**Acceptance Criteria:**
- Given l'image après `migrate`, when le smoke test appelle `/api/admin/clients` avec une session, then il obtient le contexte perso, déclare un client fictif (201) et se voit refuser le retrait du perso (409 `personal_context_immutable`).
- Given un client retiré, when le paquet public du noyau liste les clients, then le client y figure avec son `retired_at`.
- Given le repo, when on cherche un nom de client, then on n'en trouve aucun de réel : seulement des noms fictifs dans les tests, le smoke et Bruno.

## Implementation Notes

- `PersonalClientID()` est une fonction et non une constante : `uuid.UUID` (bibliothèque standard, Go 1.27) est un tableau, que Go n'admet pas en constante, et une variable exportée serait réassignable par n'importe quel paquet. Sa valeur est vérifiée contre la migration par `TestPersonalClientID` (intégration).
- Port `Admin` séparé d'`Access` : `httpapi.NewHandler` reçoit un paramètre de plus ; `*noyau.ClientsService` implémente `Clients` et `Admin`.
- Retrait et réactivation : `SELECT … FOR UPDATE`, règle du domaine en Go pur, puis `UPDATE … RETURNING` dans la même transaction ; rien n'est écrit si la règle ne change rien (idempotence).
- Identifiants UUID passés à pgx par `pgtype.UUID` (pas de codec natif pour `uuid.UUID` de la bibliothèque standard).

## Spec Change Log

## Review Triage Log

Passe 1 : trois relecteurs, 21 remarques (Blind 12, Edge 8, Verif 1).

| # | Source | Remarque | Verdict | Preuve | Route |
|---|---|---|---|---|---|
| 1 | Verif | `ClientsService.ReactivateClient` n'est exercé par aucun test | gap | Les tests passent par `fakeAdmin` ou par `admin.Handler` directement, et le smoke ne réactive rien | patch |
| 2 | Edge, Blind | Les caractères invisibles ou bidi (U+200B, U+FEFF, U+202E, U+2028) passent `NormalizeName` | medium | `unicode.IsControl` ne couvre que `Cc` : `Client A` + U+200B contourne l'unicité | patch |
| 3 | Blind | `PersonalClientID` est une variable exportée, modifiable par n'importe quel paquet | low | `var` dans `clients.go` ; une fonction suffit à la protéger | patch |
| 4 | Blind | Rien ne vérifie que le domaine reste pur (AD-3) | medium | `internal/archtest` n'a aucune règle sur `net/http`, `pgx` ou `platform` pour un domaine | defer |
| 5 | Blind | `curlimages/curl:latest` utilisé par un appel de plus | medium | Antérieur à la story, déjà reporté | defer |
| 6 | Edge, Blind | Formes NFC et NFD d'un même nom acceptées toutes les deux | low | Saisie NFD rare dans un navigateur ; le correctif ajoute la dépendance `x/text/unicode/norm` | rejet |
| 7 | Edge | Espaces internes multiples ou insécables (`Client  A`) | low | La règle figée ne retire que les espaces de bord ; cas improbable | rejet |
| 8 | Edge, Blind | `lower()` ne replie pas `ß`, le sigma final ni le signe Kelvin | low | Cas improbables dans des noms de clients ; le correctif demande une collation ICU | rejet |
| 9 | Edge, Blind | Toute erreur hors domaine donne 503, et une annulation est journalisée en erreur | low | Pour un handler qui ne fait qu'interroger la base, ce sont des pannes de base ; collision d'UUIDv7 pratiquement impossible | rejet |
| 10 | Edge | `change` pourrait modifier d'autres champs que `retired_at` | false | Seuls `Client.Retire` et `Client.Reactivate` sont passés, et ils ne touchent que `RetiredAt` | rejet |
| 11 | Edge | Port public dans `clients.go` plutôt que `noyau.go` | false | Même paquet, découpage en fichiers sans effet | rejet |
| 12 | Blind | La base ne contraint pas le nom (vide, espaces, longueur) | low | Seul le domaine écrit ; une contrainte serait une garde de plus | rejet |
| 13 | Blind | Le test « plus de 4 Kio » ne prouve pas la limite | false | La ligne « plus de 4 Kio d'espaces » (JSON valide puis 4 Kio d'espaces) donnerait 201 sans `MaxBytesReader` | rejet |
| 14 | Blind | Smoke partiel (pas de retrait d'un client ordinaire, ni de doublon) | low | Critères d'acceptation tenus ; la transaction est testée sur un vrai Postgres en intégration | rejet |
| 15 | Blind | Types dupliqués entre le paquet public et le domaine | low | Découplage voulu : le paquet public ne dépend pas de la forme interne | rejet |
| 16 | Blind | Requêtes Bruno dépendantes de l'ordre ; pas de cas 404 ni 400 | low | Enchaînement voulu, documenté par la variable `clientId` | rejet |
| 17 | Blind | Port `Clients` sans `Get(id)` | low | Aucun consommateur dans cette story ; à ajouter avec le premier besoin | rejet |
| 18 | Blind | Règles d'unicité différentes entre les faux stockages de test (`EqualFold`) et la base (`lower`) | low | Seuls les tests unitaires emploient `EqualFold` ; l'intégration teste la vraie règle | rejet |
| 19 | Edge | Collision de clé primaire traduite en 503 | low | Doublon de la n° 9 | rejet |
| 20 | Blind | Normaliser NFC (doublon de la n° 6) | low | Voir la n° 6 | rejet |
| 21 | Blind | Annulation journalisée en erreur (doublon de la n° 9) | low | Voir la n° 9 | rejet |

## Design Notes

**Identifiant fixe du perso.** Le même identifiant dans tous les environnements donne une valeur Go fixe (`noyau.PersonalClientID()`), utilisable sans requête par les epics suivants, et des tests reproductibles. Il est au format UUIDv7 (version 7, variante RFC 9562).

**Unicité par index plutôt que par lecture préalable.** Un `SELECT` suivi d'un `INSERT` laisse passer deux déclarations simultanées. L'index unique ferme cette course, et l'erreur 23505 est traduite en `client_name_taken`.

**Pourquoi trois paquets ?** Le domaine `clients` reste pur (AD-3) et testable sans base. `clientsdb` et `admin` sont ses adaptateurs, comme le prévoit le découpage `domain`/`postgres`/`http` de l'architecture.

## Verification

**Commands:**
- `export PATH=/usr/local/go/bin:$PATH && make check` -- expected: tout vert, `db-tests` et smoke compris.
