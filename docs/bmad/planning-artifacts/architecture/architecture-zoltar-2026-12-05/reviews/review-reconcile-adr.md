# Revue : réconciliation de l'ossature avec les ADR, le CLAUDE.md et le code existant

- Document revu : `ARCHITECTURE-SPINE.md` (status: draft, 2026-12-05)
- Confronté à : `CLAUDE.md`, `docs/adr/0001` à `0004`, code existant (`cmd/`, `internal/`, `Dockerfile`, `Makefile`, `scripts/ci.sh`, `scripts/smoke.sh`, `Jenkinsfile`, `.dockerignore`, `.gitignore`, `go.mod`), zoltar-infra (`CLAUDE.md`, ADR-0002 à 0007, `stacks/zoltar/*`, `ansible/deploy.yml`), `.memlog.md`
- Date : 2026-12-05
- Gravités : **Critique** (contredit une ADR ou casse un invariant de l'ossature elle-même), **Majeur** (conséquence non décidée ni différée qui bloquera une story ou la CI), **Mineur** (précision, cohérence, convention à ratifier)

## Verdict

L'ossature est globalement fidèle aux ADR (image unique par hash d'arbre, variables requises sans défaut, `/healthz` sans base, expand/contract, Postgres par env, tailnet), mais une règle d'AD-14 bloquerait le rollback qu'elle prétend protéger, et plusieurs conséquences concrètes pour le build (Node, `embed`), la CI (front, tests Postgres) et zoltar-infra (réseau de sortie, conteneurs éphémères, étape `migrate`, route `/webhooks`) ne sont ni décidées ni listées dans « Différé ».

## Constats

### C1 — La vérification stricte de version de schéma bloque le rollback — Critique

