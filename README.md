# zoltar

Code applicatif de **Zoltar** (Personal Control Plane). L'infrastructure qui l'héberge vit dans le repo `zoltar-infra`.

Pour l'instant, une api minimale en Go : `zoltar-api`, qui sert de squelette pour valider toute la chaîne jusqu'à la prod.

| Route | Rôle |
|---|---|
| `GET /healthz` | le processus répond (HEALTHCHECK Docker), sans toucher la base |
| `GET /readyz` | Postgres est joignable et son schéma assez récent (200 ; sinon 503, `schema_incompatible` si le schéma est trop ancien) |
| `GET /auth/login` | lance la connexion Google (OIDC, PKCE S256, `state` et `nonce`) : transaction en base valable 10 min, cookie de transaction, 302 vers Google. Publique, mais 503 `schema_incompatible` sur un schéma trop ancien |
| `GET /auth/callback` | retour de Google : session créée et 302 vers `${ZOLTAR_PUBLIC_URL}/` si l'adresse est vérifiée et égale à `ZOLTAR_ALLOWED_EMAIL` ; sinon erreur JSON (`login_state_invalid`, `login_expired`, `login_denied`, `login_id_token_invalid`, `login_email_not_verified`, `login_email_not_allowed`, `login_provider_unavailable`) |
| `/api/...` | fermée par défaut, dans cet ordre : 503 `schema_incompatible` si le schéma est trop ancien, 401 `unauthenticated` sans session (503 `database_unavailable` si la base ne répond pas), 403 `csrf_header_missing` pour une écriture (toute méthode hors GET, HEAD, OPTIONS) sans `X-Zoltar-Request: 1`. Routes : `GET /api/me` (`{"email":"…"}`), `POST /api/logout` (204), `GET /api/flags`, l'administration sous `/api/admin` (clients, briques, flags et sources, ci-dessous) et les routes du cockpit sous `/api/cockpit/` ; toute autre : 404 `not_found` |
| `/webhooks...` | 404 `not_found` : Zoltar ne reçoit rien de l'extérieur |
| `GET /version` | environnement, hash d'arbre Git et commit de l'image |

Sous `/api/...`, `/auth/...` et `/webhooks...`, toute erreur a la forme `{"error":{"code":"…","message":"…"}}` (code stable, message en français), produite uniquement par `internal/platform/httpx` ; une erreur non typée devient 500 `internal`, son détail ne va que dans le journal. Ailleurs (par exemple `/webhooksx` ou `POST /healthz`), les 404 et 405 du routeur standard restent en texte brut.

