# Revue par grille — ossature d'architecture, brique 1

- **Document revu** : `ARCHITECTURE-SPINE.md` (draft, 2026-12-05)
- **Contexte lu** : PRD `prd-zoltar-2026-12-05/prd.md`, `.memlog.md`, ADR-0001, code existant (`cmd/zoltar-api/main.go`, `internal/config`, `internal/httpapi`, `go.mod`, `Dockerfile`)
- **Date** : 2026-12-05

## Verdict d'ensemble

**Correct, proche de solide.** Les grandes frontières sont bien fixées : modules et sens des imports, propriété des tables, frontière entre événements, photos et tables classiques, agrégats, chemin d'écriture unique, temps, accès et sortie unique. Les règles sont presque toutes vérifiables. Il reste une poignée de points de divergence non fixés, situés là où deux stories se rencontrent : l'identité dérivée des sujets, la sémantique d'écrasement des photos, le nommage JSON, la configuration du cockpit, la chaîne de build du front. Il y a aussi deux contradictions avec le code ou les ADR existants : la vérification du schéma au démarrage, et la clé `erreur` en français. Les corriger ne demande pas de refonte.

| # | Critère | Verdict |
| --- | --- | --- |
| 1 | Fixe les vrais points de divergence, sans oubli | correct |
| 2 | Rules applicables qui empêchent la divergence annoncée | correct |
| 3 | Rien dans Différé ne permet de diverger | correct |
| 4 | Technologies actuelles, versions dans la Pile | correct |
| 5 | Ratifie le code existant | correct |
| 6 | Couvre F1–F9 et les NFR | correct |
| 7 | Toutes les dimensions de l'altitude décidées, différées ou ouvertes (dont l'enveloppe opérationnelle) | faible |
| 8 | Concision, pas de gabarit, mermaid valide | solide |

---

## 1. Points de divergence — correct

L'ossature fixe les divergences les plus coûteuses : la frontière entre modules (AD-1, AD-2), ce qui est stocké en événements (AD-4), les agrégats et la concurrence (AD-5), le chemin d'écriture (AD-7), le format des événements (AD-8), le temps (AD-12) et l'API (AD-21). Plusieurs points de rencontre entre stories restent ouverts.

