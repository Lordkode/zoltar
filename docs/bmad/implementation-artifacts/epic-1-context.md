# Epic 1 Context: Accès et administration

<!-- Compiled from planning artifacts. Edit freely. Regenerate with compile-epic-context if planning docs change. -->

## Goal

Poser le socle d'exécution et d'accès de la brique 1 sur l'api Go existante, qui sert déjà `healthcheck`, `/healthz`, `/readyz` et `/version`. À la fin de l'epic, l'utilisateur unique se connecte avec Google et personne d'autre ne le peut. Il déclare et retire ses clients sans toucher au code, allume et éteint la brique cockpit, et bascule des flags de livraison sans redéployer. Côté exploitation, le binaire rejette les sous-commandes inconnues (contrat d'exécution étendu, désormais acté par l'ADR-0006), les migrations ont lieu hors du démarrage et le serveur refuse de servir l'API sur un schéma trop ancien. L'API est fermée par défaut et les modules suivent un découpage vérifié par test. Tous les epics suivants s'appuient sur ce socle.

## Stories

- Story 1.1 : Sous-commandes explicites et contrat d'exécution étendu
- Story 1.2 : Migrations de schéma hors du démarrage
- Story 1.3 : Modules et API fermée par défaut
- Story 1.4 : Se connecter avec Google
- Story 1.5 : Déclarer et retirer des clients
- Story 1.6 : Interrupteur de module et flags de livraison

## Requirements & Constraints

- **Accès réservé à un seul utilisateur** : toute route `/api` exige une session. Seuls `/healthz`, `/readyz`, `/version` et le parcours de connexion sont publics. Tout chemin `/webhooks...` répond 404.
- **Clients** : on en déclare un par son nom, sans changer le code, et on peut le retirer. Le retrait est réversible : la synchro s'arrête mais le nom et le journal restent. Les noms de clients vivent en base, jamais dans le repo.
- **Interrupteur de brique** : on l'éteint sans redéploiement. Brique éteinte, elle est inaccessible et aucune source n'est lue pour elle. La rallumer ne demande que de rebasculer l'interrupteur.
- **Flags de livraison** : ils cachent en prod une fonctionnalité inachevée. Seul l'utilisateur les bascule, sans redéploiement. On les teste de bout en bout (désactivé en prod, activable en staging), puis on les retire du code quand la fonctionnalité est stable.
- **Aucune sortie vers l'extérieur** : Zoltar n'envoie rien et n'appelle aucune API en écriture. Unique exception, actée par l'ADR-0006 : le signal de surveillance sans corps ni paramètre porteur de donnée, envoyé par `sync` à `ZOLTAR_MONITOR_URL` seulement si toutes les sources nécessaires ont été lues depuis moins d'une heure. Toute autre sortie exige une nouvelle ADR.
- **Staging** : uniquement des comptes de test, aucune donnée de client.
- **Contrat d'image avec zoltar-infra** :
  - variables requises sans valeur de repli (fail-fast) ;
  - `/healthz` ne dépend pas de la base ;
  - HEALTHCHECK dans l'image ;
  - arrêt propre sur SIGTERM en moins de 10 s ;
  - image `tree-<hash>` jamais reconstruite pour la prod.
- **CI et branches** : la logique de CI va dans `scripts/ci.sh`, pas dans le `Jenkinsfile`, et aucun secret n'est interpolé par Groovy. Les outils et les images sont épinglés (digest ou version exacte). `make check` passe avant chaque commit. Tout passe par PR vers `develop` avec le statut Jenkins exigé.

## Technical Decisions