Les clients vivent dans `noyau.clients`, jamais dans le repo : on les déclare, retire et réactive par l'api, sans toucher au code. Le contexte perso `Perso` est un client `kind = personal`, créé par la migration avec l'identifiant fixe `00000000-0000-7000-8000-000000000001` (`noyau.PersonalClientID()`), ni retirable ni réactivable. Un client est `{"id","kind","name","created_at","retired_at"}` (UUIDv7, dates RFC 3339 UTC, `retired_at` à `null` s'il est actif). Un nom est unique sans tenir compte de la casse, retirés compris : un client retiré se réactive, il ne se redéclare pas.

| Route (derrière la chaîne `/api`) | Rôle |
|---|---|
| `GET /api/admin/clients` | `{"clients":[…]}`, retirés compris : le contexte perso d'abord, puis par nom sans tenir compte de la casse |
| `POST /api/admin/clients` | `{"name":"…"}` (espaces de bordure retirés, 1 à 100 caractères, sans caractère de contrôle) : 201 et le client ; 400 `client_name_invalid`, 400 `invalid_body` (JSON invalide, champ inconnu, plus de 4 Kio), 409 `client_name_taken` |
| `POST /api/admin/clients/{id}/retire` | 200 et le client, `retired_at` posé (inchangé s'il l'était déjà) ; 409 `personal_context_immutable` pour le perso, 404 `client_not_found` |
| `POST /api/admin/clients/{id}/reactivate` | 200 et le client, `retired_at` à `null` ; mêmes erreurs |

Le cockpit est la première brique (`internal/cockpit`). Une brique s'éteint et un flag de livraison cache une fonctionnalité inachevée, sans redéploiement : l'état vit dans `noyau.modules` et `noyau.flags`, jamais dans l'environnement ni la configuration. Seuls les briques et les flags déclarés dans le code (enregistrés par `cmd/zoltar-api`) existent pour l'api : un flag déclaré sans ligne en base compte comme désactivé, une ligne sans déclaration est ignorée. La migration crée la brique `cockpit` allumée et chaque flag désactivé. Les lectures passent par un cache de 5 s par processus : un basculement prend effet tout de suite dans le processus qui le fait, en 5 s au plus ailleurs. Une panne de la base pendant un contrôle donne 503 `database_unavailable`, jamais une ouverture.

| Route (derrière la chaîne `/api`) | Rôle |
|---|---|
| `GET /api/admin/modules` | `{"modules":[{"name","enabled","updated_at"}]}`, les briques déclarées |
| `POST /api/admin/modules/{module}/disable` | 200 et la brique, éteinte (idempotent) : `/api/cockpit/...` répond alors 503 `module_disabled` (le message donne la route qui rallume la brique) ; `/api/admin`, `/api/me`, `/api/logout` et `/api/flags` restent servis ; 404 `module_not_found` |
| `POST /api/admin/modules/{module}/enable` | 200 et la brique, rallumée ; mêmes erreurs |
| `GET /api/admin/flags` | `{"flags":[{"name","owner","enabled","updated_at"}]}`, les flags déclarés avec leur module propriétaire (`updated_at` à `null` sans ligne en base) |
| `POST /api/admin/flags/{name}/enable` | 200 et le flag, activé (ligne créée si absente, idempotent) ; 404 `flag_not_found` |
| `POST /api/admin/flags/{name}/disable` | 200 et le flag, désactivé ; mêmes erreurs |
| `GET /api/flags` | `{"flags":{"<nom>":false}}`, pour la navigation du front ; l'api reste seule juge sur chaque route |
| `GET /api/cockpit/preview` | route de démonstration derrière le flag `cockpit_preview` : 404 `feature_disabled` désactivé, 200 `{"preview":true}` activé. Elle et son flag seront retirés quand le premier vrai flag arrivera |

Une source est un compte externe que Zoltar lira (story 2.1 : l'agenda Google), rattachée à un client ou au contexte perso ; plusieurs sources d'une même sorte sont possibles. Elle vit dans `noyau.sources`, se désactive et se réactive sans perdre son jeton, et n'est jamais effacée. Une source est `{"id","client_id","kind","label","enabled","connected","connected_at","created_at"}` (UUIDv7, dates RFC 3339 UTC, `connected_at` à `null` tant qu'elle n'a jamais été connectée), jamais avec son jeton. La connexion passe par un client OAuth Google dédié aux sources, distinct de celui de la connexion, qui ne demande que `https://www.googleapis.com/auth/calendar.readonly`. Le jeton (`oauth2.Token` en JSON) est chiffré en AES-256-GCM par `ZOLTAR_TOKEN_KEY`, avec l'id de la source en données associées, dans `noyau.source_tokens` ; il ne sort jamais du noyau, ni dans une réponse, ni dans le journal. Le lancement et le retour de la connexion sont derrière le flag `source_google_calendar` (désactivé à la création).

| Route (derrière la chaîne `/api`) | Rôle |
|---|---|
| `GET /api/admin/sources` | `{"sources":[…]}`, toutes les sources par date de création |
| `POST /api/admin/sources` | `{"client_id":"…","kind":"google_calendar","label":"…"}` (libellé : espaces de bordure retirés, 1 à 100 caractères, sans caractère de contrôle) : 201 et la source, active et non connectée ; 400 `source_invalid` (sorte inconnue, libellé vide ou trop long), 400 `invalid_body`, 404 `client_not_found`, 409 `client_retired` |
| `POST /api/admin/sources/{id}/disable` | 200 et la source, désactivée ; son jeton est gardé ; 404 `source_not_found` |
| `POST /api/admin/sources/{id}/enable` | 200 et la source, réactivée ; mêmes erreurs |
| `GET /api/admin/sources/{id}/oauth/start` | lance la connexion : transaction en base valable 10 min, liée à la session (`state` et PKCE S256), puis 302 vers Google avec `access_type=offline` et `prompt=consent` ; 404 `feature_disabled` si le flag `source_google_calendar` est désactivé, 404 `source_not_found` |
| `GET /api/admin/sources/oauth/callback` | retour de Google, URI fixe pour toutes les sources : 404 `feature_disabled` si le flag est désactivé (la transaction n'est pas consommée, elle expire) ; sinon 200 et la source (`connected:true`), jeton chiffré stocké (une reconnexion le remplace et garde l'`id`) ; sinon rien n'est stocké : 400 `source_oauth_state_invalid` (`state` inconnu, déjà utilisé ou d'une autre session), 400 `source_oauth_expired` (plus de 10 min), 400 `source_oauth_denied` (refus chez Google), 400 `source_oauth_scope_missing` (droit `calendar.readonly` décoché ou pas de jeton de rafraîchissement), 502 `source_oauth_provider_unavailable` (échange du code en échec) |

La session vit dans `noyau.sessions` : identifiant aléatoire de 256 bits dans un cookie `__Host-zoltar_session` (`HttpOnly`, `Secure`, `SameSite=Lax`, `Path=/`, sans `Domain`, dans tous les environnements), dont la base ne garde que le SHA-256 ; 12 h glissantes, 7 jours au plus. Seul l'ID token de Google sert, puis il est jeté. En local sur `http://localhost`, les cookies `__Host-` et `Secure` ne sont acceptés que par un navigateur qui traite `localhost` comme un contexte sécurisé (Chrome, Firefox).

`serve` exige, en plus de `ZOLTAR_ENV`, `ZOLTAR_API_PORT` et `PG*` : `ZOLTAR_PUBLIC_URL`, `ZOLTAR_ALLOWED_EMAIL`, `ZOLTAR_LOGIN_OAUTH_CLIENT_ID`, `ZOLTAR_LOGIN_OAUTH_CLIENT_SECRET`, `ZOLTAR_TOKEN_KEY` (clé de chiffrement des jetons des sources : 64 caractères hexadécimaux, soit 32 octets, par exemple `openssl rand -hex 32` ; elle ne sert qu'aux jetons), `ZOLTAR_GOOGLE_SOURCE_OAUTH_CLIENT_ID` et `ZOLTAR_GOOGLE_SOURCE_OAUTH_CLIENT_SECRET` (client OAuth des sources), sans valeur de repli ; aucune valeur n'est jamais citée dans un message. `migrate` n'en lit aucune (ADR-0006). Côté `zoltar-infra`, avant de déployer : ces secrets dans `secrets.sops.env` et `compose.app.yml`, l'URI de retour `${ZOLTAR_PUBLIC_URL}/auth/callback` déclarée dans la console Google du client de connexion, et `${ZOLTAR_PUBLIC_URL}/api/admin/sources/oauth/callback` dans celle du client des sources (une par environnement). Avant de connecter l'agenda perso en prod, l'app OAuth des sources doit passer « In production » : en « Testing », ses jetons de rafraîchissement expirent en 7 jours. Perdre ou changer `ZOLTAR_TOKEN_KEY` rend les jetons stockés illisibles : il faut alors reconnecter chaque source.

Le code suit un monolithe modulaire (AD-1) : `internal/platform` (technique, sans domaine), puis les modules `internal/noyau` et ses briques (`internal/cockpit`), chacun avec ses détails sous `internal/<module>/internal/`. Les imports vont dans un seul sens : brique → noyau → platform → config, buildinfo ; `internal/httpapi` assemble les routes au-dessus des modules, et seul `cmd/zoltar-api`, racine de composition, l'importe. Une brique n'importe aucune autre brique. `internal/archtest` vérifie ces règles.

## Développement
Prérequis : Go (la version de `go.mod` est téléchargée automatiquement) et Docker.
```bash
export PATH=/usr/local/go/bin:$PATH   # si `go` est introuvable (à mettre dans ~/.zshrc)
make check                            # gofmt, vet, golangci-lint, tests, db-tests, shellcheck, smoke test, compat
```
Le schéma n'est modifié que par `zoltar-api migrate` (fichiers `migrations/NNNN_nom.sql`, ADR-0006), lancée par le déploiement entre la sauvegarde et le démarrage ; `serve` ne migre jamais. `make db-tests` lance les tests d'intégration contre un `postgres:18` jetable.

`make run` lance l'api sur le poste comme en prod (`migrate` puis `serve`), avec un Postgres local dans le conteneur `zoltar-local-db` (gardé entre deux lancements ; `docker rm -f zoltar-local-db` pour repartir de zéro). Les variables viennent de `.env` à la racine, jamais commité : `ZOLTAR_ENV=local`, `ZOLTAR_API_PORT`, `ZOLTAR_PUBLIC_URL=http://localhost:8080`, `ZOLTAR_ALLOWED_EMAIL`, le client OAuth de connexion (un client « Application Web » dédié, avec l'URI de retour `http://localhost:8080/auth/callback`), `ZOLTAR_TOKEN_KEY`, le client OAuth des sources (avec l'URI de retour `http://localhost:8080/api/admin/sources/oauth/callback`) et `PG*` (`PGHOST=127.0.0.1`, `PGPORT` publié par le conteneur). Connexion : `http://localhost:8080/auth/login`, puis `http://localhost:8080/api/me`.

`bruno/` est une collection [Bruno](https://www.usebruno.com) des routes de l'api : l'ouvrir avec « Open Collection » (pas « Import »), choisir l'environnement `local`, et coller dans sa variable secrète `sessionId` la valeur du cookie `__Host-zoltar_session` copiée depuis le navigateur après la connexion. La valeur secrète reste dans Bruno, jamais dans le repo.

`make smoke` construit l'image, la lance avec un Postgres jetable, vérifie les routes, `migrate` sur base vide, l'arrêt propre et le comportement base coupée, puis supprime tout.

`make compat` vérifie la compatibilité N-1 : `migrate` de l'arbre courant sur un Postgres jetable, puis l'image `tree-<hash>` de `main` (celle que la prochaine release remplace en prod) doit encore répondre sur ce schéma : `/readyz`, `/auth/login` et les routes `/api` du noyau, en lecture et en écriture. Elle télécharge l'image depuis GHCR (paquet public) : `make check` demande donc le réseau. Le déploiement lance `migrate` pendant que l'ancienne image sert, et un rollback remet l'ancienne image sur le schéma migré : une migration qui casse cette étape n'est pas « expand ».

## CI
Jenkins (`jenkins.int.zoltar.cloud`, dans le tailnet, déployé par `zoltar-infra`) scanne le repo toutes les 2 minutes et suit le `Jenkinsfile`. Il construit `develop`, `main`, les PR du repo (jamais des forks) et les tags `v*`, et publie ses statuts sur GitHub. Chaque étape est dans `scripts/ci.sh` et se rejoue en local, par exemple :
```bash
CI_CACHE=/tmp/zoltar-ci scripts/ci.sh go     # gofmt, vet, tests dans l'image golang du Dockerfile
CI_CACHE=/tmp/zoltar-ci scripts/ci.sh compat # compatibilité N-1 avec l'image de main (sur chaque PR)
```

## Git flow
- `feature/*` → PR vers `develop` : CI (lint, tests, smoke test de l'image), **aucun déploiement**.
- `develop` = **staging** : à chaque push, l'image `ghcr.io/lordkode/zoltar:tree-<hash>` est construite (si elle n'existe pas). La description du build Jenkins donne le `ZOLTAR_DIGEST` à reporter dans `zoltar-infra`.
- `main` = **prod** : PR de release `develop → main`. La CI vérifie que `main` est ancêtre de `develop` et que l'image existe. **Jamais de rebuild.**
- **Release** : après le merge, pose le tag **à la main** :
  ```bash
  git switch main && git pull
  git tag -a v0.1.0 -m "v0.1.0" && git push origin v0.1.0
  ```
  Jenkins ajoute `v0.1.0` au même digest et rappelle la ligne à reporter dans `envs/prod/config.env`.
- `hotfix/*` : depuis `main`, PR vers `main` (l'image est construite sur la PR, à valider en staging), puis **back-merge obligatoire** `main → develop`.
- Les fonctionnalités incomplètes mergées dans `develop` restent derrière un feature flag désactivé.

## Déploiement
Se fait depuis le poste de contrôle, dans `zoltar-infra` : recopier le digest dans `stacks/zoltar/envs/<env>/config.env`, committer, puis `ansible-playbook deploy.yml -e zoltar_env=<env> -K`.

## Décisions
Voir `docs/adr/`, et les ADR 0004 et 0005 de `zoltar-infra`.
