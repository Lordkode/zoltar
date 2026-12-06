# Revue : vérification technique de l'ossature (versions, existence, faits affirmés)

- **Objet :** `ARCHITECTURE-SPINE.md` (brique 1, 2026-12-05) et l'entrée `(version)` de son `.memlog.md`
- **Consigne :** vérifier que chaque décision engagée a été recherchée ou confrontée à la réalité (web, projet existant, starter), et non affirmée de mémoire.
- **Date de la vérification :** 2026-12-05
- **Méthode :** commandes rejouées (`go list -m -versions`, `go mod download -json`, `go doc` avec la toolchain go1.27.4 du projet, `npm view … version peerDependencies engines dist-tags`, `nodejs.org/dist/index.json`, `go.dev/dl/?mode=json`, `postgresql.org/versions.json`, Docker Hub), expériences Docker sur l'image distroless épinglée par le `Dockerfile`, lecture de `go.mod`, `Dockerfile`, `zoltar-infra/stacks/zoltar/compose.yml` et `compose.app.yml`, et recherches web (sources en fin de document).

## Verdict

Les numéros de version de la Pile sont **exacts et à jour** : je les retrouve tous, au patch près, comme dernières versions publiées. Le memlog le dit honnêtement. En revanche, la vérification s'est arrêtée au numéro : **la compatibilité entre les briques n'a pas été vérifiée**. Le choix de **TypeScript 7** casse l'outillage de lint TypeScript courant. Plusieurs faits techniques des AD sont **incomplets au point d'induire en erreur une story** : `embed` de `web/dist`, cookie `SameSite=Strict` avec OIDC, verrou consultatif avec un pool, fuseau dans un binaire statique. Rien n'invalide le paradigme. Il faut corriger ou préciser cinq points avant de tirer les stories.

## 1. Pile technique : versions

