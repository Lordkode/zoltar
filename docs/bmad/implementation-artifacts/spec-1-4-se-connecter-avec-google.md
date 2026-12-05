---
title: 'Story 1.4 : se connecter avec Google'
type: 'feature'
created: '2026-12-05'
status: 'done'
route: 'dispatch'
review_loop_iteration: 0
baseline_commit: '537b5339d7e0cd9735017220a2f7ab9deb5954b7'
context:
  - '{project-root}/docs/bmad/implementation-artifacts/epic-1-context.md'
  - '{project-root}/CLAUDE.md'
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** `/api` refuse tout, parce que `noyau.ClosedSessions` est l'unique port de session (story 1.3) : l'utilisateur ne peut pas se connecter, et rien ne garantit que lui seul le pourra (NFR-1, AD-16).

**Approach:** Le noyau implémente la connexion OIDC Google (client OAuth dédié, `state` + `nonce` + PKCE en base, usage unique, 10 min) et la session en base (256 bits, 12 h glissantes, 7 j au plus). Il remplace `ClosedSessions` derrière le même port, sans toucher à la chaîne `/api` de la 1.3. `serve` exige quatre nouvelles variables.

## Boundaries & Constraints

**Always:**
- `serve` exige `ZOLTAR_PUBLIC_URL`, `ZOLTAR_ALLOWED_EMAIL`, `ZOLTAR_LOGIN_OAUTH_CLIENT_ID` et `ZOLTAR_LOGIN_OAUTH_CLIENT_SECRET`, sans valeur de repli. Toutes les variables manquantes sont citées d'un coup, et aucun secret n'apparaît dans les messages. `healthcheck` et `migrate` ne les lisent pas.
- La connexion n'est acceptée que si `email_verified` est vrai et que l'adresse est égale à `ZOLTAR_ALLOWED_EMAIL`, sans tenir compte de la casse.
- Cookies `HttpOnly`, `Secure`, `SameSite=Lax`, `Path=/`, sans `Domain`. La session ne porte que son identifiant aléatoire de 256 bits.
- La base ne garde que le SHA-256 des identifiants de session et de transaction. Une transaction est consommée par une suppression atomique, qu'elle réussisse ou non.
- La session est refusée après 12 h sans activité ou au-delà de 7 jours. Chaque requête authentifiée la prolonge, dans la limite des 7 jours.
- Une panne de base pendant la lecture de la session donne 503 `database_unavailable`, et non plus 500.
- Aucun code OIDC, jeton, `state`, `nonce`, vérificateur PKCE ni identifiant de session dans les journaux.
- L'horloge est injectée : les tests d'expiration n'attendent pas.

