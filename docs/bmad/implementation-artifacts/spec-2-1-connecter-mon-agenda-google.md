---
title: 'Story 2.1 : connecter mon agenda Google'
type: 'feature'
created: '2026-12-06'
status: 'done'
baseline_commit: '409ad781d4f3342930cfd376037ca8d1551e6285'
route: 'dispatch'
review_loop_iteration: 0
context:
  - '{project-root}/docs/bmad/implementation-artifacts/epic-2-context.md'
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** Zoltar ne connaît aucune source. Pour synchroniser mon agenda Google perso (FR-2), je dois pouvoir déclarer une source rattachée à un client (ou au contexte perso), puis autoriser Zoltar à la lire, avec un jeton chiffré qui ne sort jamais du noyau.

**Approach:** Le noyau gère les sources (`noyau.sources`, administration sous `/api/admin/sources`) et tout le flux OAuth de connexion de la source :
- lancement avec `state` et PKCE, lié à la session ;
- retour et échange du code ;
- chiffrement AES-256-GCM avec l'identifiant de la source en données associées (`platform/crypto`) ;
- stockage du jeton.

Le client OAuth est celui des sources, distinct de celui de la connexion, avec le seul droit `calendar.readonly`. L'OAuth est derrière le flag `source_google_calendar`, premier flag du noyau.

**Décisions (Lordkode, 2026-12-06) :**
- Un retour réussi répond 200 avec la source en JSON (`connected:true`). L'écran d'administration (6.3) pourra changer ce comportement.
- `cockpit_preview` est retiré dans une PR séparée, après la 2.1 ; `ci.sh compat` sera adapté à ce moment-là.
- La spec reste entière, malgré sa taille (environ 2 800 tokens).

## Boundaries & Constraints

**Always:**
- Toutes les routes passent par la chaîne `/api` (schéma, session, anti-CSRF sur les écritures).
- Erreurs via `httpx`, codes documentés dans le README (test existant).
- `ZOLTAR_TOKEN_KEY` (64 caractères hexadécimaux, 32 octets), `ZOLTAR_GOOGLE_SOURCE_OAUTH_CLIENT_ID` et `ZOLTAR_GOOGLE_SOURCE_OAUTH_CLIENT_SECRET` sont requises par `serve`, sans repli, jamais citées. `migrate` n'en lit aucune.
- Horloge et UUIDv7 injectés ; domaine `sources` en Go pur (AD-3).
- Migration `0005` *expand* seulement : `ci.sh compat` doit passer.
- Aucun jeton, code, `state` ni vérificateur dans les logs ou une réponse.
- La clé ne sert qu'aux jetons (AD-18).

**Never:**
- Lire l'agenda : ce sera la story 2.2.
- Rafraîchir un jeton : c'est la story 2.2, sous verrou consultatif.
- Effacer une source.
- Écran d'administration.
- Ajouter le Go SDK de Google.
- Mettre une valeur par défaut aux nouvelles variables.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----------|--------------|---------------------------|----------------|
| Déclarer | `POST /api/admin/sources` `{"client_id","kind":"google_calendar","label"}` | 201, source UUIDv7, `connected:false`, `enabled:true` | 400 `source_invalid` (kind inconnu, label vide ou de plus de 100 caractères), 404 `client_not_found`, 409 `client_retired`, 400 `invalid_body` |
| Lister | `GET /api/admin/sources` | 200, toutes les sources (`id`, `client_id`, `kind`, `label`, `enabled`, `connected`, `connected_at`, `created_at`), sans jeton | — |
| Désactiver / réactiver | `POST /api/admin/sources/{id}/disable` ou `/enable` | 200 et la source ; le jeton est gardé | 404 `source_not_found` |
| Lancer l'OAuth | `GET /api/admin/sources/{id}/oauth/start`, flag activé | 302 vers Google : `scope=…/calendar.readonly` seul, `state`, `code_challenge_method=S256`, `access_type=offline`, `prompt=consent`, client des sources | flag désactivé : 404 `feature_disabled` ; 404 `source_not_found` |
| Retour réussi | `GET /api/admin/sources/oauth/callback?state&code`, même session, moins de 10 min | 200 et la source (`connected:true`) ; jeton chiffré stocké, `connected_at` posé, même `id` qu'avant si on reconnecte | — |
| Retour refusé | `state` inconnu, déjà utilisé ou d'une autre session | rien n'est stocké | 400 `source_oauth_state_invalid` |
| Retour expiré | plus de 10 min | rien n'est stocké | 400 `source_oauth_expired` |
| Refus chez Google | `error=access_denied` | rien n'est stocké | 400 `source_oauth_denied` |
| Droit décoché | jeton sans `calendar.readonly`, ou sans jeton de rafraîchissement | rien n'est stocké | 400 `source_oauth_scope_missing` |
| Google injoignable | l'échange du code échoue | rien n'est stocké | 502 `source_oauth_provider_unavailable` |