| Élément | Ossature | Constaté le 2026-12-05 | Statut |
| --- | --- | --- | --- |
| Go (toolchain) | 1.27.4 | `go.dev/dl` : go1.27.4 (stable), go1.26.11 ; `go.mod` : `go 1.27`, `toolchain go1.27.4` | OK, conforme au projet |
| pgx | v5.13.0 | dernière v5.13.0 ; présente dans `go.mod` | OK |
| PostgreSQL | 18 | 18.7 (supporté jusqu'au 2030-11-14). **PostgreSQL 19.0 est sorti le 2026-11-19** et c'est la version « current ». | À expliciter (voir 1.1) |
| golang.org/x/oauth2 | v0.38.0 | dernière v0.38.0 ; son `go.mod` exige `go 1.26.0` | OK |
| github.com/coreos/go-oidc/v3 | v3.22.0 | dernière v3.22.0 ; `go 1.25.0`, dépend de go-jose/v4 v4.1.8 et x/oauth2 v0.36.0 (MVS montera à 0.38.0) | OK |
| pressly/goose (memlog, différé) | v3.30.2 | dernière v3.30.2 ; `go 1.26.0` | OK, mais voir 1.3 |
| Node.js | 26 LTS | v26.14.0 « Lithium », LTS depuis v26.13.0 (2026-10-28) ; v24 « Krypton » et v22 « Jod » encore maintenues | OK (LTS récente) |
| TypeScript | 7.0.2 | `latest` = 7.0.2 (2026-07-08) ; `rc` 7.1.1-rc ; dernière 6.x = 6.0.3 | Version exacte, **compatibilité KO** (voir 2.1) |
| React | 19.3.1 | 19.3.1 (react et react-dom) ; `@types/react` 19.3.3 | OK |
| React Router | 8.5.3 | 8.5.3 ; v8 sortie le 2026-06-17 ; pairs : react et react-dom >= 19.2.7, Node >= 22.22 | OK, mode à préciser (voir 2.2) |
| Vite | 8.4.1 | 8.4.1 ; moteur Node `^20.19 \|\| >=22.12` | OK |
| @vitejs/plugin-react | 6.3.1 | 6.3.1 ; pair `vite ^8.0.0` | OK |
| Vitest | 5.1.2 | 5.1.2 ; pair `vite ^6.4 \|\| ^7 \|\| ^8` ; moteur Node `>=26.0.0` accepté | OK |
| Image d'exécution | distroless static-debian13 nonroot, épinglée par digest | `Dockerfile` : `static-debian13:nonroot@sha256:8ce6dd87…` ; contient tzdata, tzdata-legacy, ca-certificates, `/etc/passwd` | OK (voir 3.4) |

### 1.1 PostgreSQL 18 alors que la 19 est sortie

Garder la 18 se défend : elle est déjà déployée par zoltar-infra, supportée jusqu'en 2030, et une version .0 sortie il y a deux semaines n'est pas un bon choix pour un projet qui ne parie que sur une chose (R2). Mais l'ossature ne dit pas que ce choix est **délibéré**. À ajouter : « 18 (déjà déployée ; montée en 19 = chantier zoltar-infra, avec `pg_upgrade` ou dump/restore) ».

Constat annexe, côté zoltar-infra : `compose.yml` utilise `image: postgres:18`, un tag flottant sans digest. Cela contredit la règle d'épinglage qu'applique ce repo. Ce n'est pas l'objet de l'ossature, mais c'est à signaler à zoltar-infra.

### 1.2 Toolchain locale

Le `go` installé sur le poste est 1.25.1. go1.27.4 est téléchargé automatiquement par `GOTOOLCHAIN` grâce à la directive `toolchain`. Ça marche, mais un environnement avec `GOTOOLCHAIN=local` (CI hors ligne, par exemple) échouerait. Ce n'est pas propre à l'ossature, juste à savoir.

### 1.3 goose : empreinte de dépendances

Le `go.mod` de goose v3.30.2 requiert les pilotes ClickHouse, MySQL, MSSQL, libsql, Vertica, YDB, sqlite (modernc) et le client moby. Grâce à l'élagage du graphe de modules, seuls les paquets importés sont compilés. Mais `go.sum`, Dependabot et la surface d'audit grossissent. goose passe aussi par `database/sql`, ce qui imposerait `pgx/v5/stdlib`. Avec la règle « bibliothèque standard d'abord », cela pèse en faveur de l'exécuteur maison (une table de versions et des fichiers SQL embarqués), ou de l'API `goose.Provider` sans le binaire CLI. Le différé reste valable, mais ce critère devrait y figurer.

## 2. Existence et adéquation

### 2.1 TypeScript 7 : version réelle, mais l'écosystème de lint ne suit pas (constat majeur)

- `typescript@7.0.2` est le portage natif en Go. Son paquet npm n'exporte plus l'API de compilateur historique : il expose seulement `tsc` et des points d'entrée `./unstable/*` (`unstable/sync`, `unstable/async`, `unstable/ast`…).
- **`typescript-eslint` 8.74.0 (dernière, ainsi que le canari 8.74.1-alpha) déclare `typescript: ">=4.8.4 <6.1.0"`.** Avec TS 7, l'installation lève un conflit de pair et le lint typé ne fonctionne pas. Tout outil qui consomme l'API JS de TypeScript est dans le même cas.
- Vite 8 et plugin-react 6 ne dépendent pas de TypeScript : la transpilation passe par Oxc et Rolldown. Vite 8, plugin-react 6 et Vitest 5 fonctionnent donc avec TS 7, mais **seulement parce qu'ils l'ignorent**. La vérification de types reste `tsc --noEmit` (TS 7 la fait bien). `@react-router/dev` accepte `typescript ^7.0.0`, ce qui est sans effet si le mode framework n'est pas retenu.
- Le repo impose un lint (golangci-lint, shellcheck dans `make check`). Le front en voudra un. Il faut choisir et l'écrire dans la Pile :
  - **(a) TS 6.0.3 + ESLint + typescript-eslint :** éprouvé, compatible partout, mais une version majeure en retard ;
  - **(b) TS 7.0.2 + un linter qui ne dépend pas de l'API JS de TS** (oxlint, Biome) : rapide, mais moins de règles typées. C'est un deuxième choix d'outillage récent, ce qui frôle la règle R2 « technologie éprouvée » ;
  - **(c) TS 7 sans lint typé :** `tsc` plus des règles syntaxiques seulement.

  Pour un front marqué « technologie éprouvée », **(a)** est le choix le plus cohérent avec R2. Le memlog montre que seul le numéro a été vérifié : rien n'a été fait sur les pairs.

### 2.2 React Router 8 en SPA embarquée : oui, mais il faut nommer le mode

React Router 8 garde trois modes additifs : déclaratif (`BrowserRouter`), données (`createBrowserRouter` + `RouterProvider`, importé de `react-router/dom`) et framework (plugin Vite `@react-router/dev`). Les modes déclaratif et données marchent avec un Vite simple, sans plugin. Le « SPA mode » de la documentation désigne le **mode framework avec `ssr: false`**, qui ajoute `@react-router/dev` et ses conventions. `react-router-dom` n'existe plus en v8.

L'ossature dit seulement « React Router ». Deux stories pourraient donc partir l'une en mode données, l'autre en mode framework. Recommandation : **mode données** (`createBrowserRouter`), sans plugin framework. C'est cohérent avec « un seul module client d'API » et cela évite un second outillage.

Conséquence côté Go, absente d'AD-13 : avec un routage côté client, l'api doit renvoyer `index.html` pour toute route GET qui n'est ni `/api/*`, ni un fichier de `dist`, ni `/healthz`, `/readyz` ou `/version`. Il faut aussi des en-têtes de cache distincts : `index.html` sans cache, `assets/*` hachés en `immutable`.

### 2.3 go-oidc v3 + x/oauth2 pour « Se connecter avec Google »

C'est adapté et c'est le couple standard. Émetteur `https://accounts.google.com`, découverte OIDC, vérification de l'ID token par `Verifier` (signature, `aud`, `exp`). x/oauth2 fournit PKCE (`GenerateVerifier`, `S256ChallengeOption`). Points à écrire dans AD-16 :

- vérifier la claim **`email_verified == true`** en plus de comparer l'adresse : l'AD dit « adresse vérifiée », mais il faut le transformer en règle de code ;
- générer et vérifier `state` et `nonce`.

### 2.4 Node 26 LTS

C'est confirmé : LTS « Lithium », v26.14.0 du 2026-11-30. Vitest 5 accepte `>=26.0.0`. L'ossature doit fixer **la version exacte et l'image Node épinglée par digest** pour l'étage de build du `Dockerfile`, conformément à la règle « outils de CI épinglés ». Aujourd'hui, le `Dockerfile` n'a pas d'étage Node.

### 2.5 distroless static-debian13

L'image existe : celle du `Dockerfile` est épinglée et récupérable. Debian 13 (trixie) est la stable. Je l'ai vérifié par `docker export` : l'image contient `usr/share/zoneinfo/Africa/Porto-Novo`, les paquets `tzdata` et `tzdata-legacy`, et `etc/ssl/certs/ca-certificates.crt`. Ce dernier est indispensable aux appels HTTPS vers Google, Microsoft, Jira, Linear et Slack, et il est bien là.

## 3. Faits techniques affirmés dans les AD

### 3.1 AD-13 : « La SPA est compilée dans `web/dist` et embarquée dans le binaire par `embed` » (incomplet, piège réel)

- Un motif `//go:embed` ne peut pas contenir `..` et ne voit que les fichiers du dossier du paquet et de ses sous-dossiers. **`cmd/zoltar-api` ou `internal/...` ne peuvent pas embarquer `web/dist`.** Il faut un paquet Go **dans `web/`** (par exemple `web/embed.go`, `package web`, `//go:embed all:dist`, exportant un `fs.FS`), ou un paquet à la racine.
- `all:` est nécessaire si un fichier commence par `.` ou `_`. Sans ce préfixe, ces fichiers sont exclus en silence.
- **Si `web/dist` n'existe pas, `go build`, `go vet`, `go test` et golangci-lint échouent** (« pattern all:dist: no matching files found »). `make check`, `scripts/ci.sh` et l'étage Go du `Dockerfile` doivent donc soit construire le front avant, soit compiler contre un `dist` minimal versionné (un `index.html` de remplacement), soit utiliser une étiquette de build. C'est à trancher dans l'ossature : la décision touche le pipeline et la règle « jamais de rebuild ».
- `web/dist` doit être ignoré par git. Sinon le hash d'arbre (`tree-<hash>`) dépend d'un artefact généré.
- L'amorce de structure place `web/` à la racine sans paquet Go. Il faut l'ajouter.

### 3.2 AD-16 : cookie `SameSite=Strict` et connexion Google (probablement faux tel quel)

Le retour de Google (`/callback`) est une navigation de premier niveau initiée par un site tiers. **Un cookie `SameSite=Strict` n'y est pas envoyé.** Et après que le callback a posé la session, la redirection vers `/` fait encore partie d'une chaîne cross-site : Firefox, en particulier, ne joint pas les cookies Strict après une redirection cross-origin. Deux conséquences :

- le cookie de transaction (`state`, `nonce`, vérificateur PKCE) doit être **`SameSite=Lax`**. Sinon la vérification de `state` échoue toujours ;
- le cookie de session en Strict peut sembler absent juste après la connexion. Parade classique : le callback répond par une page HTML qui redirige côté client (même site), ou bien la session passe en Lax. L'anti-CSRF est déjà assuré par l'en-tête obligatoire sur les écritures, ce qui rend Lax acceptable.

Rédaction proposée : « transaction OIDC en cookie `Lax` de courte durée ; session `HttpOnly`, `Secure`, `SameSite=Strict` posée puis atteinte par une redirection même-site (page intermédiaire) ; ou session `Lax` + en-tête anti-CSRF ». À trancher, mais pas à laisser tel quel.

### 3.3 AD-15 : verrou consultatif Postgres (juste, mais une mise en œuvre naïve casse)

`pg_try_advisory_lock(key)` existe et renvoie `false` sans attendre. C'est le bon outil, et chaque environnement a sa propre base, donc il n'y a pas d'interférence entre staging et prod. Mais :

- c'est un verrou **de session** : avec `pgxpool`, il faut **réserver une connexion** (`pool.Acquire`) pendant toute la synchro, puis libérer le verrou sur cette même connexion. Si on le prend via le pool, il peut rester accroché à une connexion rendue au pool, ou être libéré sur une autre connexion, ce qui échoue ;
- l'alternative `pg_try_advisory_xact_lock` impose de tenir **une transaction ouverte pendant les appels HTTP aux sources**. C'est déconseillé : transaction longue, `idle in transaction`.

La clé (un `bigint`) doit être une constante partagée par `serve` et `sync`. Si le processus meurt, la connexion se ferme et le verrou tombe (bon comportement à documenter). Pour la synchro à la demande « qui sort sans rien faire », l'API doit répondre « synchro déjà en cours » (un code d'erreur stable, AD-21).