- **Problème.** AD-14 dit que `serve` et `sync` « refusent de tourner si [la version du schéma] n'est pas celle attendue ». Avec expand/contract, un rollback d'image (revert du digest, ADR-0004 infra) fait tourner une image **plus ancienne** sur un schéma **plus récent** : l'égalité stricte la fait refuser de démarrer. Le rollback serait bloqué, ce que la même AD-14 prétend empêcher (« Prevents : un rollback d'image bloqué par le schéma »).
- **Preuve.** `ARCHITECTURE-SPINE.md:197` (Prevents), `:200` (règle d'égalité), `:201` (expand/contract) ; zoltar-infra `docs/adr/0004-environnements-staging-prod-build-once.md:39` (rollback = `git revert` du digest) et `:47` (pas de retour de schéma).
- **Correctif.** Remplacer l'égalité par une **plage compatible** : chaque binaire embarque `schéma_min` et `schéma_max_connu`. Il refuse de tourner si la base est **en dessous** de `schéma_min` (migrate oublié) ; il accepte une base **plus récente**, tant que la migration de contraction qui le casserait n'est pas passée (une contraction n'est appliquée qu'après une release qui n'utilise plus l'objet). Option alternative : enregistrer en base, par migration, la version minimale du binaire capable de lire ce schéma. Dans les deux cas, ajouter un test qui fait tourner le binaire N−1 contre le schéma N.

### C2 — Le refus de démarrer sur une base indisponible contredit la convention actuelle et le contrat `/healthz` — Majeur

- **Problème.** Aujourd'hui, une base indisponible **n'empêche pas** le démarrage : seul `/readyz` échoue. C'est ce que vérifie le smoke test (base arrêtée : `/readyz` 503, `/healthz` 200). Une vérification de schéma bloquante au démarrage de `serve` impose une connexion à la base avant d'écouter. Si Postgres redémarre ou tarde, l'api part en boucle de redémarrage, `up --wait` échoue, et `/healthz` dépend de fait de la base (ADR-0001 : `/healthz` ne touche pas la base). L'ossature contredit la convention existante au lieu de la ratifier.
- **Preuve.** `cmd/zoltar-api/main.go:51-53` ; `scripts/smoke.sh:56-59` ; `docs/adr/0001-go-api-minimale-et-contrat-image.md:14` ; `ARCHITECTURE-SPINE.md:200`.
- **Correctif.** Pour `serve` : démarrer l'écoute, puis vérifier le schéma en tâche de fond ou à chaque `/readyz`. Tant que le schéma est incompatible, `/readyz` répond 503 avec un motif (`"schema": "incompatible"`), et les routes `/api` répondent 503 avec un `code` stable. Pour `sync` et `migrate` (conteneurs éphémères, sans HEALTHCHECK utile), un échec immédiat avec code de sortie non nul est correct. Écrire cette distinction dans AD-14.

### C3 — Le build de l'image et la CI ne savent pas construire le front ni `embed` — Majeur

- **Problème.** AD-13 embarque `web/dist` par `embed`, mais rien n'est décidé sur la façon dont `web/dist` existe au moment de compiler :
  1. **Dockerfile** : aucune étape Node. Il en faut une, épinglée par digest (règle du CLAUDE.md, ADR-0001), avec `npm ci` sur un lockfile commité. La pile dit seulement « Node.js 26 LTS », sans image ni digest.
  2. **Emplacement de l'`embed`** : `//go:embed` ne remonte pas au-dessus du dossier du paquet. `web/dist` à la racine impose un paquet Go dans `web/` (ex. `web/embed.go`), qui sera aussi le projet Node. Même contrainte pour `migrations/*.sql` (AD-14), qui exige un paquet Go dans `migrations/`. L'amorce de structure ne le dit pas.
  3. **`scripts/ci.sh go`** lance `go vet` et `go test` dans une image golang seule. Un motif `embed` sans fichier correspondant est une erreur de compilation : `go vet ./...`, `go test` et golangci-lint échoueront tant que le front n'est pas construit avant, ou qu'un fichier de remplacement n'est pas commité (ex. `web/dist/index.html` minimal, ou motif `all:dist` avec un `.gitkeep`).
  4. **Aucune étape front** dans `ci.sh`, le `Jenkinsfile` ni `make check` : ni `tsc`, ni Vitest, ni lint, ni construction de vérification sur les PR.
  5. **`.dockerignore` / `.gitignore`** : `dist` et `/dist/` ne visent que la racine. `web/node_modules` entrerait dans le contexte de build (lent, et non reproductible si on le copie au lieu de faire `npm ci`). `web/dist` et `web/node_modules` ne sont pas ignorés par git.
- **Preuve.** `ARCHITECTURE-SPINE.md:191`, `:293`, `:317-318` ; `Dockerfile:6-19` ; `scripts/ci.sh:47-61`, `:114-116` ; `Jenkinsfile:30-43` ; `Makefile:7` ; `.dockerignore:4` ; `.gitignore:2-3` ; `CLAUDE.md` (« Images de base et outils de CI épinglés »).
- **Correctif.** Ajouter une AD (ou compléter AD-13) qui décide :
  - une étape `FROM node:26-<variante>@sha256:… AS web` dans le Dockerfile (`npm ci`, puis `npm run build`), puis `COPY --from=web /web/dist web/dist` dans l'étape golang avant `go build` ;
  - le paquet `web` (Go) qui porte `//go:embed all:dist`, et le paquet `migrations` qui porte `//go:embed *.sql` ;
  - la stratégie pour `go vet`/`go test` sans front construit : un `web/dist/index.html` de remplacement commité, que l'étape Node écrase ;
  - un sous-commande `ci.sh web` (image Node lue dans le Dockerfile, comme `cmd_go` lit l'image golang par `awk`, `scripts/ci.sh:49`), un stage Jenkins et une cible `make web` dans `make check` ;
  - `web/node_modules` et `web/dist` dans `.dockerignore` (le `dist` produit dans l'image vient de l'étape Node) et dans `.gitignore` (sauf le fichier de remplacement).

  Mettre à jour en conséquence l'arborescence du `CLAUDE.md`. Ce choix change le contrat de build de l'ADR-0001 : il relève d'une ADR (ADR-0003 : « un document BMAD propose, une ADR acte »).

### C4 — Les tests contre un vrai Postgres n'ont pas de place dans la CI — Majeur

- **Problème.** Les conventions exigent des tests d'adaptateurs « contre un vrai Postgres » et un test de reconstruction des projections. Or `ci.sh go` lance `go test ./...` dans un conteneur golang seul, sans base, sur le démon dind. Ni le moyen (conteneur Postgres sur un réseau Docker dédié, comme `smoke.sh`), ni la sélection (build tag `integration`, variable d'environnement), ni l'épinglage de l'image Postgres ne sont décidés. Une bibliothèque du type testcontainers irait contre « bibliothèque standard d'abord ».
- **Preuve.** `ARCHITECTURE-SPINE.md:281` ; `scripts/ci.sh:47-59` ; `scripts/smoke.sh:38-43` (patron existant, réseau dédié).
- **Correctif.** Décider : une sous-commande `ci.sh db-tests` qui crée un réseau Docker, démarre `postgres:18@sha256:…`, puis lance `go test -tags integration ./...` dans l'image golang sur ce réseau (variables `PG*` fournies) ; même cible en local dans `make check`. Les tests d'intégration lisent les `PG*` et **échouent** s'ils manquent (pas de `t.Skip` silencieux, qui serait une valeur de repli déguisée). Profiter de l'occasion pour épingler `postgres:18` et `curlimages/curl:latest` dans `smoke.sh` (dette existante, `scripts/smoke.sh:23`, `:42`).

### C5 — Conteneurs éphémères `sync` et `migrate` : réseau, labels Traefik, HEALTHCHECK et mémoire non décidés — Majeur

- **Problème.** AD-15 lance `zoltar-api sync` « dans un conteneur éphémère de la même image », et le memlog fait enchaîner `migrate` au déploiement. Quatre conséquences pour zoltar-infra ne sont ni décidées ni différées :
  1. **Réseau de sortie.** Le réseau `data` est `internal: true`, donc sans Internet. L'api sort aujourd'hui par `edge`. Un conteneur `sync` seulement sur `data` ne pourra joindre ni les sources ni le service de surveillance. Le mettre sur `edge` le place sur le réseau partagé avec Traefik et l'autre environnement (dette connue d'ADR-0004 infra).
  2. **Labels Traefik.** Un `docker compose run zoltar-api sync` reprend les labels du service : le conteneur éphémère devient candidat backend du routeur `zoltar-<env>`. Traefik ignore en principe un conteneur dont le healthcheck n'est pas `healthy`, mais c'est une protection implicite et fragile.
  3. **HEALTHCHECK hérité.** Le HEALTHCHECK de l'image interroge `/healthz` ; `sync` et `migrate` n'écoutent pas, donc ils passent `unhealthy`. Un `up --wait` qui inclurait `migrate` comme service échouerait.
  4. **Mémoire.** La règle infra impose une limite sur chaque service. En staging, l'api a 256 Mo. Un `sync` lancé pendant que `serve` tourne consomme sa propre mémoire. Aucune limite ni `GOMEMLIMIT` n'est prévue pour lui.