| Gravité | Problème | Localisation | Correctif |
| --- | --- | --- | --- |
| **Haute** | L'identifiant d'un sujet synchronisé « dérive » du couple (source, identifiant externe), sans dire comment. La story du connecteur Jira, celle de l'écartement et celle du bilan peuvent chacune choisir une dérivation (concaténation, hash, UUIDv5) et produire des flux `topic/…` incompatibles. On ne sait pas non plus si « source » désigne la ligne de configuration (un UUID qui change si la source est recréée) ou le produit et l'instance externes. | AD-9 | Fixer la dérivation, par exemple « UUIDv5, espace de noms constant `X`, nom = `<source_id>:<external_id>` ». Dire ce qu'est `source_id` et ce qui arrive aux identités quand une source est supprimée puis recréée. |
| **Haute** | Les photos sont « écrasées à chaque synchronisation », mais deux cas ne sont pas décidés. (a) Une lecture en échec écrase-t-elle la photo ? Si elle la vide, tous les tickets passent « clos à la source » (calculé à la lecture, AD-4). (b) Slack est incrémental (FR-8 : messages « nouveaux depuis la dernière synchronisation »). Une photo écrasée perd les messages des synchros précédentes. | AD-4, AD-10 | Écrire la règle : « une lecture en échec ne touche pas la photo, seul l'état de lecture change ». Pour Slack, préciser la fenêtre de lecture (par exemple les messages racines des N derniers jours, relus entièrement) ou un mode cumulatif propre à cette sorte de source. |
| **Moyenne** | La casse des champs JSON n'est fixée ni pour la charge des événements ni pour l'API (`camelCase` ou `snake_case`). Les événements étant immuables (AD-8), un mauvais choix reste pour toujours. | AD-8, AD-21, Conventions | Ajouter une ligne aux Conventions : « champs JSON (API et charge d'événement) en `camelCase` » (ou `snake_case`), et rien d'autre. |
| **Moyenne** | La configuration propre au cockpit n'a pas de propriétaire : heures de début et de fin de journée (FR-12), durée par défaut (FR-15), ordre et paramètres des règles (FR-13). AD-17 ne liste que la configuration du noyau. AD-20 prend les « règles configurées » en entrée, mais on ne sait pas d'où elles viennent ni si un changement est historisé (reproductibilité). | AD-17, AD-20 | Décider qu'elle vit dans le schéma `cockpit`, en table classique ou en événements, et qu'une proposition se calcule avec la configuration courante. |
| **Moyenne** | On ne sait pas où vivent les sessions ni avec quelle clé. Session côté serveur en base (dans quel schéma ? `platform` n'en a pas, AD-2) ou cookie signé (clé à ajouter aux variables d'AD-18) ? | AD-16, AD-18, `platform/session` | Trancher. Si les sessions sont en base, attribuer un schéma (`noyau`). Si elles sont dans un cookie signé, ajouter la clé de signature à la liste d'AD-18. |
| **Moyenne** | Les identifiants des applications OAuth des sources (Microsoft, Slack, Atlassian, Linear) : variables d'environnement ou base ? AD-17 met « la connexion OAuth des sources » en base, AD-18 ne liste que le client Google de connexion. Chaque story de connecteur peut trancher autrement. | AD-17, AD-18 | Une phrase : « identifiants des applications OAuth en variables requises `ZOLTAR_OAUTH_<FOURNISSEUR>_*` » ou « en base, chiffrés comme les jetons ». |
| **Moyenne** | Le point d'assemblage HTTP n'est pas fixé. Le paquet `internal/httpapi` existant, les routes du cockpit, la SPA embarquée et l'ordre des middlewares (session, interrupteur, flags, anti-CSRF) n'ont pas de place décidée. La première story sur une route et celle sur l'authentification vont se marcher dessus. | AD-13, AD-16, AD-21, Amorce | Dire qui possède le `ServeMux` racine (par exemple `httpapi`, qui monte `cockpit.Routes()` sous `/api`) et dans quel ordre s'appliquent les middlewares. |
| **Basse** | On ne sait pas comment le noyau apprend qu'« un module actif a besoin » d'une source sans dépendre du cockpit (AD-1 l'interdit). | AD-10 | Décider le mécanisme, par exemple : chaque module s'enregistre auprès de l'API publique du noyau au démarrage, avec les sortes de source qu'il consomme et sa fonction « actif ? ». |
| **Basse** | Le nom de l'en-tête anti-CSRF n'est pas fixé. | AD-16 | Le nommer, par exemple `X-Zoltar-Request: 1`. |
| **Basse** | La modélisation du contexte perso n'est pas décidée : client spécial ou entité à part ? FR-13 l'exclut de la règle d'équilibre. | AD-17, Glossaire | « Le contexte perso est une ligne `clients` avec `kind = personal` », ou l'inverse. |

## 2. Règles applicables — correct

La plupart des règles sont vérifiables par un test ou par une relecture : test d'architecture sur les imports, interdiction de `time.Now()`, transaction unique, `dangerouslySetInnerHTML` interdit, format d'erreur. Quelques Prevents ne sont pas couverts par leur Rule.

| Gravité | Problème | Localisation | Correctif |
| --- | --- | --- | --- |
| **Haute** | Prevents annonce « une migration sans sauvegarde préalable », mais la Rule ne dit que « seule `migrate` modifie le schéma ». La séquence sauvegarde → `migrate` → démarrage, actée dans le memlog, n'apparaît nulle part dans la Rule. | AD-14 | Ajouter à la Rule : « le déploiement (zoltar-infra) enchaîne sauvegarde → `zoltar-api migrate` → `serve` ; `migrate` ne s'exécute pas sans sauvegarde réussie (contrat avec l'infra) ». |
| **Moyenne** | AD-7 exige une « commande dédiée » de reconstruction des projections, mais AD-13 fige la liste des sous-commandes (`serve`, `healthcheck`, `migrate`, `sync`) sans elle. | AD-7 et AD-13 | Ajouter `rebuild-projections` (ou `replay`) à AD-13, ou préciser que la reconstruction est une fonction appelée par `migrate`. |
| **Moyenne** | FR-21 (bloquer la proposition tant qu'une journée antérieure n'est pas clôturée) est un invariant entre flux `day`. Aucun agrégat ne le porte et aucune règle ne dit où il est vérifié. L'interface et la couche application peuvent le vérifier chacune à leur manière, ou pas du tout. | AD-5 | Ajouter : « la commande d'ouverture et de validation d'une Journée vérifie, dans l'application, qu'aucun jour travaillé antérieur n'est non clôturé ; l'interface ne fait qu'afficher ». |
| **Moyenne** | `cockpit.topic_refs` est une table classique écrite hors des événements. On ne sait pas qui l'écrit ni à quel moment (synchro, validation, clôture). La reconstruction du journal (AD-7) en dépend. | AD-6, AD-7 | Fixer : « `topic_refs` est écrite dans la même transaction que l'événement qui introduit le sujet dans un plan, un bilan ou une création manuelle, avec un upsert idempotent ». |
| **Basse** | Ce que signifient « `cockpit` → `noyau` → `platform` » est ambigu : `cockpit` peut-il importer `platform` directement ? Le diagramme le montre (`cockpitPG --> platform`). La place de `config`, `buildinfo` et `httpapi` dans le test d'imports n'est pas dite. | AD-1 | Énumérer les arêtes permises, y compris `cockpit/internal/postgres` → `platform` et les paquets existants. |
| **Basse** | Le fuseau doit être « fixé dans un seul paquet du domaine ». Le noyau (fenêtre de 5 h, calls du jour) et le cockpit en ont besoin tous les deux, mais AD-3 interdit au domaine d'importer `platform`, et le noyau ne peut pas importer le cockpit. | AD-12, AD-3 | Créer un petit paquet pur partagé (par exemple `internal/platform/civil`, explicitement autorisé aux domaines), ou exempter ce paquet dans AD-3. |
| **Basse** | Le verrou consultatif est nommé, mais ni sa clé ni sa portée (session ou transaction) ne sont fixées. Avec `pgxpool`, un verrou de session pris sur une connexion du pool est un piège classique. | AD-15 | « `pg_try_advisory_lock(<constante>)` sur une connexion dédiée, tenue pendant toute la synchro ». |

## 3. Différé — correct

La plupart des sujets différés n'ouvrent pas de divergence : projections asynchrones, événements du noyau, crypto-shredding, instantanés, autres paris. Les sujets renvoyés à zoltar-infra ont chacun une échéance. Deux réserves :

| Gravité | Problème | Localisation | Correctif |
| --- | --- | --- | --- |
| **Moyenne** | « Outil de migration : sans effet sur les invariants d'AD-14 ». C'est faux pour la vérification de version du schéma (AD-14), qui dépend de la table de versions de l'outil, et pour le nommage des fichiers SQL de la « séquence unique ». Une story antérieure qui écrit la vérification de version peut diverger de l'outil choisi ensuite. | Différé, AD-14 | Soit choisir l'outil maintenant (goose v3.30.2 est déjà vérifié dans le memlog), soit fixer le format des fichiers (`NNNN_description.sql`) et le nom de la table de versions, indépendamment de l'outil. |
| **Basse** | « Q4 rétention » est différé. Pourtant l'écrasement des photos tranche déjà de fait la rétention des données disparues des sources : elles sont effacées tout de suite. | Différé, AD-4 | Le dire explicitement pour que Q4 ne porte plus que sur `topic_refs` et le journal d'un client retiré. |

## 4. Technologies et versions — correct

Les versions sont récentes et cohérentes avec `go.mod` (Go 1.27.4, pgx v5.13.0), le Dockerfile (distroless static-debian13) et le memlog, vérifié le jour même.

| Gravité | Problème | Localisation | Correctif |
| --- | --- | --- | --- |
| **Moyenne** | « Node.js 26 LTS » n'est pas une version exacte. CLAUDE.md exige des outils de CI épinglés (version exacte ou digest). Le memlog donne v26.14.0. | Pile | Écrire `26.14.0`, et préciser que l'image Node de build est épinglée par digest. |
| **Moyenne** | La bibliothèque UUIDv7 n'est pas nommée (paquet de la bibliothèque standard s'il existe dans Go 1.27, `google/uuid`, `gofrs/uuid` ?). Chaque story qui génère un identifiant peut en tirer une différente. | Pile, AD-9 | Nommer la bibliothèque et sa version, en suivant la règle « bibliothèque standard d'abord ». |
| **Basse** | Les outils de qualité du front (lint et format TS) ne sont pas listés, alors que la CI devra les exécuter. | Pile | Les ajouter, ou les différer explicitement. |

## 5. Ratification du code existant — correct

Ce que l'ossature ratifie bien : un seul binaire, la sous-commande `healthcheck`, `serve` par défaut (déjà le comportement de `main.go`), `log/slog` JSON, pgx, le fail-fast d'`internal/config`, la distroless, l'image par hash d'arbre. Deux contradictions et une imprécision :

| Gravité | Problème | Localisation | Correctif |
| --- | --- | --- | --- |
| **Haute** | « `serve` et `sync` vérifient la version du schéma au démarrage et refusent de tourner ». Cela contredit le choix codé dans `main.go` (« une base indisponible n'empêche pas le démarrage, elle fait échouer `/readyz` ») et l'esprit d'ADR-0001 (`/healthz` sans base). Une base lente au boot ferait boucler le conteneur. | AD-14 / `cmd/zoltar-api/main.go` | Pour `serve` : démarrer, signaler le schéma inattendu par `/readyz` en 503 et refuser les routes `/api`. `/healthz` reste indépendant de la base. Pour `sync` : sortir en erreur. Sinon, amender explicitement ADR-0001. |
| **Moyenne** | La clé d'erreur `{"erreur": …}` est en français, alors que la convention veut des identifiants en anglais « comme le code existant » (`status`, `database`, `env`, `tree`). | AD-21, Conventions | `{"error": {"code": "...", "message": "..."}}`. Le `message` reste en français. |
| **Basse** | Selon AD-18 et les Conventions, toutes les variables sont en `ZOLTAR_*`, alors que le contrat existant inclut les variables libpq `PG*` (ADR-0001, `internal/config`). On ne sait pas non plus quelles variables chaque sous-commande exige (`migrate` et `sync` n'ont pas besoin de `ZOLTAR_API_PORT`, `serve` n'a pas besoin de l'URL du signal). | AD-18, Conventions | Mentionner l'exception `PG*` et dresser un tableau « sous-commande → variables requises ». |

## 6. Couverture du PRD — correct

La table de correspondance couvre F1 à F7 et F9, ainsi que les NFR principales. Lacunes :

| Gravité | Problème | Localisation | Correctif |
| --- | --- | --- | --- |
| **Moyenne** | FR-4, la synchro à la demande dans `serve`, entre en tension avec le `WriteTimeout` de 15 s du serveur (`main.go`) et la latence de six API externes. Rien ne dit si la commande est synchrone ou asynchrone (202, puis état exposé). | AD-15, AD-21 | Décider : `POST /api/sync` renvoie 202, la synchro tourne dans un goroutine sous le verrou, l'état se lit via l'heure de la dernière synchro. |
| **Basse** | FR-21, NFR-3, NFR-7, NFR-9, NFR-11 et NFR-12 sont dans `binds` mais absents de la table de correspondance. NFR-12 (2 s) n'est porté par aucune règle. | Correspondance | Ajouter les lignes ; pour NFR-12, une phrase suffit : « lectures servies par projections et photos, sans appel aux sources ». |
| **Basse** | Le memlog décide que le noyau expose aussi l'heure de la dernière **sauvegarde** réussie (surveillance C). L'ossature n'expose que celle de la dernière synchro. | AD-15 | Ajouter la dernière sauvegarde (écrite par l'infra ou lue depuis le signal), ou acter l'abandon. |
| **Basse** | La table de correspondance ne mentionne pas F8. | Correspondance | Une ligne « F8 : hors brique 1 ». |

## 7. Dimensions de l'altitude et enveloppe opérationnelle — faible

Ce qui est décidé ou différé de façon propre : déploiement (un VPS, staging et prod, une image promue), accès (tailnet et OIDC), migrations, déclenchement de la synchro, sauvegarde, sonde externe et prod en tailnet-only. Ces trois derniers sont renvoyés à zoltar-infra avec une échéance. La partie **build et CI de ce repo**, qui appartient bien à cette altitude, n'est ni décidée ni différée, et l'observabilité reste mince.

| Gravité | Problème | Localisation | Correctif |
| --- | --- | --- | --- |
| **Haute** | La chaîne de build change, mais rien n'en est décidé. `embed` de `web/dist` impose que le front soit construit avant `go build`, `go vet` et `go test`. Sans règle, `make check` casse sur un poste propre. Le Dockerfile a besoin d'un étage Node épinglé. `scripts/ci.sh` doit gagner des étapes pour le front (build, Vitest, lint). Le smoke test doit vérifier la SPA. | AD-13, absent | Ajouter une AD « Build » : étage Node épinglé dans le Dockerfile, étapes du front dans `scripts/ci.sh` (pas dans le Jenkinsfile), stratégie pour `web/dist` absent (fichier sentinelle versionné ou build tag), cibles `make` mises à jour. |
| **Moyenne** | Les tests contre un vrai Postgres (Conventions) ne disent pas comment Postgres est fourni en CI et en local : conteneur éphémère lancé par `scripts/ci.sh`, version 18 épinglée par digest, base de test isolée. | Conventions (Tests) | Le décider ou le différer explicitement avec une échéance (« première story Postgres »). |
| **Moyenne** | Le contrat de `zoltar-api sync` avec l'infra est incomplet : codes de sortie (0 si une source est en échec ?), signal envoyé seulement en cas de succès total ou partiel, comportement sur SIGTERM, et HEALTHCHECK de l'image qui s'exécutera dans le conteneur éphémère sans serveur HTTP (à désactiver côté infra avec `--no-healthcheck`). | AD-15 | Un paragraphe « contrat `sync`/`migrate` avec zoltar-infra » : codes de sortie, condition du signal, arrêt sur SIGTERM, healthcheck désactivé. |
| **Moyenne** | Le développement local n'est pas décidé. Avec une SPA servie par Vite en dev, l'origine diffère : il faut un proxy Vite vers l'api pour garder le cookie `SameSite=Strict` et l'en-tête anti-CSRF. OIDC demande une URL de rappel locale, et `ZOLTAR_ENV=local` est déjà un environnement connu. | absent | Décider : proxy Vite `/api` → api locale, client OAuth de dev, comptes de test (NFR-9 s'applique aussi en local). |
| **Basse** | Pour l'observabilité, seuls les logs `slog` sont décidés. Rien n'est dit sur le journal des requêtes, un identifiant de corrélation, le niveau de log par environnement ou des métriques minimales (durée de synchro par source). OpenTelemetry est différé, ce qui est cohérent avec R2. | Conventions, Différé | Fixer au moins le journal d'accès HTTP (méthode, route, statut, durée, sans corps) et un log de fin de synchro par source. Différer le reste explicitement. |

## 8. Concision et forme — solide

Le document se limite à des décisions. Les justifications sont rangées dans le memlog, et les seules « raisons » restantes sont dans la colonne attendue du Différé. Aucun commentaire de gabarit ne subsiste. Les trois diagrammes mermaid ont une syntaxe valide après relecture (`-.-x`, sous-graphes ciblés par une arête, cylindre `[( )]`, `sequenceDiagram`), mais aucun outil de rendu n'était disponible pour le confirmer.

| Gravité | Problème | Localisation | Correctif |
| --- | --- | --- | --- |
| **Basse** | La marque `[ADOPTED]` est présente sur certaines AD et absente d'autres (AD-8 à AD-12, AD-18 à AD-21). Le sens de l'absence n'est pas expliqué : proposée ? à confirmer ? | En-têtes des AD | Marquer toutes les AD, ou expliquer l'absence de marque en une ligne. |
| **Basse** | Le memlog note que la table de traduction du glossaire est « à confirmer par l'utilisateur », alors que l'ossature la présente comme acquise. | Conventions | Confirmer, ou marquer la ligne comme à confirmer. |

---

## Correctifs prioritaires avant les epics

1. AD-9 : fixer la dérivation exacte de l'identifiant d'un sujet synchronisé.
2. AD-4 et AD-10 : une lecture en échec ne touche pas la photo ; fixer la fenêtre de lecture de Slack.
3. AD-14 : réconcilier la vérification du schéma avec `/readyz` et le code existant, et mettre la séquence sauvegarde → `migrate` dans la Rule.
4. Nouvelle AD « Build et CI » : front avant `go build`, étage Node épinglé, étapes dans `scripts/ci.sh`, Postgres de test.
5. Conventions : casse des champs JSON ; `error` au lieu de `erreur`.
6. Propriétaires de la configuration du cockpit, du stockage des sessions et des identifiants des applications OAuth.