### 3.4 AD-12 : fuseau `Africa/Porto-Novo` dans un binaire statique

- Le nom est valide. C'est un lien vers `Africa/Lagos` dans les données tz (fichier `backward`, paquet Debian `tzdata-legacy`), et la politique tz garantit la stabilité des anciens noms. C'est bien WAT, UTC+1, sans heure d'été : je l'ai vérifié en janvier et en juillet 2026.
- Expérience (binaire `CGO_ENABLED=0`, go1.27.4) :
  - **image `scratch`, sans import :** `unknown time zone Africa/Porto-Novo` ;
  - **image distroless static-debian13, sans import :** OK, car l'image fournit zoneinfo et tzdata-legacy ;
  - **image `scratch` avec `import _ "time/tzdata"` :** OK, le binaire grossit d'environ 410 Ko (2,48 Mo vers 2,90 Mo).
- Aujourd'hui, ça marche donc **par accident d'image** : le jour où Debian ou distroless retireront `tzdata-legacy`, qui sert justement aux anciens liens, `LoadLocation` échouera au démarrage. Il faut que l'ossature fixe l'une des deux options :
  - **(a)** `import _ "time/tzdata"` dans le seul paquet qui porte le fuseau ;
  - **(b)** `time.FixedZone("WAT", 3600)`, sans aucune dépendance aux données tz. C'est exact tant que le Bénin ne change pas d'heure légale.

  **(a)** est le plus robuste avec le nom IANA. **(b)** est le plus simple et convient à un domaine pur. Dans les deux cas, ajouter un test qui charge le fuseau.