- **Décision (chemins)** : `GET /auth/login` et `GET /auth/callback` hors de `/api`, derrière `schemaGate` mais sans session ; `POST /api/logout` et `GET /api/me` derrière la chaîne de la 1.3, inchangée et sans liste d'exemptions. L'URI de retour est `${ZOLTAR_PUBLIC_URL}/auth/callback`.
- **Décision (retour)** : en cas de succès, 302 vers `${ZOLTAR_PUBLIC_URL}/` (404 jusqu'à la story 6.1) ; en cas d'échec, JSON `{"error":{"code","message"}}` avec le statut de la matrice.

**Never:**
- Contacter Google au démarrage ou pendant les tests : les points de terminaison de Google sont des constantes, et les tests utilisent un faux fournisseur.
- Exempter un environnement de la session ou du cookie `Secure`.
- Écran de connexion (story 6.2) ou stockage des jetons Google : seul l'ID token sert, puis il est jeté.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|---|---|---|---|
| Lancement | route de lancement, sans session | ligne `noyau.oauth_transactions`, cookie de transaction (10 min), 302 vers Google avec `state`, `nonce`, `code_challenge` S256 | schéma ancien : 503 `schema_incompatible` |
| Retour valide | `state` égal à celui du cookie, ID token valide, adresse autorisée et vérifiée | ligne `noyau.sessions`, cookie de session, transaction supprimée | N/A |
| Autre adresse | `email` ≠ autorisée | aucune session | 403 `login_email_not_allowed` |
| Adresse non vérifiée | `email_verified` faux | aucune session | 403 `login_email_not_verified` |
| `state` invalide | cookie absent, transaction inconnue ou déjà utilisée, `state` différent | aucune session | 400 `login_state_invalid` |
| Transaction expirée | plus de 10 min | aucune session, ligne supprimée | 400 `login_expired` |
| Refus chez Google | paramètre `error` au retour | aucune session | 403 `login_denied` |
| ID token invalide | signature, audience, expiration ou `nonce` | aucune session | 400 `login_id_token_invalid` |
| Google injoignable | échange du code en échec | aucune session, détail journalisé sans le code | 502 `login_provider_unavailable` |
| Session inactive / trop vieille | 12 h sans requête / 7 jours dépassés | 401 `unauthenticated` | N/A |
| Moi | `GET /api/me` avec session | 200 `{"email":"…"}` | N/A |
| Déconnexion | `POST` de déconnexion, session et `X-Zoltar-Request: 1` | 204, ligne supprimée, cookie effacé ; la session suivante est refusée | sans en-tête : 403 (chaîne 1.3) |

</frozen-after-approval>

## Code Map

- `internal/config/config.go` -- `Load` : ajouter `PublicURL`, `AllowedEmail`, `LoginClientID`, `LoginClientSecret` à `Config`, chacune lue par une fonction `…From(getenv)`. `PublicURL` est absolue, sans chemin, requête ni fragment, `https` (ou `http` sur `localhost`/`127.0.0.1`), stockée sans `/` final. L'adresse doit contenir `@`. `DBFrom` et `PortFrom` restent inchangées.
- `migrations/0002_noyau_sessions.sql` (nouveau) -- `CREATE SCHEMA noyau` ; `noyau.oauth_transactions(id_hash bytea PK, state, nonce, code_verifier, created_at)` ; `noyau.sessions(id_hash bytea PK, email, created_at, last_seen_at)`. `MinSchemaVersion` passe à 2. C'est un *expand* : N-1 ignore ces tables.
- `internal/noyau/noyau.go` -- port : `Sessions.Authenticate(r) (Session, bool, error)`, avec `Session{Email string}`, plus `WithSession(ctx, Session)` et `SessionFrom(ctx)`. Supprimer `ClosedSessions`. Constructeur public de l'accès (config, `*pgxpool.Pool` ou interface `Exec`/`QueryRow`, horloge, journal) qui expose le port et les handlers de connexion, de retour, de déconnexion et `me`.
- `internal/noyau/internal/` -- remplacer `doc.go` par un paquet `access` (ou `sessions` et `oidc`) : stockage SQL, vérification des claims, cookies. Les erreurs sont typées avec `platform/httpx`, que le noyau a le droit d'importer.
- `internal/platform/httpx/httpx.go` -- ajouter `KindBadRequest` (400) et `KindBadGateway` (502), avec leurs constructeurs et leurs tests.
- `internal/platform/pgtest/` (nouveau, réservé aux tests) -- crée une base temporaire migrée par `migrations.Apply` et renvoie un pool ; une variable `PG*` absente fait échouer le test. Modèle : `tempDB` de `migrations/migrations_integration_test.go`.
- `internal/httpapi/httpapi.go` -- `closedAPI` place la `Session` dans le contexte. `NewHandler` reçoit l'accès du noyau, monte les deux routes publiques derrière `schemaGate` (sans session) et les deux routes `/api` derrière la chaîne. Tests : `fakeSessions` s'adapte au nouveau port.
- `cmd/zoltar-api/main.go` -- `run()` construit l'accès avec les constantes Google (issuer `https://accounts.google.com`, autorisation, jeton, JWKS) ; `oidc.ProviderConfig.NewProvider` ne fait aucun appel réseau.
- `internal/archtest/` -- doit passer sans modification. `pgtest` est un paquet de platform : il importe `migrations`, jamais un module.
- `scripts/smoke.sh` -- l'api reçoit les quatre variables (valeurs factices) ; `serve` sans `ZOLTAR_ALLOWED_EMAIL` sort avec le code 1 et cite la variable. Après `migrate` : `/auth/login` répond 302 vers `accounts.google.com`, avec `code_challenge_method=S256` et un cookie `HttpOnly; Secure; SameSite=Lax` ; `/auth/callback` sans cookie → 400 `login_state_invalid` ; `/api/me` → 401.
- `docs/adr/0006-contrat-execution-etendu.md`, `README.md`, `CLAUDE.md` (arborescence) -- variables, routes et prérequis côté infra.

## Tasks & Acceptance

**Execution:**
- [x] `go.mod` -- ajouter `golang.org/x/oauth2` v0.38.0 et `github.com/coreos/go-oidc/v3` v3.22.0 -- justification dans les Design Notes.
- [x] `internal/config/` + tests -- les quatre variables, leur validation et le message unique.
- [x] `migrations/0002_noyau_sessions.sql`, `MinSchemaVersion` -- tables du noyau.
- [x] `internal/platform/httpx/` + tests -- 400 et 502.
- [x] `internal/noyau/` et `internal/noyau/internal/` + tests -- port, transactions, sessions, retour OIDC. Tests unitaires des claims et des cookies. Tests d'intégration (`pgtest` et faux fournisseur OIDC en `httptest`, JWT RS256 signé avec la bibliothèque standard) : une ligne par cas de la matrice, plus l'expiration glissante (11 h puis encore 11 h : acceptée ; 7 j : refusée) et un journal capturé qui ne contient ni le code, ni le `state`, ni l'identifiant de session.
- [x] `internal/platform/pgtest/` -- helper d'intégration.
- [x] `internal/httpapi/` + tests -- montage, session dans le contexte, 503 sur panne de session.
- [x] `cmd/zoltar-api/main.go`, `scripts/smoke.sh`, ADR-0006, `README.md`, `CLAUDE.md` -- câblage, vérifications sur l'image, documentation.

**Acceptance Criteria:**
- Given `serve` sans l'une des quatre variables, when il démarre, then il sort avec le code 1 en citant chaque variable manquante, sans valeur de repli ni secret dans le message.
- Given l'image après `migrate`, when le smoke test appelle le lancement de la connexion, then il obtient une redirection PKCE vers Google et un cookie de transaction aux bons attributs.
- Given `go.mod`, when on lit les Design Notes, then chacune des deux dépendances y est justifiée, alternative comprise.

## Implementation Notes

- Paquet interne unique `internal/noyau/internal/access` (stockage SQL, claims, cookies, handlers) ; le paquet public expose `Session`, `Sessions`, `Access` (port + quatre handlers), `WithSession`/`SessionFrom`, `DB`, `Provider`, `AccessConfig` et `NewAccess` (`*AccessService`). Les constantes Google sont dans `cmd/zoltar-api/main.go` (`googleProvider`).
- Cookies nommés `__Host-zoltar_session` et `__Host-zoltar_login` : le préfixe `__Host-` fait imposer par le navigateur `Secure`, `Path=/` et l'absence de `Domain` (durcissement, compatible avec les contraintes).
- Ordre du retour : cookie de transaction toujours effacé ; transaction consommée (`DELETE … RETURNING`) dès qu'un cookie bien formé est présent ; puis transaction absente ou `state` différent → 400 `login_state_invalid` (rien du paramètre `error` n'est alors journalisé) ; puis `error` → 403 `login_denied` ; expirée → 400 `login_expired` ; `code` absent → 400 `login_state_invalid` (cas hors matrice) ; échec d'échange (réseau, 5xx, `invalid_grant`) → 502 ; ID token absent, signature, émetteur, audience, expiration ou `nonce` → 400 `login_id_token_invalid` ; `email_verified` est contrôlé avant l'égalité d'adresse, comparée sans tenir compte de la casse ASCII seulement (pas de repliement Unicode). Une session dont l'adresse n'est plus `ZOLTAR_ALLOWED_EMAIL` est refusée. Échange et vérification de l'ID token sous un seul délai de 10 s, inférieur au `WriteTimeout` de 15 s.
- `state` et `nonce` comparés en temps constant. Le journal de l'échec d'échange ne garde que le statut HTTP et le code d'erreur OAuth.
- Panne de base dans les handlers de connexion : 503 `database_unavailable` (cause journalisée). Dans la chaîne `/api`, toute erreur du port de session donne 503 `database_unavailable`.
- `pgtest.New(t)` n'est pas sous build tag (compilé par `go vet`), mais seuls des tests l'importent.

