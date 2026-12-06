# Epic 1 Context: Accès et administration

<!-- Compiled from planning artifacts. Edit freely. Regenerate with compile-epic-context if planning docs change. -->

## Goal

Poser le socle d'exécution et d'accès de la brique 1 (le cockpit de la journée) sur l'api Go existante. À la fin de l'epic, l'utilisateur unique se connecte avec Google et personne d'autre ne le peut. Il déclare et retire ses clients sans toucher au code, allume et éteint la brique cockpit, et bascule des flags de livraison sans redéployer. Côté exploitation, le binaire a des sous-commandes explicites (ADR-0006), les migrations ont lieu hors du démarrage, l'API est fermée par défaut et le découpage en modules est vérifié par test. Les stories 1.1 à 1.5 sont livrées ; il reste la 1.6, qui crée le module `cockpit` et le pilotage (interrupteur et flags) dont tous les epics suivants dépendent.

## Stories

- Story 1.1 : Sous-commandes explicites et contrat d'exécution étendu (livrée)
- Story 1.2 : Migrations de schéma hors du démarrage (livrée)
- Story 1.3 : Modules et API fermée par défaut (livrée)
- Story 1.4 : Se connecter avec Google (livrée)
- Story 1.5 : Déclarer et retirer des clients (livrée)
- Story 1.6 : Interrupteur de module et flags de livraison

## Requirements & Constraints

- **Interrupteur de module** : un interrupteur permanent qui éteint toute la brique, sans redéploiement. Éteinte, elle est inaccessible et aucune source n'est lue pour son compte. La rallumer ne demande que de rebasculer l'interrupteur.
- **Flag de livraison** : un interrupteur temporaire qui cache en prod une fonctionnalité inachevée, rendue visible sans redéploiement. Seul l'utilisateur le bascule. Il est testé de bout en bout (désactivé en prod, activable en staging), puis retiré du code quand la fonctionnalité est stable.
- **Accès** : moi seul. Toute route `/api` exige une session ; les écritures exigent aussi l'en-tête anti-CSRF. Seuls `/healthz`, `/readyz`, `/version` et le parcours de connexion sont publics ; `/webhooks...` répond 404.
- **Clients** : noms en base uniquement, jamais dans le repo ; retrait réversible ; le contexte perso est immuable.
- **Aucune sortie vers l'extérieur**, sauf le signal de surveillance sans contenu de `sync` (ADR-0006) ; toute autre sortie exige une nouvelle ADR. Staging : comptes de test uniquement.
- **Contrat d'image avec zoltar-infra** : variables requises sans repli, `/healthz` sans base, HEALTHCHECK, arrêt propre sur SIGTERM, image `tree-<hash>` jamais reconstruite pour la prod.
- **Qualité** : `make check` passe avant chaque commit (dont `db-tests` et smoke test) ; PR vers `develop` avec le statut Jenkins exigé ; outils et images épinglés ; bibliothèque standard d'abord, toute dépendance justifiée dans sa story.

## Technical Decisions

