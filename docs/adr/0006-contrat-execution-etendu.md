# ADR-0006 — Contrat d'exécution étendu : sous-commandes, variables, migrations et signal

- Statut : accepté, amende l'ADR-0001
- Date : 2026-12-05
- Source : [ossature d'architecture de la brique 1](../bmad/planning-artifacts/architecture/architecture-zoltar-2026-12-05/ARCHITECTURE-SPINE.md) (AD-13, AD-14, AD-15, AD-18, AD-19), qui propose ; cette ADR acte (ADR-0003)

## Contexte

L'ADR-0001 fixe le contrat entre l'image `zoltar-api` et `zoltar-infra` : un jeu unique de variables requises, `/healthz` sans base, un `HEALTHCHECK` par `zoltar-api healthcheck`, l'arrêt propre sur SIGTERM. Le binaire n'a alors qu'un usage, servir l'api.

La brique 1 lui en ajoute d'autres :
- appliquer les migrations du schéma, avec une sauvegarde prise juste avant (NFR-8) ;
- synchroniser les sources la nuit, dans un conteneur éphémère lancé par l'infra (AD-15) ;
- reconstruire les projections de l'event sourcing (ADR-0005).

Trois problèmes en découlent :
- **une ancienne image ne rejette rien** : avant la story 1.1, tout argument autre que `healthcheck` démarre le serveur. Si l'infra lance `zoltar-api migrate` sur une image qui ne connaît pas encore `migrate`, un serveur démarre en silence au lieu d'échouer ;
- **un jeu unique de variables ne convient plus** : `healthcheck` n'a besoin que du port, `migrate` que de la base, et `serve` va exiger des secrets (client OAuth, clé de chiffrement) que les autres usages n'ont pas à connaître ;
- **NFR-4 interdit tout envoi vers l'extérieur**, alors que la synchro planifiée doit prévenir un service de surveillance qu'elle a réussi (AD-19).

## Options étudiées

### A. Une image, un binaire, des sous-commandes explicites (retenue)
Le même binaire sert tous les usages, choisis par une sous-commande. Chaque sous-commande lit ses propres variables. Les migrations sont une sous-commande lancée par le déploiement.
- Un seul artefact par hash d'arbre, promu tel quel de staging en prod (ADR-0001, ADR-0004 de zoltar-infra).
- Chaque usage n'exige que ce dont il a besoin.
- Le déploiement contrôle l'ordre : sauvegarde, puis migration, puis démarrage.
- Le coût : un aiguillage à maintenir, et un rejet des sous-commandes inconnues qui doit précéder toute image qui en introduit une.

### B. Une image par usage
Une image pour l'api, une pour les tâches (migrations, synchro).
- Les images sont plus petites et chacune a un rôle clair.
- Mais il faut promouvoir deux artefacts par release et garantir qu'ils viennent du même arbre. C'est ce que l'ADR-0001 cherche à éviter.

### C. Migration au démarrage du serveur
`serve` applique les migrations en attente avant d'écouter.
- Aucun changement côté infra.
- Mais rien ne garantit qu'une sauvegarde précède la migration (NFR-8). Une migration longue retarde le `HEALTHCHECK`, et un rollback d'image peut tomber sur un schéma qu'il ne connaît pas.

### D. Un seul jeu de variables pour toutes les sous-commandes
Toutes les variables restent requises partout, comme dans l'ADR-0001.
- Un seul chargement, plus simple à lire.
- Mais `healthcheck` et `migrate` exigeraient des secrets inutiles (clé de chiffrement, clients OAuth). Ces secrets se retrouveraient dans des conteneurs qui n'en ont pas besoin, et un secret manquant ferait échouer le `HEALTHCHECK`.

## Décision

**Option A.** Elle décrit le contrat cible : chaque partie est mise en œuvre par la story qui s'en sert, et une variable n'entre dans le code qu'avec cette story.

### Sous-commandes
- `zoltar-api` est le seul binaire de l'image. Ses sous-commandes sont :
  - `serve`, par défaut (sans argument) : démarre le serveur ;
  - `healthcheck` : interroge `/healthz` en local, code 0 si sain, 1 sinon ;
  - `migrate` : applique les migrations du schéma (story 1.2) ;
  - `sync` : synchronise les sources (AD-15) ;
  - `rebuild-projections` : reconstruit les projections de zéro (ADR-0005).
- `help`, `-h` et `--help` affichent l'usage sur la sortie standard, code 0.
- Toute autre sous-commande, ou un argument en trop, affiche l'usage sur la sortie d'erreur et sort avec le **code 2**. Le rejet a lieu avant toute lecture de configuration, toute connexion et tout log.
- Chaque sous-commande s'arrête proprement sur SIGTERM dans le délai de l'ADR-0001 ; le détail est fixé par la story de chaque sous-commande.
- Ce rejet est livré (story 1.1) **avant** toute image qui contient `migrate` ou `sync`. Ainsi, une image trop ancienne lancée avec une sous-commande récente échoue au lieu de démarrer un serveur.

### Variables par sous-commande
Elles suivent la règle de l'ADR-0001 : `ZOLTAR_*` et `PG*`, requises, sans valeur de repli, en fail-fast. Chaque sous-commande a sa propre fonction de chargement, sur le modèle de `config.PortFrom` :

| Sous-commande | Variables requises |
| --- | --- |
| `healthcheck` | `ZOLTAR_API_PORT` |
| `migrate`, `rebuild-projections` | `PG*` |
| `serve` | le socle de l'ADR-0001 (`ZOLTAR_ENV`, `ZOLTAR_API_PORT`, `PG*`), plus `ZOLTAR_PUBLIC_URL`, `ZOLTAR_ALLOWED_EMAIL`, `ZOLTAR_LOGIN_OAUTH_CLIENT_ID`, `ZOLTAR_LOGIN_OAUTH_CLIENT_SECRET`, `ZOLTAR_TOKEN_KEY`, puis `ZOLTAR_<FOURNISSEUR>_OAUTH_CLIENT_ID` et `ZOLTAR_<FOURNISSEUR>_OAUTH_CLIENT_SECRET` à partir de la release qui livre le connecteur |
| `sync` | `ZOLTAR_ENV`, `PG*`, la clé et les clients OAuth des sources, `ZOLTAR_MONITOR_URL` |

État de la mise en œuvre (à tenir à jour par chaque story qui introduit une variable) :
- `healthcheck` (`ZOLTAR_API_PORT`) : story 1.1 ; `migrate` (`PG*`) : story 1.2.
- `serve` lit, depuis la story 1.4, les quatre variables de la connexion Google, chacune par sa fonction `config.…From` ; toutes les manquantes sont citées d'un coup, sans jamais en citer la valeur :
  - `ZOLTAR_PUBLIC_URL` : URL par laquelle le navigateur joint l'api, absolue, en `https` (`http` admis seulement sur `localhost` et `127.0.0.1`), sans chemin, requête ni fragment. L'URI de retour OIDC est `${ZOLTAR_PUBLIC_URL}/auth/callback` et doit être déclarée dans la console Google du client de connexion ;
  - `ZOLTAR_ALLOWED_EMAIL` : la seule adresse admise (comparée sans tenir compte de la casse, `email_verified` exigé) ;
  - `ZOLTAR_LOGIN_OAUTH_CLIENT_ID` et `ZOLTAR_LOGIN_OAUTH_CLIENT_SECRET` : client OAuth **dédié à la connexion**, distinct des clients des sources.
- `ZOLTAR_TOKEN_KEY` et les clients des sources arrivent avec l'epic 2 ; `sync` et `ZOLTAR_MONITOR_URL` avec leur story.

Côté infra, les secrets (adresse autorisée, clients OAuth, clé de chiffrement, URL de surveillance `ZOLTAR_MONITOR_URL`, qui porte souvent un jeton) vont dans `secrets.sops.env`, jamais dans un `config.env` commité.

### Migrations au déploiement
- Seule `zoltar-api migrate` modifie le schéma ; `serve` ne migre jamais.
- Sur une base plus récente que le binaire (cas normal après un rollback d'image), `migrate` n'applique rien, journalise un avertissement et sort avec le code 0 : le déploiement de N-1 passe sans intervention (story 1.2).
- Le déploiement (zoltar-infra) enchaîne la sauvegarde, puis `migrate`, puis le démarrage.
- Le binaire embarque la plus petite version de schéma qu'il accepte :
  - **base trop ancienne** : `serve` démarre, mais `/readyz` et `/api` répondent 503 (`schema_incompatible`), tandis que `/healthz` reste à 200. `sync` et `rebuild-projections` sortent en erreur ;
  - **base plus récente** : acceptée.
- Les migrations suivent le schéma *expand/contract* : on ajoute d'abord, on ne retire un objet que dans une release postérieure à la première qui ne l'utilise plus. Une image précédente reste ainsi utilisable après une migration.
- Un rollback d'image n'est garanti que vers la release précédente : une migration *contract* retire un objet dès la première release postérieure à celle qui a cessé de l'utiliser.

### Signal de surveillance, exception à NFR-4
- À la fin d'une synchro planifiée, `sync` envoie à `ZOLTAR_MONITOR_URL` une requête **sans corps ni paramètre portant une donnée**.
- Il ne l'envoie que si toutes les sources nécessaires ont été lues depuis moins d'une heure : l'absence de signal est l'alerte.
- C'est l'**unique exception** à NFR-4, mise à jour dans le [PRD](../bmad/planning-artifacts/prds/prd-zoltar-2026-12-05/prd.md) pour renvoyer ici. Toute autre sortie demande une nouvelle ADR.

## Conséquences

- (+) Un seul artefact par arbre, toujours promu sans rebuild.
- (+) Une image trop ancienne échoue bruyamment (code 2) au lieu de démarrer un serveur à la place d'une migration ou d'une synchro.
- (+) Chaque conteneur ne reçoit que les secrets dont il a besoin ; le `HEALTHCHECK` ne dépend que du port.
- (+) La sauvegarde précède toujours la migration, et un rollback d'image reste possible tant que les migrations sont rétrocompatibles.
- (−) zoltar-infra doit évoluer avant la story 1.2 : un service de tâches de la même image, et une étape `migrate` entre la sauvegarde et `up`. Le `HEALTHCHECK` de l'image s'exécute aussi dans les conteneurs de tâches : ce service le désactive (`healthcheck: disable: true`).
- (−) Une image construite avant la story 1.1 démarre encore un serveur sur `migrate` ou `sync`. zoltar-infra ne doit lancer `migrate` ou `sync` qu'avec une image égale ou postérieure au premier arbre qui contient la story 1.1 ; le risque est accepté pour les images plus anciennes, par exemple un rollback en dessous de cet arbre.
- (−) La discipline *expand/contract* étale un changement de schéma destructif sur deux releases en prod.
- (−) Une exception à NFR-4 existe désormais. Elle est réduite à un signal sans contenu, mais c'est un canal de sortie à surveiller dans chaque revue de `sync`.
- (−) Le tableau des variables devra être tenu à jour à chaque story qui en introduit une.