- Côté SQL : le serveur `postgres:18` tourne en `TimeZone=Etc/UTC`. Toute date de Journée doit être une colonne `date` calculée par l'app, jamais un `::date` sur un `timestamptz` en SQL.

### 3.5 AD-9 : UUIDv7 (juste, et c'est maintenant dans la bibliothèque standard)

Go 1.27 contient un paquet standard **`uuid`** (RFC 9562) avec `uuid.NewV7()`, `NewV4`, `Parse`… Je l'ai vérifié par `go doc uuid` avec la toolchain du projet. Il ne faut donc **aucune dépendance** (`github.com/google/uuid` est inutile), ce qui va dans le sens de la règle « bibliothèque standard d'abord ». L'ossature devrait le dire, sinon une story ajoutera google/uuid.

Nuance avec AD-3 : `uuid.NewV7()` lit l'horloge et l'aléa en interne. Il doit donc rester derrière l'interface de générateur injectée, pas être appelé dans le domaine.

PostgreSQL 18 a aussi une fonction native `uuidv7()`, une alternative écartée de fait par « générés par l'application ». À mentionner comme écartée.

AD-9 dit aussi : « Le Sujet issu d'une source dérive son identifiant du couple (source, identifiant externe) ». Il faut fixer **comment** : UUIDv5 ou v8 par hachage, ou une clé composite. Sinon deux stories dériveront différemment.