- **Preuve.** `ARCHITECTURE-SPINE.md:208`, `:330` ; `.memlog.md:30-31` ; zoltar-infra `stacks/zoltar/compose.yml:36-40`, `stacks/zoltar/compose.app.yml:32-42`, `stacks/zoltar/envs/staging/config.env:22`, `CLAUDE.md:25-26` ; `Dockerfile:27`.
- **Correctif.** Ajouter à « Différé » (côté zoltar-infra, avant la tranche fine en prod) **ou** décider ici, avec des options :
  - (a) un service Compose `zoltar-jobs` distinct (même image et même digest, `healthcheck: disable: true`, aucun label Traefik, limite mémoire propre, par exemple 128 Mo en staging), lancé par `docker compose run --rm zoltar-jobs sync|migrate` ;
  - (b) le même service avec `--no-deps --label traefik.enable=false` et `--no-healthcheck`, plus fragile.

  Le réseau de sortie se décide dans le même temps : un réseau `egress` par environnement plutôt qu'`edge` résorberait en partie la dette d'isolation. Le profil Compose doit rester dans la liste fermée de l'infra (`app` plutôt qu'un nouveau profil `jobs`, sinon il faut amender la règle). Côté app, fixer `GOMEMLIMIT` par variable dans Compose, sous la limite du conteneur.