</frozen-after-approval>

## Code Map

- `migrations/0005_noyau_sources.sql` (nouveau) :
  - `noyau.sources` (`id`, `client_id` FK `noyau.clients`, `kind` CHECK `google_calendar`, `label`, `enabled`, `created_at`) ;
  - `noyau.source_tokens` (`source_id` PK FK, `ciphertext bytea`, `connected_at`) ;
  - `noyau.source_oauth_transactions` (`state_hash` PK, `source_id`, `session_hash`, `code_verifier`, `created_at`) ;
  - ligne `source_google_calendar` désactivée dans `noyau.flags`.
  - `migrations.MinSchemaVersion` passe à 5.
- `internal/platform/crypto/` (nouveau) : `NewTokenCipher(key []byte)`, `Seal(plain, aad)` et `Open(ct, aad)` via `cipher.NewGCMWithRandomNonce`. Aucun import de module.
- `internal/config/config.go` :
  - `TokenKeyFrom` (hexadécimal, exactement 32 octets, valeur jamais citée) ;
  - `GoogleSourceClientIDFrom` et `GoogleSourceClientSecretFrom` (`requiredSecret`) ;
  - champs de `Config`.
- `internal/noyau/internal/sources/` (nouveau, Go pur) :
  - `Source` et `Kind` ;
  - `NormalizeLabel`, sur le modèle de `clients.NormalizeName` ;
  - `Service.Declare`, `List`, `SetEnabled` ;
  - port `Store` ;
  - erreurs `ErrInvalid`, `ErrNotFound`, `ErrClientNotFound`, `ErrClientRetired`.
- `internal/noyau/internal/sourcesdb/` (nouveau) : implémentation pgx de `Store`. Le client est vérifié et la source insérée dans une même transaction.
- `internal/noyau/internal/sourceauth/` (nouveau) : `Start` et `Callback`, sur le modèle de `access/handlers.go` :
  - transaction repérée par le SHA-256 du `state`, consommée par `DELETE … RETURNING` ;
  - session comparée par le hash du cookie `__Host-zoltar_session` ;
  - `oauth2.Config` avec `AuthStyleInParams` ;
  - jeton `oauth2.Token` sérialisé en JSON puis chiffré, avec l'id de la source en données associées ;
  - `UPSERT` dans `source_tokens`.
- `internal/noyau/internal/admin/sources.go` (nouveau) : handlers JSON. Réutiliser `decode` et `fail` d'`admin.go`.
- `internal/noyau/sources.go` (nouveau) :
  - `SourceGoogleCalendar Flag = "source_google_calendar"` ;
  - `SourcesConfig` ;
  - `NewSources(db, flags, cipher, cfg, now, newID, log)` ;
  - les méthodes d'`Admin` : `ListSources`, `DeclareSource`, `EnableSource`, `DisableSource`, `StartSourceOAuth` (derrière `RequireFlag`) et `SourceOAuthCallback`.
  - `AdminService` embarque `*SourcesService`.
- `internal/httpapi/httpapi.go` : 6 entrées dans `coreRoutes`. Le préfixe `admin` est déjà réservé.
- `cmd/zoltar-api/main.go` : `coreFlags()` renvoie `noyau.SourceGoogleCalendar` ; câblage de `NewSources`, avec `uuid.NewV7`, `time.Now` et `crypto`.
- `scripts/smoke.sh` et `scripts/ci.sh` (`compat`) : nouvelles variables factices. Le smoke vérifie :
  - la déclaration ;
  - le 404 `feature_disabled` de `oauth/start` ;
  - puis, flag activé, le 302 vers Google avec `calendar.readonly` ;
  - `callback` sans transaction : 400.
- `README.md` : routes, codes et variables. `bruno/` : requêtes des sources.

## Tasks & Acceptance