- **Contrat d'exécution (ADR-0006, amende ADR-0001)** : une image, un binaire `zoltar-api`, des sous-commandes explicites.
  - `serve` (défaut sans argument), `healthcheck`, puis `migrate` (1.2), `sync` et `rebuild-projections` (epics suivants) ; `help`, `-h`, `--help` : usage sur stdout, code 0.
  - Sous-commande inconnue ou argument en trop : usage sur stderr, code 2, avant toute lecture de configuration, connexion ou log (livré par 1.1, préalable à toute image contenant `migrate` ou `sync`).
  - Chaque sous-commande s'arrête proprement sur SIGTERM dans le délai de l'ADR-0001.
  - Variables par sous-commande, chacune avec sa fonction de chargement (modèle : `config.PortFrom`) ; une variable n'entre dans le code qu'avec la story qui s'en sert :
    - `healthcheck` : `ZOLTAR_API_PORT` ;
    - `migrate`, `rebuild-projections` : `PG*` ;
    - `serve` : `ZOLTAR_ENV`, `ZOLTAR_API_PORT`, `PG*`, plus `ZOLTAR_PUBLIC_URL`, `ZOLTAR_ALLOWED_EMAIL`, `ZOLTAR_LOGIN_OAUTH_CLIENT_ID`, `ZOLTAR_LOGIN_OAUTH_CLIENT_SECRET` (1.4), `ZOLTAR_TOKEN_KEY` (epic 2) ;
    - `sync` : `ZOLTAR_ENV`, `PG*`, clé et clients OAuth des sources, `ZOLTAR_MONITOR_URL`.
  - Le tableau des variables de l'ADR-0006 est à tenir à jour par chaque story qui en introduit une.
- **Migrations** :
  - seule `zoltar-api migrate` modifie le schéma ; `serve` ne migre jamais ;
  - le SQL est embarqué par le paquet Go `migrations`, en une séquence unique pour tous les modules ;
  - les migrations sont en expand/contract ;
  - l'outil (exécuteur maison ou goose v3.30.2) est choisi dans la story 1.2, après comparaison des deux options.
  - Le binaire embarque une version de schéma minimale :
    - base trop ancienne : `/healthz` répond 200, mais `/readyz` et `/api` répondent 503 `schema_incompatible` ;
    - base plus récente : acceptée par `serve` ; `migrate` n'y applique rien, avertit et sort avec le code 0 (décidé en 1.2, ADR-0006) ;
    - `sync` et `rebuild-projections` sortent en erreur sur une base trop ancienne.
  - Rollback d'image garanti seulement vers la release précédente : un *contract* retire un objet dès la première release postérieure à celle qui a cessé de l'utiliser.
- **Modules** (monolithe modulaire) :
  - `internal/platform` est technique, sans domaine : `postgres`, `crypto`, `httpx`, etc. ;
  - les modules sont `internal/noyau` et `internal/cockpit`, chacun avec ses détails sous `internal/<module>/internal/` ;
  - les dépendances vont dans un seul sens : cockpit → noyau public → platform → config, buildinfo ;
  - `internal/httpapi` assemble le mux, et `cmd` est la racine de composition qui enregistre les briques ;
  - un test d'architecture vérifie ce sens des imports.
- **Base et domaine** : un schéma Postgres par module, et aucun module ne lit ni n'écrit le schéma d'un autre. Le domaine est en Go pur : l'horloge et le générateur d'identifiants y sont injectés, et `time.Now()` comme `uuid.NewV7()` y sont interdits.
- **API** :
  - JSON sous `/api`, avec un préfixe par propriétaire (`/api/admin`, `/api/cockpit`, `/api/sync`, `/api/flags`) ;
  - clés JSON en `snake_case` ;
  - écritures en `POST` nommés d'après l'intention, jamais de PUT ni de PATCH ;
  - un format d'erreur unique : `{"error":{"code","message"}}`, avec un `code` stable et un message en français ;
  - les erreurs du domaine sont typées et traduites en code par un seul utilitaire (`platform/httpx`).
- **Codes d'erreur de l'epic** : `unauthenticated` (401), `csrf_header_missing` (403), `schema_incompatible` (503), `module_disabled` (503), `feature_disabled` (404), `personal_context_immutable` (409).
- **Connexion** :
  - OIDC Google, avec un client OAuth dédié à la connexion ;
  - `email_verified` doit être vrai et l'adresse doit être celle de la variable requise `ZOLTAR_ALLOWED_EMAIL` ;
  - la transaction (`state`, `nonce`, PKCE) est stockée dans `noyau.oauth_transactions`, à usage unique, valable 10 min, et repérée par un cookie `SameSite=Lax`.
- **Sessions** :
  - stockées dans `noyau.sessions`, avec un identifiant aléatoire de 256 bits ;
  - 12 h glissantes, 7 jours au plus ;
  - le cookie est `HttpOnly`, `Secure`, `SameSite=Lax` et ne porte que l'identifiant ;
  - la déconnexion supprime la ligne ;
  - toute écriture exige en plus l'en-tête `X-Zoltar-Request: 1`.
  - Dépendances autorisées, à justifier dans la story qui les introduit : `golang.org/x/oauth2` v0.38.0 et `github.com/coreos/go-oidc/v3` v3.22.0.