### C6 — L'étape `migrate` du déploiement n'existe pas côté infra et n'est pas différée — Majeur

- **Problème.** Le memlog décide que « le déploiement (zoltar-infra) enchaîne sauvegarde → migrate → démarrage ». Mais `deploy.yml` fait seulement `up -d --wait --remove-orphans`. La table « Différé » liste la sauvegarde, le déclencheur de synchro, la sonde et la prod en tailnet, mais **pas** l'étape `migrate` dans `deploy.yml` ni son ordre par rapport à l'ancien conteneur. Une api avec le schéma vérifié (C1, C2) ne démarrera pas sur un premier déploiement sans cette étape.
- **Preuve.** `.memlog.md:30` ; `ARCHITECTURE-SPINE.md:199`, `:390-392` ; zoltar-infra `ansible/deploy.yml:91-93`.
- **Correctif.** Ajouter une ligne à « Différé » : « Étape `migrate` dans `deploy.yml` (après sauvegarde, avant `up`, conteneur éphémère de la nouvelle image, échec = arrêt du déploiement) — relève de zoltar-infra — avant la première story qui crée une table. » Préciser aussi « expand puis contract, dans deux versions distinctes » : avec des images `tree-<hash>`, il s'agit de **deux releases déployées en prod**, pas de deux images.

### C7 — La route publique `/webhooks` du staging contredit AD-16 — Majeur

- **Problème.** AD-16 exige la session sur toute route, hors `/healthz`, `/readyz`, `/version` et le parcours de connexion. Or zoltar-infra expose aujourd'hui `hooks.staging.zoltar.cloud/webhooks` **publiquement** vers la même api, et l'ADR-0005 compte sur une « signature vérifiée par l'app ». La brique 1 synchronise en tirant (aucun webhook de source). L'ossature ne dit ni que cette route disparaît, ni comment l'app doit la traiter : si un jour une route `/webhooks` est ajoutée, elle sera publique en staging, sans session.
- **Preuve.** `ARCHITECTURE-SPINE.md:219-221` ; zoltar-infra `docs/adr/0005-acces-staging-tailnet.md:39-42`, `stacks/zoltar/envs/staging/compose.app.yml:15-17`, `CLAUDE.md:29`.
- **Correctif.** Ajouter à AD-16 : « Brique 1 : aucune route `/webhooks` ; l'app répond 404 sous ce préfixe. » Ajouter à « Différé » : retrait (ou maintien explicite) du routeur `hooks.staging` dans zoltar-infra, à décider dans la même ADR infra que la prod en `tailnet-only`. Si un webhook arrive plus tard, il exigera une AD dédiée (signature, aucune session, aucun contenu stocké hors photo).

### C8 — Contrat de variables incomplet et non découpé par sous-commande — Majeur