### 3.6 AD-18 : AES-256-GCM, bibliothèque standard (juste)

`crypto/aes` + `crypto/cipher` (`NewGCM`) le permettent. Depuis Go 1.24, **`cipher.NewGCMWithRandomNonce`** (présent en 1.27, vérifié) génère un nonce aléatoire de 96 bits et le préfixe au chiffré. Cela supprime la principale source d'erreur, la réutilisation de nonce. Recommandations à écrire :

- clé de 32 octets décodée de la variable (base64), avec un échec au démarrage si la longueur est fausse ;
- utiliser les **données additionnelles (AAD)** pour lier le chiffré à sa ligne (identifiant de la source), afin d'empêcher l'échange de jetons entre lignes ;
- la limite d'environ 2^32 chiffrements par clé avec des nonces aléatoires est sans objet ici.

### 3.7 Faits d'infrastructure induits, à remonter à zoltar-infra

- **Réseau de `zoltar-api sync` :** le réseau `data` est `internal: true`, donc sans sortie Internet. Le service api sort par `edge`. Le conteneur éphémère de synchro doit être attaché à `data` (Postgres) **et** à un réseau avec sortie, sinon aucune source n'est joignable. Ce n'est écrit nulle part.
- **Jetons Google des sources et statut « Testing » :** d'après Google, un projet OAuth externe en statut « Testing » reçoit des refresh tokens **qui expirent au bout de 7 jours**, sauf si les seuls scopes sont nom, e-mail et profil. La connexion OIDC n'est pas concernée. Les **connecteurs agenda** (scope Calendar en lecture, scope sensible) le sont. Il faut passer l'app en « Production » (écran « app non vérifiée » acceptable pour un seul utilisateur) ou accepter une reconnexion hebdomadaire. À ajouter aux risques d'AD-10 ou AD-17, avec l'état « jeton expiré » déjà prévu.

## 4. Ce qui est correctement fondé

- Toutes les versions de la Pile correspondent aux dernières publications (registre npm, proxy Go, index Node, go.dev) et le memlog indique la méthode. C'est conforme à la consigne pour les numéros.
- La Pile est cohérente avec le projet existant (`go.mod` : Go 1.27/go1.27.4, pgx v5.13.0 ; `Dockerfile` : distroless static-debian13 nonroot par digest ; infra : Postgres 18).
- Les pairs se recoupent : plugin-react 6 → `vite ^8` ; Vitest 5 → `vite ^8` et Node `>=26` ; React Router 8 → React `>=19.2.7`, Node `>=22.22` ; Vite 8 → Node `>=22.12`.
- Les technologies écartées (Temporal pour la mémoire, Next.js pour le runtime Node) sont écartées pour des raisons qui tiennent toujours.