## Spec Change Log

## Review Triage Log

Passe 1 : trois relecteurs, 32 remarques (Blind 15, Edge 13, Verif 4).

| # | Source | Remarque | Verdict | Preuve | Route |
|---|---|---|---|---|---|
| 1 | Blind, Edge | Échange avec Google borné à 20 s, au-delà du `WriteTimeout` de 15 s | medium | `2*exchangeTimeout` dans `callback`, `WriteTimeout: 15s` dans `main.go` : la session peut être créée sans que la réponse parte | patch |
| 2 | Blind, Edge | `error` traité avant le contrôle du `state` | medium | Une navigation tierce vers `/auth/callback?error=x` consomme la transaction en cours, répond 403 et journalise une valeur choisie par l'appelant | patch |
| 3 | Edge | Une session reste valide après un changement de `ZOLTAR_ALLOWED_EMAIL` | medium | `touchSession` ne compare pas l'adresse : l'ancienne garde l'accès jusqu'à 7 jours | patch |
| 4 | Edge | `strings.EqualFold` replie l'Unicode (U+017F, U+212A) | low | Une adresse vérifiée distincte peut égaler l'adresse autorisée ; correction directe | patch |
| 5 | Blind | `ZOLTAR_ALLOWED_EMAIL` à peine validée (`@`, `a@b@c` passent) | low | `AllowedEmailFrom` ne teste que `@` ; correction directe avec `net/mail` | patch |
| 6 | Blind | README : le format d'erreur unique ne cite pas `/auth/...` | low | README, phrase après le tableau | patch |
| 7 | Blind, Edge | `http://localhost` admis alors que les cookies sont `__Host-` et `Secure` | low | Certains navigateurs refusent un cookie `Secure` en http local ; à documenter | patch (README) |
| 8 | Verif | `code` absent non testé | gap | Aucune ligne de `TestCallbackFailures` sans `code` | patch |
| 9 | Verif, Blind | Réponse sans `id_token` non testée | gap | Le faux fournisseur renvoie toujours un `id_token` | patch |
| 10 | Verif | Effacement du cookie de transaction vérifié sur le seul succès | gap | La boucle de `TestCallbackFailures` ne lit pas `txnName` | patch |
| 11 | Verif | Panne de base dans Login, Callback et Logout non testée | gap | Aucun test d'accès n'attend `database_unavailable` | patch |
| 12 | Blind | `curlimages/curl:latest` réutilisé par `headers()` | medium | Antérieur à la story, déjà reporté en 1.3 | defer |
| 13 | Blind, Edge | `/auth/login` sans limite d'insertion | low | staging et prod `tailnet-only` (AD-16) ; un correctif ajouterait un quota | rejet |
| 14 | Blind | Une purge en échec bloque la connexion | low | Une purge en échec signale une base en panne, l'insertion suivante échouerait aussi | rejet |
| 15 | Blind | Une reconnexion ne révoque pas l'ancienne session | low | Le cookie précédent est écrasé dans le navigateur ; un correctif ajouterait une branche | rejet |
| 16 | Blind | Un UPDATE par requête authentifiée | low | Un seul utilisateur, coût négligeable | rejet |
| 17 | Blind, Edge | `Cache-Control` absent des erreurs et de `/api/me` | false | `httpx.WriteJSON` pose `no-store` sur toute réponse JSON (`httpx.go:108`) | rejet |
| 18 | Blind | Le succès mène à un 404 et l'échec à du JSON brut | false | Décision « retour » de la section figée | rejet |
| 19 | Blind | Pas de test de deux retours concurrents | low | `DELETE … RETURNING` est atomique dans Postgres ; un test de concurrence ajouterait de la complexité | rejet |
| 20 | Blind | Pas de test de casse de bout en bout | false | Le harnais autorise `Moi@Example.com`, et le jeton porte `moi@example.com` | rejet |
| 21 | Blind | `go.sum` et la spec absents du patch | false | Exclusion volontaire du diff de revue | rejet |
| 22 | Blind | Dépendances non justifiées | false | Justifiées dans les Design Notes | rejet |
| 23 | Blind | Cookie de session périmé jamais effacé sur un 401 | low | Le cookie meurt avec son `Max-Age` ; un correctif ajouterait un `Set-Cookie` à la chaîne | rejet |
| 24 | Edge | Deux onglets : le second cookie de transaction écrase le premier | low | Comportement attendu : le premier retour reçoit `login_state_invalid` | rejet |
| 25 | Edge | Transaction expirée signalée `login_state_invalid` par le navigateur | low | Le cookie de 10 min est exigé par la matrice ; le contrôle serveur reste une défense | rejet |
| 26 | Edge | L'horloge qui recule raccourcit la session | low | Cas rare ; la session expire plus tôt, jamais plus tard | rejet |
| 27 | Edge | `https://hote:` accepté | low | Erreur de configuration improbable ; un correctif ajouterait une garde | rejet |
| 28 | Edge | Signature du port modifiée | false | Le nouveau port est celui que demande la Code Map | rejet |
| 29 | Edge | La chaîne de la 1.3 change de comportement en cas de panne | false | 503 exigé par la règle « Always » | rejet |
| 30 | Blind | `login_expired` presque inatteignable (doublon de la n° 25) | low | Voir la n° 25 | rejet |
| 31 | Blind | Erreur JSON en navigation pour l'échec | false | Décision « retour » | rejet |
| 32 | Blind | Aucune révocation globale des sessions | low | Hors intention : la déconnexion suffit à la story ; `DELETE FROM noyau.sessions` en dernier recours | rejet |