- **Modules (monolithe modulaire)** : `internal/noyau` et `internal/cockpit`, détails sous `internal/<module>/internal/`. Sens unique des dépendances : cockpit → noyau public → platform → config, buildinfo. `cmd` est la racine de composition qui enregistre les briques ; `httpapi` assemble le mux. Le test d'architecture doit couvrir le nouveau module `cockpit`.
- **Base** : un schéma Postgres par module (`noyau`, `cockpit`), jamais de lecture ni d'écriture du schéma d'un autre module. Seule `migrate` modifie le schéma, en séquence unique et en expand/contract ; sous la version de schéma minimale embarquée, `/readyz` et `/api` répondent 503 `schema_incompatible`.
- **Domaine** : Go pur, horloge et générateur d'identifiants injectés (`time.Now()` interdit dans le domaine) ; il se teste sans base, les adaptateurs contre un vrai Postgres (`//go:build integration`, jamais de `t.Skip` silencieux).
- **API** : JSON sous `/api`, un préfixe par propriétaire (`/api/admin`, `/api/cockpit`, `/api/sync`, `/api/flags`), clés en `snake_case`, écritures en `POST` nommés d'après l'intention (pas de PUT ni PATCH), erreur unique `{"error":{"code","message"}}` traduite par `platform/httpx` seul, message en français.
- **Interrupteur de brique** :
  - stocké dans une table du noyau (l'administration et les interrupteurs sont dans le noyau, pas dans la brique) ; la ligne `cockpit` est créée allumée par la migration ;
  - basculé par `POST /api/admin/modules/{module}/disable|enable` ;
  - brique éteinte : `/api/cockpit/...` répond 503 `module_disabled`, tandis que `/api/admin`, la session et `/api/sync` restent disponibles (l'écran qui rallume ne doit jamais être verrouillé) ;
  - les lectures de sources faites pour la brique seront sautées via `SyncConsumer.Enabled(ctx)` (port du noyau implémenté par chaque brique, enregistré par `cmd`) : le port arrive avec la synchro de l'epic 2.
- **Flags** :
  - un flag est une constante du paquet public du module qui le possède (le noyau pour les flags de source, ex. `source_google_calendar` en 2.1) ;
  - la migration qui l'introduit crée sa ligne désactivée ; un flag absent de la base compte comme désactivé ; le retirer du code retire sa ligne par une migration *contract* ;
  - l'api fait autorité : chaque route, commande ou lecture de source derrière un flag le vérifie côté serveur (404 `feature_disabled`) ;
  - `GET /api/admin/flags` liste, `POST /api/admin/flags/{name}/enable|disable` bascule ; `GET /api/flags` ne sert qu'à la navigation du front ;
  - flags de source appliqués dans `NeededSources` du `SyncConsumer` (epic 2) ;
  - le smoke test vérifie, pour chaque flag déclaré, qu'il est désactivé sur une base neuve et que sa route est refusée. Les documents de planification ne nomment aucun flag propre à la 1.6 : le premier flag réel est `source_google_calendar` (2.1).
- **Cache** : interrupteurs et flags sont lus avec un cache de 5 s au plus ; tout basculement prend effet en 5 s au plus.
- **Réglages de la brique** : hors noyau, dans `cockpit.settings` via `/api/cockpit/settings` (epic 4, pas cette story).
- **Codes d'erreur de l'epic** : `unauthenticated` (401), `csrf_header_missing` (403), `schema_incompatible` (503), `personal_context_immutable` (409), `module_disabled` (503), `feature_disabled` (404).
- **Pile** : Go 1.27.4, pgx v5.13.0, PostgreSQL 18.

## Cross-Story Dependencies

- **Dans l'epic** : 1.6 s'appuie sur les migrations et `db-tests` (1.2), la structure des modules, la chaîne `/api` (schéma → session → anti-CSRF) et `httpx` (1.3), la session réelle (1.4) et l'administration sous `/api/admin` (1.5). Elle crée le module `cockpit`, son paquet public et son enregistrement par `cmd`.
- **Epics suivants** : l'epic 2 branche `SyncConsumer` (`Enabled`, `NeededSources`) sur l'interrupteur et les flags, et pose le flag `source_google_calendar` ; les epics 7 à 9 ajoutent un flag par connecteur. La tranche fine passe en prod derrière un flag. L'écran d'administration (6.3) consomme l'API de 1.5, 1.6 et 2.1 ; la SPA masquera les écrans d'une brique éteinte.
- **Prérequis zoltar-infra** (humain, hors repo) : aucun nouveau pour 1.6 ; ceux de 1.2 (service `zoltar-jobs`, étape `migrate` au déploiement) et 1.4 (secrets de connexion, URL publique) restent requis pour déployer.