- **Problème.**
  1. **Secrets OAuth des sources absents.** AD-18 liste le client OAuth **Google de connexion**, mais pas les clients OAuth des connecteurs (Google Agenda, Microsoft 365, Jira/Atlassian, Linear, Slack). AD-17 met « la connexion OAuth des sources » en base. On ne sait pas si `client_id` et `client_secret` des applications OAuth sont des variables requises (contrat ADR-0001, secrets SOPS) ou des lignes chiffrées en base.
  2. **Sous-commandes.** ADR-0001 rend toutes les variables requises. Le code a déjà ratifié un sous-ensemble par sous-commande : `healthcheck` ne lit que le port (`config.PortFrom`). L'ossature ne dit pas quelles variables exigent `migrate` (sans doute `PG*` seulement), `sync` (pas de port, pas d'OIDC de connexion) et `serve`. Sans cela, `migrate` exigera par exemple la clé de chiffrement et l'adresse autorisée.
  3. **Placement côté infra.** L'adresse e-mail autorisée est une donnée personnelle. Dans `config.env`, elle serait commitée dans zoltar-infra. Rien ne dit qu'elle doit aller dans `secrets.sops.env`, ni que `compose.app.yml` et les exemples `secrets.sops.env.example` doivent être étendus.
  4. **Smoke test.** `smoke.sh` lance l'api avec les seules variables actuelles. Avec le contrat étendu, il devra fournir des valeurs factices pour toutes les nouvelles variables, et passer `migrate` avant `serve`.
- **Preuve.** `ARCHITECTURE-SPINE.md:228`, `:238-240` ; `internal/config/config.go:22-24`, `:52-61` ; `cmd/zoltar-api/main.go:30-32`, `:95-97` ; `scripts/smoke.sh:44-47` ; zoltar-infra `stacks/zoltar/compose.app.yml:22-31`, `stacks/zoltar/envs/staging/secrets.sops.env.example:5`.
- **Correctif.** Dans l'ADR qui amende ADR-0001 (déjà prévue par AD-18) : un tableau variable × sous-commande × secret ou non × fichier infra (`config.env` / `secrets.sops.env`). Trancher les clients OAuth des sources. Recommandation : variables requises `ZOLTAR_OAUTH_<FOURNISSEUR>_CLIENT_ID/SECRET`, en secrets SOPS ; les jetons par source restent en base, chiffrés. Ratifier le motif `config.PortFrom` : une fonction de chargement par sous-commande, chacune en fail-fast. Ajouter `smoke.sh` à la liste des fichiers à adapter.

### C9 — `serve` « par défaut » : le binaire actuel ne rejette pas une sous-commande inconnue — Mineur

- **Problème.** AD-13 introduit `serve (par défaut)`, compatible avec `ENTRYPOINT ["/zoltar-api"]` sans `CMD`. Mais le code actuel lance le serveur pour **tout** argument autre que `healthcheck`. Deux conséquences :
  - lancer `zoltar-api migrate` avec une image d'avant la sous-commande (rollback, erreur de digest) démarre un serveur qui ne s'arrête jamais, et le déploiement reste bloqué ;
  - les schémas (`ARCHITECTURE-SPINE.md:41`, `:329`) écrivent `zoltar-api serve`, ce qui peut pousser l'infra à ajouter un `command: serve` qu'une image ancienne ne comprend pas.
- **Preuve.** `cmd/zoltar-api/main.go:1-6`, `:30-32` ; `Dockerfile:28` ; `ARCHITECTURE-SPINE.md:190`.
- **Correctif.** Ratifier : sans argument = `serve` (aucun `command:` côté Compose) ; `serve` explicite accepté ; tout argument inconnu = message d'usage et code de sortie 2. Livrer ce rejet **avant** la première image qui introduit `migrate`/`sync`, pour qu'un rollback vers cette image reste sûr.

### C10 — Arrêt propre sur SIGTERM non précisé pour `sync` et la synchro à la demande — Mineur