**Execution:**
- [x] `internal/platform/crypto/` -- chiffreur et tests (aller-retour ; autre AAD rejetée ; texte altéré rejeté ; clé de mauvaise taille refusée) -- AD-18
- [x] `internal/config/` -- trois variables et tests (absente, clé non hexadécimale, mauvaise longueur, valeur jamais dans le message) -- fail-fast
- [x] `migrations/0005_noyau_sources.sql` et `migrations.go` -- tables, flag, `MinSchemaVersion` -- AD-2, AD-14
- [x] `internal/noyau/internal/sources/` et `sourcesdb/` -- domaine pur, store pgx, tests (dont l'intégration) -- FR-2
- [x] `internal/noyau/internal/sourceauth/` -- lancement et retour, tests contre un faux serveur de jetons couvrant toute la matrice -- AD-22
- [x] `internal/noyau/internal/admin/sources.go`, `internal/noyau/sources.go` -- handlers et paquet public -- AD-22
- [x] `internal/httpapi/httpapi.go`, `cmd/zoltar-api/main.go` -- routes et câblage -- AD-23
- [x] `scripts/smoke.sh`, `scripts/ci.sh`, `README.md`, `bruno/` -- smoke, compat, docs -- NFR

**Acceptance Criteria:**
- Given une source connectée, when on lit `noyau.source_tokens`, then le texte chiffré ne contient pas le jeton en clair. Déchiffré avec l'id d'une autre source, il est rejeté (test d'intégration).
- Given une source déconnectée puis reconnectée, when le retour réussit, then son `id` est le même et l'ancien jeton est remplacé.
- Given une source désactivée puis réactivée, then son jeton est intact.
- Given les logs et toutes les réponses de la matrice, then aucun jeton, code, `state` ni vérificateur n'y figure (test qui capture les logs).
- Given `serve` sans `ZOLTAR_TOKEN_KEY`, then le code de sortie est 1 et la variable est citée sans valeur. `migrate` démarre sans elle.

## Design Notes

- L'URI de retour est fixe : `${ZOLTAR_PUBLIC_URL}/api/admin/sources/oauth/callback`. Google n'accepte que des URI déclarées à l'avance, une par source est impossible. L'id de la source vient de la transaction. C'est le seul écart avec la forme `/api/admin/sources/{id}/oauth/...` d'AD-22. Le motif `/api/admin/sources/oauth/callback` n'entre pas en conflit avec `/api/admin/sources/{id}/...`, qui a un segment de plus.
- Ni cookie de transaction ni `nonce` : le `state` (256 bits) repère la transaction, et la session (cookie `SameSite=Lax`, envoyé sur la redirection de Google) la lie à moi. Pas d'OIDC : aucun ID token.
- `prompt=consent` et `access_type=offline` garantissent un jeton de rafraîchissement à chaque connexion.
- **Prérequis humain**, à consigner avant toute mise en prod :
  - créer le client OAuth « sources » dans la console Google, avec l'URI de retour de chaque environnement ;
  - mettre l'app en « In production » avant de connecter l'agenda perso en prod ;
  - ajouter les trois secrets dans zoltar-infra (`compose.app.yml` et `secrets.sops.env`).

## Verification

**Commands:**
- `make check` -- attendu : tout passe, `compat` compris (migration 0005 *expand*).

## Implementation Notes

- Base : la branche a été avancée en *fast-forward* sur `origin/develop` (PR #17, étape `ci.sh compat`), absente du `develop` local au moment du `baseline_commit` ; sans elle, `compat` n'existait pas.
- `sourceauth` ne répond pas lui-même : `Start` renvoie l'URL du fournisseur et `Callback` l'id de la source, avec des erreurs `httpx` typées ; `admin/sources.go` écrit la redirection et le JSON de la source (une seule forme `SourceJSON`). Le budget du retour (`SourceCallbackBudget`, 5 s) couvre l'échange, l'écriture du jeton et la relecture ; `TestTimeBudgets` le tient sous le budget d'arrêt avec la chaîne `/api`.
- Le lancement **et** le retour sont derrière `source_google_calendar` (revue : « désactivé, l'OAuth est refusé ») : flag désactivé entre lancement et retour, 404 `feature_disabled`, transaction non consommée (elle expire), rien n'est stocké.
- L'échange du code reçoit l'échéance de la requête moins `DBTimeout` : l'écriture du jeton et la relecture de la source gardent leur temps ; un échange coupé reste 502 `source_oauth_provider_unavailable`.
- Le champ `scope` de la réponse de jeton est exigé : absent, le droit est tenu pour non accordé (`source_oauth_scope_missing`). Google le renvoie toujours.
- L'échéance du jeton (`Expiry`) est recalculée sur l'horloge injectée à partir d'`expires_in` (oauth2 la tire de `time.Now`).
- Le state est comparé par son SHA-256 (clé primaire) ; la transaction d'une autre session est consommée puis refusée, comme le veut « consommée par `DELETE … RETURNING` ».
- `noyau.Admin` gagne six méthodes et `NewAdmin` un troisième argument (`*SourcesService`).
- `CLAUDE.md` n'est pas modifié (réservé à l'humain) : entrée ajoutée à `deferred-work.md`.

## Spec Change Log

## Review Triage Log

Revue : Blind Hunter, Edge Case Hunter, Verification Gap (voie complète). 26 remarques, aucune intent_gap ni bad_spec.

| # | Remarque | Verdict | Preuve | Route |
|---|---|---|---|---|
| E1, E2, B6 | L'échange peut épuiser le budget de 5 s : écriture du jeton ou relecture coupées après l'émission du jeton (jeton perdu, ou 503 alors que la source est connectée) | medium | `dbCtx` dérivé du même contexte que `Exchange` | patch (échéance de l'échange = budget − `dbTimeout`, test) |
| E7, B1 | Le flag n'arrête pas le retour : un retour après désactivation stocke le jeton | low | Seul `StartSourceOAuth` passe par `RequireFlag` ; l'intention dit « désactivé, l'OAuth est refusé » | patch (retour derrière le flag) |
| B7 | Réponse du retour sans `Cache-Control: no-store` | low | `OAuthCallback` ne pose pas l'en-tête | patch |
| V1 | Purge des transactions expirées non testée | low | Jamais plus d'une transaction en table dans les tests | patch (test) |
| V2 | Fenêtre de 10 min testée seulement côté expiré | low | Aucun retour réussi à 9 min 59 s | patch (test) |
| B5 | Accès concurrents sans verrou dans le test d'intégration | low | `h.tokens.fail` et `h.bodies` écrits hors verrou | patch |
| V3 | `TestLoadNeverLeaksSecrets` pose la clé invalide après `Load` | low | `config_test.go:180-189` | patch |
| B9b | `config.TokenKeySize` et `crypto.KeySize` définis deux fois | low | `config` ne peut pas importer `platform` (AD-1) | patch (test d'égalité dans `cmd`) |
| B8 | Dossier Bruno impossible à rejouer dans l'ordre ; `localhost` en dur | low | seq 6 et 7 attendent deux états du flag | patch |
| B12 | Le contexte de l'epic 2 dit `/api/admin/sources/{id}/oauth/...` pour tout le flux | low | URI de retour fixe (Design Notes) | patch (une ligne) |
| B3 | Ancien jeton de rafraîchissement jamais révoqué à la reconnexion | medium | `prompt=consent` émet un jeton à chaque connexion | defer |
| V4 | Câblage du secret des sources dans `main` non vérifié | low | Smoke sans échange | defer |
| B9 | Pas de version de clé dans le texte chiffré | low | Rotation impossible sans reconnexion | defer |
| E3, E4, B2 | Connexion possible d'une source désactivée ou d'un client retiré | low | Sans effet : aucune lecture avant 2.2, qui applique `enabled` et le retrait dans `NeededSources` | rejet |
| E5 | `truncate` peut couper un caractère UTF-8 | low | `error` est une valeur ASCII de la RFC 6749, même code que la connexion | rejet |
| E6, B4 | Purge des transactions au seul lancement | low | Même conception que la connexion (1.4) ; une ligne par navigation de ma session, vérificateur inutile sans le code | rejet |
| E8 | État « déconnectée » inatteignable | false | Le critère décrit une reconnexion ; testée (même `id`, jeton remplacé) | rejet |
| B10 | Codes 401 et 503 de la chaîne absents des lignes de route du README | low | Documentés une fois pour toute la chaîne `/api` | rejet |
| B11 | `noyau.TokenCipher` exige `Open`, inutilisé | low | Utilisé dès 2.2 (lecture du jeton) | rejet |
| B13 | Index et `CHECK` absents dans 0005 | low | Tables de quelques lignes ; longueur du libellé tenue par le domaine, comme `clients.name` | rejet |
| B14a | Cas de base en panne non testés pour `enable` et `oauth/start` | low | Même chemin `fail` que les routes testées | rejet |
| B14b | Un `state` brûlé par une autre session bloque la connexion | false | Il faudrait connaître le `state`, présent seulement dans le navigateur de l'utilisateur | rejet |
| B15 | `CLAUDE.md` ne cite pas les variables, `platform/crypto` ni les routes des sources | low | Édition réservée à l'humain | defer (entrée existante ; proposé à Lordkode) |