## Design Notes

**Dépendances.** Une version sans dépendance externe est possible : l'échange du code est un simple POST, et un ID token reçu directement du point de terminaison de jeton en TLS peut se passer de vérification de signature (OIDC Core §3.1.3.7). Il resterait à valider à la main l'émetteur, l'audience, l'expiration et le `nonce`. On retient pourtant `x/oauth2`, qui fournit PKCE (`GenerateVerifier`, `S256ChallengeOption`, `VerifierOption`) et l'échange, et `go-oidc`, qui vérifie la signature JWKS, l'audience, l'expiration et accepte les deux émetteurs de Google : du code de sécurité relu par beaucoup, plutôt qu'un parseur JWT maison. Ces deux bibliothèques sont déjà retenues par l'architecture et l'epic 2 les réutilisera pour les sources. `go-jose/v4` arrive en dépendance indirecte.

**Pourquoi hacher les identifiants ?** Une copie de la base (sauvegarde, dump) ne donne aucun cookie valide. Le coût est un SHA-256 par requête.

**Prolongation en une requête :** `UPDATE noyau.sessions SET last_seen_at = $now WHERE id_hash = $1 AND last_seen_at > $now - 12h AND created_at > $now - 7d RETURNING email`. Le cookie de session a un `Max-Age` de 7 jours, fixé à la création ; c'est le serveur qui fait autorité. Les lignes expirées des deux tables sont purgées à chaque lancement de connexion.

## Verification

**Commands:**
- `export PATH=/usr/local/go/bin:$PATH && make check` -- expected: tout vert, `db-tests` et smoke compris.