- **Problème.** Le contrat ADR-0001 impose un arrêt propre en moins de 10 s. `serve` laisse 8 s aux requêtes en cours. Une synchro à la demande lancée dans `serve`, ou un conteneur `sync` arrêté par un redéploiement, peut lire des sources lentes bien plus longtemps. L'ossature ne dit pas que la synchro propage le contexte d'annulation, ni ce qui arrive à une photo à moitié écrite.
- **Preuve.** `docs/adr/0001-go-api-minimale-et-contrat-image.md:16` ; `cmd/zoltar-api/main.go:81-85` ; `ARCHITECTURE-SPINE.md:208-209`.
- **Correctif.** Ajouter à AD-15 : la synchro reçoit le `context` du signal ; chaque source écrit sa photo dans une transaction (tout ou rien) ; une interruption laisse la photo précédente et note l'échec ; le verrou consultatif est pris au niveau de la session et se libère à la fermeture de la connexion.

### C11 — Paquets existants hors du graphe de dépendances d'AD-1 — Mineur

- **Problème.** AD-1 n'autorise que `cockpit` → `noyau` → `platform`, et un test d'architecture vérifiera le sens des imports. `internal/config`, `internal/buildinfo` et `internal/httpapi` sont marqués « existants » sans place dans ce graphe. `httpapi` (le mux actuel, les routes de santé) recoupe `platform/httpx` et l'adaptateur HTTP du cockpit : on ne sait pas qui monte `/api` et la SPA, ni si `httpapi` devient la racine de composition.
- **Preuve.** `ARCHITECTURE-SPINE.md:50`, `:68-71`, `:316` ; `internal/httpapi/httpapi.go:20-49`.
- **Correctif.** Ratifier : `config` et `buildinfo` sont des feuilles utilisables par `cmd` et `platform` ; `httpapi` reste l'assembleur du mux (santé, `/api`, SPA), importé seulement par `cmd`, et importe les paquets publics des modules. Le test d'architecture inclut ces règles.

### C12 — Langue des clés JSON et incohérence avec le memlog — Mineur

- **Problème.** La convention dit « identifiants en anglais (…), comme le code existant », mais le format d'erreur d'AD-21 utilise une clé française (`"erreur"`). Les réponses JSON existantes sont en anglais (`status`, `database`, `env`, `tree`). Le memlog garde encore des noms français (`plan_valide`, `sujet_traite`, `POST /api/journees/{date}/valider`), et note « À confirmer par l'utilisateur » pour la langue du code : l'ossature tranche pour l'anglais sans que la confirmation soit consignée.
- **Preuve.** `ARCHITECTURE-SPINE.md:269`, `:275` ; `internal/httpapi/httpapi.go:28`, `:36-39`, `:43-45` ; `.memlog.md:38`, `:42-43`, `:45`.
- **Correctif.** Passer à `{"error": {"code": "...", "message": "..."}}` (message en français, clé en anglais), ou acter l'exception. Consigner la confirmation de l'utilisateur dans le memlog, et y corriger les noms d'événements et de routes.

### C13 — Dépendances : « bibliothèque standard d'abord » non justifié pour les ajouts et les trous — Mineur