- **Secrets** :
  - variables `ZOLTAR_*` requises et sans défaut (voir le contrat d'exécution) ; côté infra, dans `secrets.sops.env`, jamais dans un `config.env` commité ;
  - jetons chiffrés en AES-256-GCM (`cipher.NewGCMWithRandomNonce`), avec l'identifiant de la source en données associées ;
  - une clé ne sert qu'à un seul usage ;
  - aucun jeton, aucun code OIDC ni aucun contenu de source dans les logs (`log/slog` JSON).
- **Clients** :
  - table `noyau.clients`, avec des identifiants UUIDv7 ;
  - le contexte perso est une ligne `kind = personal`, créée par migration, unique, ni retirable ni effaçable, et un `client_id` n'est jamais nul ;
  - retirer pose `retired_at` (réactivation possible), et le paquet public du noyau expose aussi les clients retirés ;
  - l'effacement définitif n'est pas dans cet epic (epic 10).
- **Interrupteurs et flags** :
  - l'interrupteur de brique est une table du noyau, allumé par la migration ;
  - brique éteinte, `/api/cockpit` répond 503, tandis que `/api/admin`, la session et `/api/sync` restent disponibles ;
  - un flag est une constante du paquet public du module qui le possède ;
  - sa ligne est créée désactivée par migration, et un flag absent de la base compte comme désactivé ;
  - les flags sont vérifiés côté serveur, et `GET /api/flags` ne sert qu'à la navigation du front ;
  - interrupteurs et flags sont lus avec un cache de 5 s au plus ;
  - le smoke test vérifie que chaque flag déclaré est désactivé sur une base neuve et que sa route est refusée.
- **CI** :
  - `scripts/ci.sh db-tests` démarre `postgres:18` épinglé par digest sur un réseau Docker, puis lance `go test -tags integration ./...` ;
  - il s'ajoute à `make check` et à un stage Jenkins ;
  - un test d'intégration échoue si une variable `PG*` manque, jamais de `t.Skip` silencieux ;
  - le domaine se teste sans base, les adaptateurs contre un vrai Postgres.
- **Pile** : Go 1.27.4, pgx v5.13.0, PostgreSQL 18. On privilégie la bibliothèque standard ; toute nouvelle dépendance est justifiée dans la story qui l'introduit.

## Cross-Story Dependencies

- **Dans l'epic** :
  - 1.1 (en revue) livre le rejet des sous-commandes inconnues et l'ADR-0006 : préalable à toute image contenant `migrate`, donc à 1.2 ;
  - 1.2 fournit les migrations et `db-tests` dont dépendent les tables de 1.4, 1.5 et 1.6 ;
  - 1.3 fournit la structure des modules, la protection des routes, l'anti-CSRF et `httpx`, que 1.4 complète par la vraie session ;
  - 1.6 crée le module `cockpit` et son enregistrement par `cmd`.
- **Prérequis zoltar-infra** (hors de ce repo, à faire par l'humain) :
  - avant de déployer 1.2 en staging : un service de tâches `zoltar-jobs` (même image et digest, sans label Traefik, `healthcheck` désactivé) et une étape `migrate` dans le déploiement, après la sauvegarde et avant `up`, un échec arrêtant le déploiement ;
  - n'appeler `migrate` ou `sync` qu'avec une image égale ou postérieure au premier arbre contenant 1.1 (une image plus ancienne démarrerait un serveur) ;
  - avant 1.4 : secrets de l'adresse autorisée et du client OAuth de connexion, URL publique, et URI de retour déclarée dans la console Google.
- **Décisions actées** : ADR-0006 (contrat d'exécution étendu, amende ADR-0001) et ADR-0005 (event sourcing de la brique 1, à partir de l'epic 2) ; toute dérogation demande une nouvelle ADR.
- **Epics suivants** :
  - l'epic 2 réutilise les clients, le chiffrement, l'OAuth du noyau et les flags (`source_google_calendar`) ;
  - l'epic 6 tire en avant l'écran de connexion (6.2) après 1.4.