## 5. Corrections demandées (par priorité)

1. **AD-13 / Amorce :** ajouter le paquet `web` (`web/embed.go`, `//go:embed all:dist`), la règle « `dist` absent = build Go en échec » et sa parade dans `make check`, `ci.sh` et `Dockerfile`, le repli SPA vers `index.html`, `web/dist` ignoré par git, et un étage Node épinglé par digest.
2. **AD-16 :** distinguer le cookie de transaction OIDC (`Lax`) et le cookie de session. Traiter l'arrivée après le callback. Exiger `email_verified`, `state`, `nonce` et PKCE.
3. **Pile :** trancher TypeScript 6.0.3 + typescript-eslint, ou TypeScript 7.0.2 + un linter sans API TS, et l'écrire. Préciser « React Router, mode données (`createBrowserRouter`), sans `@react-router/dev` ».
4. **AD-12 :** fixer `import _ "time/tzdata"` ou `time.FixedZone`. Ne pas dépendre de `tzdata-legacy` dans l'image.
5. **AD-15 :** verrou de session sur une connexion réservée du pool, clé constante, réponse « synchro en cours ».
6. **AD-9 :** paquet standard `uuid` (Go 1.27), derrière l'interface ; règle de dérivation de l'identifiant d'un sujet issu d'une source.
7. **AD-18 :** `NewGCMWithRandomNonce` + AAD.
8. **Pile / Différé :** dire que PostgreSQL 18 est délibéré (la 19.0 est sortie) ; ajouter l'empreinte de goose aux critères du différé. Pour zoltar-infra : `postgres:18` non épinglé, réseau de sortie du conteneur `sync`, statut OAuth « Production » pour les jetons d'agenda.

## Sources

- Proxy des modules Go (`go list -m -versions`, `go mod download -json`) : golang.org/x/oauth2, github.com/coreos/go-oidc/v3, github.com/pressly/goose/v3, github.com/jackc/pgx/v5 ; https://proxy.golang.org
- Versions de Go : https://go.dev/dl/?mode=json
- Documentation standard Go 1.27.4 (`go doc uuid`, `go doc crypto/cipher.NewGCMWithRandomNonce`) ; embed : https://pkg.go.dev/embed ; time/tzdata : https://pkg.go.dev/time/tzdata
- Registre npm (`npm view`) : react, react-dom, vite, @vitejs/plugin-react, vitest, typescript, react-router, @react-router/dev, typescript-eslint ; https://www.npmjs.com/package/typescript-eslint
- Versions de Node : https://nodejs.org/dist/index.json
- Versions de PostgreSQL : https://www.postgresql.org/versions.json ; tags Docker : https://hub.docker.com/_/postgres
- React Router v8 : https://remix.run/blog/react-router-v8 ; modes : https://github.com/remix-run/react-router/blob/main/docs/start/modes.md ; guide de montée de version : https://app.unpkg.com/react-router@8.5.3/files/docs/upgrading/v7.md
- Google OAuth 2.0, expiration des refresh tokens en statut « Testing » : https://developers.google.com/identity/protocols/oauth2
- SameSite et redirections OAuth : https://bugzilla.mozilla.org/show_bug.cgi?id=1465402 ; https://curity.io/resources/learn/oauth-cookie-best-practices/ ; https://learn.microsoft.com/en-in/entra/identity-platform/howto-handle-samesite-cookie-changes-chrome-browser
- Fonctions de verrou consultatif PostgreSQL : https://www.postgresql.org/docs/18/functions-admin.html#FUNCTIONS-ADVISORY-LOCKS
- Expériences locales : `docker export` de `gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87…` ; binaires de test du fuseau lancés dans `scratch` et dans distroless (scratchpad de session)