- **Problème.** La pile ajoute `golang.org/x/oauth2` et `go-oidc/v3` (qui tire `go-jose`) sans justification. Restent non décidés :
  - la génération des UUIDv7 (bibliothèque standard si la toolchain 1.27 la fournit, sinon une implémentation maison d'une vingtaine de lignes, sinon `google/uuid`) ;
  - le parseur ICS ;
  - l'usage ou non des SDK des fournisseurs (Microsoft Graph, Slack, Jira), qui pèsent lourd en dépendances et en mémoire ;
  - l'outil de migration (goose est différé, mais il pèse sur les dépendances).

  Côté front, React Router est la seule bibliothèque nommée hors React et Vite, ce qui est cohérent. Le lint TypeScript n'est pas choisi (voir C3).
- **Preuve.** `CLAUDE.md` (« Dépendances minimales : bibliothèque standard d'abord ») ; `go.mod:7` ; `ARCHITECTURE-SPINE.md:286-299`, `:387`.
- **Correctif.** Ajouter une ligne de convention : « connecteurs en `net/http` + `encoding/json`, sans SDK de fournisseur ; toute nouvelle dépendance Go est justifiée dans la story qui l'introduit ». Une phrase par ajout dans la pile (pourquoi `go-oidc` plutôt qu'une vérification de JWT maison : la vérification de signature et la rotation JWKS sont risquées à refaire). Trancher l'UUIDv7.

### C14 — Fuseau horaire : dépendance implicite au tzdata de l'image — Mineur

- **Problème.** AD-12 charge `Africa/Porto-Novo` par son nom. Le binaire statique dépend alors de la base tz de l'image distroless, ou de celle du poste pour les tests. Une divergence de base tz entre le poste, la CI et l'image donnerait des résultats différents.
- **Preuve.** `ARCHITECTURE-SPINE.md:182` ; `Dockerfile:22`.
- **Correctif.** Importer `time/tzdata` (bibliothèque standard, environ 450 Ko) dans le paquet qui fixe le fuseau, ou utiliser `time.FixedZone("Africa/Porto-Novo", 3600)` puisque le fuseau n'a pas d'heure d'été. Choisir l'un des deux dans AD-12.

### C15 — Décisions marquées [ADOPTED] sans ADR prévue, alors qu'ADR-0003 l'exige — Mineur

- **Problème.** ADR-0003 dispose qu'« un document BMAD propose, une ADR acte ». L'ossature prévoit une ADR pour AD-18 (contrat de variables) et une ADR infra pour la prod en `tailnet-only`. D'autres décisions changent le contrat avec zoltar-infra ou le build, et n'ont pas d'ADR prévue :
  - AD-13 (étape Node, `embed`, nouvelles sous-commandes) ;
  - AD-14 (`migrate` au déploiement) ;
  - AD-15 (conteneur éphémère, sortie réseau) ;
  - AD-19 (exception bornée à NFR-4) ;
  - le pari event sourcing (Q5).

  Le statut `[ADOPTED]` peut aussi se lire, à tort, comme « acté ».
- **Preuve.** `docs/adr/0003-methode-bmad.md:30` ; `ARCHITECTURE-SPINE.md:8`, `:185`, `:194`, `:203`, `:240`.
- **Correctif.** Ajouter une section « ADR à écrire » : ADR-0005 (contrat d'exécution étendu : sous-commandes, variables, conteneurs éphémères, migrate au déploiement — amende ADR-0001), ADR-0006 (build front embarqué — amende ADR-0001 et 0002), ADR-0007 (event sourcing pour la brique 1, Q5), plus les ADR zoltar-infra (prod `tailnet-only` et `/webhooks`, réseau de sortie et jobs, sauvegarde et migrate). Préciser que `[ADOPTED]` veut dire « retenu dans l'ossature, à acter par ADR ».

### C16 — Points conformes à noter (aucune action) — Information

- Image unique par hash d'arbre, jamais reconstruite (AD-13) : conforme à ADR-0001, ADR-0002, au `CLAUDE.md` et à `ci.sh require`.
- `/healthz`, `/readyz`, `/version` exclus de la session (AD-16) : `smoke.sh` reste valide.
- Variables `ZOLTAR_*` requises sans défaut (AD-18) : conforme, sous réserve de C8.
- Expand/contract (AD-14) : conforme à ADR-0004 infra, sous réserve de C1.
- Postgres 18, une base par env, schémas par module : compatible avec `stacks/zoltar/compose.yml`. Pistes à différer : un rôle applicatif distinct du rôle propriétaire (dette notée dans `stacks/zoltar/compose.app.yml:26`), avec `migrate` en propriétaire et `serve`/`sync` en rôle restreint, voire un rôle par module pour faire respecter AD-2 par Postgres.
- Rejet de Temporal (mémoire) cohérent avec les limites de 256 Mo en staging.
