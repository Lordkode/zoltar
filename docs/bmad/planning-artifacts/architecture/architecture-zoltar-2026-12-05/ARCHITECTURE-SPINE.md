---
name: 'Zoltar, brique 1 — le cockpit de la journée'
type: architecture-spine
purpose: build-substrate
altitude: feature
paradigm: 'monolithe modulaire, hexagonal dans chaque module ; event sourcing (CQRS léger) pour les décisions du cockpit'
scope: 'Brique 1 (cockpit de la journée) et la part du noyau qu''elle utilise : connecteurs, synchronisation, stockage, accès, administration, build'
status: final
created: '2026-12-05'
updated: '2026-12-05'
binds: [FR-1, FR-2, FR-3, FR-4, FR-5, FR-6, FR-7, FR-8, FR-9, FR-10, FR-11, FR-12, FR-13, FR-14, FR-15, FR-16, FR-17, FR-18, FR-19, FR-20, FR-21, FR-22, FR-23, FR-24, FR-25, FR-26, NFR-1, NFR-2, NFR-3, NFR-4, NFR-5, NFR-6, NFR-7, NFR-8, NFR-9, NFR-10, NFR-11, NFR-12, SM-1, SM-2, SM-3, SM-4, SM-C1]
sources:
  - docs/bmad/planning-artifacts/prds/prd-zoltar-2026-12-05/prd.md
  - docs/bmad/planning-artifacts/prds/prd-zoltar-2026-12-05/addendum.md
  - docs/bmad/planning-artifacts/briefs/brief-zoltar-2026-12-05/addendum.md
  - docs/adr/0001-go-api-minimale-et-contrat-image.md
  - docs/adr/0002-ci-jenkins.md
  - docs/adr/0003-methode-bmad.md
  - docs/adr/0004-protection-des-branches.md
  - zoltar-infra docs/adr/0002, 0004, 0005, 0006
companions: []
---

# Ossature d'architecture — Zoltar, brique 1

`[ADOPTED]` signifie : décision retenue avec l'utilisateur dans cette ossature. Elle reste à acter par ADR quand elle est structurante (ADR-0003 ; voir « ADR à écrire »).

## Paradigme

**Monolithe modulaire** : un seul binaire Go et une seule image. Le code est découpé en modules : `noyau` (commun à toutes les briques) et `cockpit` (brique 1). Les briques suivantes seront d'autres modules.

**Hexagonal dans chaque module** :
- le **domaine** : du Go pur, sans base, sans HTTP, sans horloge ;
- l'**application** : les commandes et les requêtes ;
- les **adaptateurs** : Postgres, HTTP et connecteurs.

Le noyau définit des ports que les briques implémentent (inversion de dépendance, AD-23).

**Event sourcing avec CQRS léger** pour les décisions de l'utilisateur dans le cockpit. C'est le pari technologique de la brique 1 (Q5). Tout le reste utilise des technologies éprouvées.

```mermaid
graph TD
  web["web/ (SPA React, embarquée)"] -->|"HTTP JSON"| httpapi
  subgraph bin["binaire zoltar-api"]
    cmd["cmd/zoltar-api<br/>serve · healthcheck · migrate · sync · rebuild-projections"]
    httpapi["internal/httpapi<br/>assemble le mux : santé, /api, SPA"]
    subgraph cockpit["module cockpit"]
      cockpitHTTP["adaptateur http<br/>/api/cockpit/..."] --> cockpitApp["application<br/>commandes · requêtes · SyncConsumer"]
      cockpitApp --> cockpitDom["domaine<br/>Day · Topic · Calendar · moteur de plan · TopicState"]
      cockpitApp --> cockpitPG["adaptateur postgres<br/>événements · projections · topic_refs · labels"]
    end
    subgraph noyau["module noyau"]
      noyauAPI["paquet public<br/>types de lecture · SyncConsumer · flags · ItemTopicID"] --> noyauInt["interne<br/>connecteurs · photos · synchro · sessions · admin /api/admin · OAuth"]
    end
    platform["platform<br/>eventstore · postgres · civiltime · crypto · httpx"]
    leaves["config · buildinfo"]
  end
  cmd --> httpapi
  cmd --> leaves
  httpapi --> cockpitHTTP
  httpapi --> noyauAPI
  cockpitApp -->|"seule porte d'entrée"| noyauAPI
  cockpitPG --> platform
  noyauInt --> platform
  platform --> leaves
  cockpitDom -.-x|"interdit"| platform
  noyau -.-x|"interdit"| cockpit
```

## Invariants et règles

### AD-1 — Monolithe modulaire, dépendances à sens unique [ADOPTED]

- **Binds :** all ; NFR-10
- **Prevents :** une brique qui dépend des détails d'une autre ; un noyau qui connaît ses briques.
- **Rule :**
  - Un module est un dossier `internal/<module>/`. Ses détails vivent dans `internal/<module>/internal/`, ce que le compilateur Go interdit d'importer depuis un autre module. Seul le paquet racine `internal/<module>` est public.
  - Dépendances permises :
    - `cockpit` → `noyau` (paquet public) → `platform` → `config`, `buildinfo` ;
    - `internal/httpapi` assemble le mux et importe les paquets publics des modules ;
    - `cmd` est la racine de composition : lui seul enregistre les briques auprès du noyau (AD-23).
  - `noyau` n'importe aucune brique, et `platform` n'importe aucun module.
  - Un test d'architecture vérifie ces règles.

### AD-2 — Chaque module possède ses tables [ADOPTED]

- **Binds :** all ; NFR-10, FR-25
- **Prevents :** une jointure SQL entre modules qui casse au premier changement de schéma ; deux propriétaires pour une même table.
- **Rule :**
  - Un schéma Postgres par module (`noyau`, `cockpit`).
  - Un module ne lit ni n'écrit jamais le schéma d'un autre. Il passe par le paquet public Go de ce module.
  - Les croisements de données entre modules se font en mémoire, dans la couche application.

### AD-3 — Domaine pur, horloge et identifiants injectés [ADOPTED]

- **Binds :** domaines de `noyau` et de `cockpit` ; FR-13, NFR-11
- **Prevents :** un moteur de plan non reproductible ; des tests qui dépendent de l'heure réelle.
- **Rule :**
  - Le domaine n'importe ni `net/http`, ni `pgx`, ni `platform`.
  - Il reçoit l'horloge, les dates civiles (AD-12) et le générateur d'identifiants par interface. `time.Now()`, `uuid.NewV7()` et l'aléa direct y sont interdits.

### AD-4 — Ce qui est en événements, ce qui est en photos [ADOPTED]

- **Binds :** F4, F5, F6, F7 ; FR-8 à FR-11, FR-16 à FR-24 ; SM-3
- **Prevents :** deux stories qui stockent la même donnée, l'une en CRUD, l'autre en événements ; des événements de lecture sans valeur ; des données de clients conservées de façon immuable.
- **Rule :**
  - **En événements (module `cockpit`)**, et seulement là. Tout est exprimé en décisions :

    | Flux | Événements |
    | --- | --- |
    | `day` | `proposal_opened` (porte, par client, les identifiants des sujets en attente : seule source du dénominateur de SM-3), `plan_validated`, `plan_reopened`, `topic_handled`, `topic_found_late`, `unplanned_added`, `day_closed` |
    | `topic` | `manual_topic_created`, `topic_discovered` (sujet Slack, AD-23), `topic_dismissed` |
    | `calendar` | `day_off_declared`, `day_off_withdrawn` |

  - **En photos (module `noyau`)** : l'état synchronisé des sources (AD-10, AD-25) et l'état de lecture de chaque source, en tables classiques.
  - **En tables classiques** :
    - dans le `noyau`, la configuration commune : clients, sources, jetons, sessions, flags, interrupteurs ;
    - dans le `cockpit`, ses réglages (`cockpit.settings` : heures de journée, ordre et paramètres des règles, durée par défaut, date de mise en service) et les textes effaçables d'AD-6.
  - « Clos à la source », « en retard », « reporté » et « en échec » se **calculent à la lecture**. Ils ne sont jamais enregistrés.
  - Une lecture de la base (`GET`) n'écrit jamais d'événement.

### AD-5 — Agrégats et automate de la Journée [ADOPTED]

- **Binds :** F5, F6 ; FR-11, FR-16 à FR-22 ; SM-4, SM-C1
- **Prevents :** une règle vérifiée à deux endroits, ou à aucun ; deux écritures concurrentes qui se perdent ; une journée validée alors que la veille n'est pas close.
- **Rule :**
  - **Trois sortes de flux, chacun avec ce qu'il garantit :**
    - `day`, clé = date civile : il garantit l'automate ci-dessous ;
    - `topic`, clé = identifiant du sujet (AD-9) : un sujet écarté ne revient plus (FR-11), et `topic_discovered` n'est ajouté que si le flux est vide ;
    - `calendar`, un flux unique.
  - **L'automate du flux `day`**, codé une seule fois dans le domaine :

    ```mermaid
    stateDiagram-v2
      [*] --> opened: open (crée proposal_opened)
      opened --> validated: plan_validated
      validated --> reopened: plan_reopened
      reopened --> validated: plan_validated
      [*] --> closed: day_closed (journée jamais ouverte)
      opened --> closed: day_closed
      validated --> closed: day_closed
      reopened --> closed: day_closed
      closed --> [*]
    ```

  - **Les marquages :**
    - `topic_handled` n'est permis qu'à l'état `validated`, et seulement pour un sujet du dernier plan validé ;
    - `topic_found_late` et `unplanned_added` sont permis à tout état non clos. `topic_found_late` accepte n'importe quel sujet connu, ou un libellé (AD-6) ;
    - une revalidation ne peut pas retirer un sujet déjà marqué traité.
  - **La clôture** porte sur le dernier plan validé, s'il existe. Une journée close est figée.
  - **Les règles entre flux**, vérifiées par la commande de l'application et jamais par le front, dans une transaction qui prend un verrou consultatif `day-sequence` :
    - ouvrir ou valider la journée D exige que tout jour travaillé compris entre la date de mise en service et D − 1 soit clos (FR-21) ;
    - déclarer non travaillé un jour dont le flux `day` n'est pas vide est refusé (`day_has_activity`) ;
    - retirer la déclaration d'un jour passé est refusé.
  - **La projection `open_days`** maintient la liste des journées à clôturer.
  - **Concurrence** : chaque ajout vérifie la version attendue du flux. En cas de conflit, la commande échoue et rien n'est écrit.

### AD-6 — Aucun texte effaçable dans un événement [ADOPTED]

- **Binds :** FR-9, FR-18, FR-19, FR-23, Q4 ; NFR-6, R1
- **Prevents :** l'impossibilité d'effacer les données d'un client dans un flux immuable ; deux sources de vérité pour un même titre.
- **Rule :**
  - Un événement ne contient que des identifiants, des dates, des durées, des codes et des nombres. Il ne contient aucun texte, ni venant d'une source, ni saisi par l'utilisateur.
  - **`cockpit.topic_refs`** (référence, titre, `client_id` et lien d'un sujet issu d'une source) :
    - elle est écrite par **une seule fonction**, dans la transaction de tout événement qui cite le sujet ;
    - une ligne est insérée au premier événement, avec le client figé à ce moment-là, puis mise à jour seulement à partir d'une photo réussie ;
    - elle n'est jamais vidée par l'absence du ticket.
  - **`cockpit.labels`** contient les textes saisis : titre d'un sujet manuel, libellé d'un imprévu ou d'un signalement. Chaque texte a un identifiant et un `client_id`, et l'événement ne porte que cet identifiant.
  - Ces deux tables ne sont pas des projections. Elles sont hors de la reconstruction d'AD-7.

### AD-7 — Un seul chemin d'écriture, projections synchrones [ADOPTED]

- **Binds :** module `cockpit` ; FR-10, FR-16, FR-23, FR-24 ; SM-2, SM-3
- **Prevents :** une projection écrite à la main, en dehors des événements ; des écrans qui montrent un état antérieur à l'action ; une mesure impossible à calculer sur le passé.
- **Rule :**
  - Toute écriture du cockpit suit ce chemin : charger le flux, décider dans le domaine, puis ajouter les événements, mettre à jour les projections et écrire `topic_refs` ou `labels` dans **la même transaction** Postgres.
  - Les tables de projection ne sont écrites que par les projecteurs, et à partir des seuls événements : aucune donnée de photo n'y est copiée.
  - `zoltar-api rebuild-projections` reconstruit toutes les projections de zéro, et un test vérifie qu'il retrouve le même état.

### AD-8 — Format et évolution des événements

- **Binds :** `internal/platform/eventstore`, module `cockpit`
- **Prevents :** deux stories qui stockent les événements différemment ; un événement ancien rendu illisible par une évolution.
- **Rule :**
  - Le magasin d'événements est un paquet technique générique, sans domaine, dans `platform`. Les tables d'événements d'un module vivent dans son schéma.
  - Un événement porte : la position globale, le type et l'identifiant du flux, la version dans le flux (unique par flux), le type d'événement, la version de schéma, la charge JSON (clés en `snake_case`) et l'instant.
  - Les types d'événements s'écrivent en `snake_case` ASCII anglais, au participe passé (AD-4).
  - Un type publié ne change jamais. Pour faire évoluer un événement, on crée une nouvelle version de schéma et on convertit l'ancienne à la lecture.

### AD-9 — Identité des sujets

- **Binds :** F2, F4 ; FR-7 à FR-11, FR-17
- **Prevents :** deux identités pour un même ticket ; une référence lisible (`SC-589`) qui entre dans un événement immuable ; un sujet écarté qui revient après la reconnexion d'une source.
- **Rule :**
  - L'identifiant externe est l'identifiant **stable et opaque** fourni par l'outil, jamais une clé lisible :
    - Jira : l'id numérique ;
    - Linear : l'UUID ;
    - Slack : `channel_id` + `ts` ;
    - agendas : l'id de l'occurrence.
    La référence lisible est un champ de la photo.
  - L'identifiant d'un élément synchronisé, et du sujet qui en est issu, est un **UUIDv5**. Il est calculé par la seule fonction `noyau.ItemTopicID(sourceID, externalID)`, avec un espace de noms constant fixé dans le code. Aucune autre représentation du couple ne circule.
  - Une source garde son identifiant tant qu'elle n'est pas supprimée : la reconnecter ne le change pas.
  - Tous les autres identifiants sont des UUIDv7, produits par le paquet standard `uuid` de Go derrière le générateur injecté (AD-3).

### AD-10 — Connecteurs en lecture seule, photos par source

- **Binds :** F1, F2, F3 ; FR-2 à FR-8, FR-25 ; NFR-2, NFR-5, NFR-6, NFR-9
- **Prevents :** une écriture chez un client ; une source en échec dont les tickets passent à tort « clos à la source » ; une photo à moitié écrite.
- **Rule :**
  - Les connecteurs vivent dans le noyau. Il y a une interface par sorte de source (agenda, agenda ICS, tickets, Slack), sans aucune méthode d'écriture. Les droits OAuth demandés sont les plus petits droits en lecture.
  - **Contenu d'une photo :**
    - pour une source de tickets, la photo contient les tickets ouverts qui me sont assignés ;
    - pour un canal Slack, elle contient les messages racine lus depuis la dernière lecture réussie. Un sujet Slack survit hors de la photo par `topic_discovered` (AD-4).
  - **Écriture d'une photo :**
    - une lecture **complète et réussie** remplace la photo de la source et met à jour son état de lecture, dans une seule transaction ;
    - une lecture **en échec ne touche pas la photo**. Elle n'enregistre que le motif : `access_denied`, `token_expired` ou `unreachable`.
  - **Calculs à la lecture :**
    - « clos à la source » se déduit seulement d'un ticket absent d'une photo réussie ;
    - un sujet Slack absent de la photo n'est jamais clos ;
    - une source active sans lecture réussie depuis 4 h du jour travaillé courant est affichée en échec, avec le motif `not_synced`.
  - Les connecteurs utilisent `net/http` et `encoding/json`, sans SDK de fournisseur.

### AD-11 — Contenu des sources non fiable

- **Binds :** all ; NFR-5, R4
- **Prevents :** l'exécution de code ou de règles à partir du texte d'un ticket, d'un message ou d'une invitation.
- **Rule :**
  - Le texte des sources est stocké sans interprétation ni assainissement, dans la liste fermée de champs d'AD-25.
  - Il est affiché **uniquement comme du texte** : `dangerouslySetInnerHTML` est interdit, et un lien n'est rendu que si son schéma est `http` ou `https`.
  - Aucune règle (plan, qualification) ne dépend du texte libre d'une source. Elle ne dépend que des champs structurés : échéance, priorité, assignation, statut, horodatage.
  - Aucun contenu de source ni aucun jeton n'apparaît dans les logs.

### AD-12 — Temps et dates civiles

- **Binds :** all ; FR-3, FR-6, FR-12, FR-21, FR-22 ; NFR-11
- **Prevents :** une journée qui commence à 1 h ; deux constantes de fuseau ; un fuseau qui dépend de l'image.
- **Rule :**
  - Un instant est stocké en `timestamptz` UTC et transporté en RFC 3339.
  - `internal/platform/civiltime` est le seul paquet qui charge un fuseau. Il fixe `Africa/Porto-Novo` (UTC+1, sans heure d'été), importe `time/tzdata` et convertit entre une date civile et un intervalle UTC.
  - Le domaine ne reçoit que des dates civiles déjà calculées. Une date seule circule au format `AAAA-MM-JJ`.

### AD-13 — Une image, un binaire, des sous-commandes [ADOPTED]

- **Binds :** all ; ADR-0001, ADR-0004 de zoltar-infra
- **Prevents :** un deuxième artefact à promouvoir ; un front et une api désynchronisés ; une ancienne image qui démarre un serveur sur une sous-commande qu'elle ne connaît pas.
- **Rule :**
  - `zoltar-api` est le seul binaire. Sans argument, ou avec `serve`, il démarre le serveur. Ses autres sous-commandes : `healthcheck`, `migrate`, `sync`, `rebuild-projections`.
  - Un argument inconnu affiche l'usage et sort avec le code 2. Ce rejet doit être livré **avant** la première image qui introduit `migrate` ou `sync`.
  - La SPA est compilée dans `web/dist` et embarquée par le paquet Go `web` (`//go:embed all:dist`). L'api la sert sur la même origine que `/api`, et tout chemin hors de `/api` et des routes techniques renvoie `index.html`.
  - Une seule image par hash d'arbre, jamais reconstruite pour la prod.

### AD-14 — Migrations hors du démarrage, schémas compatibles [ADOPTED]

- **Binds :** all ; NFR-8 ; ADR-0001, ADR-0004 de zoltar-infra
- **Prevents :** une migration sans sauvegarde préalable ; un rollback d'image bloqué par le schéma ; un `/healthz` qui dépend de la base.
- **Rule :**
  - Seule `zoltar-api migrate` modifie le schéma. Le déploiement (zoltar-infra) enchaîne la sauvegarde, puis `migrate`, puis le démarrage.
  - Les migrations sont des fichiers SQL embarqués par le paquet Go `migrations`, en une séquence unique pour tous les modules.
  - Le binaire embarque la plus petite version de schéma qu'il accepte :
    - **base en dessous** : `serve` démarre quand même, mais `/readyz` répond 503 (`schema_incompatible`) et `/api` aussi, tandis que `/healthz` reste à 200. `sync` et `rebuild-projections` sortent en erreur ;
    - **base plus récente** : elle est acceptée.
  - Une migration est rétrocompatible :
    - *expand* d'abord ;
    - *contract* seulement dans une release postérieure à la première qui n'utilise plus l'objet, ce qui fait deux releases déployées en prod.

### AD-15 — Synchronisation exclusive, déclenchée de l'extérieur [ADOPTED]

- **Binds :** F2 ; FR-3, FR-4, FR-5, FR-22 ; NFR-7
- **Prevents :** deux synchronisations simultanées ; une synchro qui dépasse l'arrêt propre ; un signal de surveillance trompeur.
- **Rule :**
  - **Déclenchement :**
    - la synchro planifiée passe par `zoltar-api sync`, lancée par zoltar-infra dans un conteneur éphémère de la même image ;
    - la synchro à la demande passe par `POST /api/sync`, qui la lance en arrière-plan dans `serve` et répond `202`, ou `409 sync_in_progress`. Le front suit l'état des sources (FR-5).
  - **Verrou :** les deux prennent `pg_try_advisory_lock`, avec une clé constante de `platform`, sur une **connexion réservée** pendant toute la synchro, et le relâchent sur cette même connexion.
  - **Lecture :** les sources sont choisies avec les consommateurs (AD-23). Chaque source est écrite dans sa propre transaction (AD-10).
  - **Arrêt :** sur SIGTERM, la synchro termine ou abandonne la source en cours sans l'écrire, puis rend la main dans le délai d'ADR-0001.
  - **Fin de la synchro planifiée :**
    - si le verrou est pris, elle attend sa libération pendant un délai borné ;
    - elle envoie le signal de surveillance (AD-19) seulement si chaque source nécessaire a été lue depuis moins d'une heure.
  - L'heure de la dernière synchro réussie est exposée par l'api.

### AD-16 — Accès : tailnet, connexion Google, session en base [ADOPTED]

- **Binds :** all ; NFR-1
- **Prevents :** une page ou une API accessible sans authentification ; une prod exposée sur Internet ; une session impossible à révoquer.
- **Rule :**
  - **Réseau :** staging et prod ne sont joignables que par le tailnet (`tailnet-only`). Pour la prod, cela demande une ADR de zoltar-infra.
  - **Connexion :** OpenID Connect avec Google, par un client OAuth dédié à la connexion. Elle n'est acceptée que si `email_verified` est vrai et que l'adresse est celle fixée par une variable requise.
  - **Transaction OIDC** (`state`, `nonce`, PKCE) : en table `noyau.oauth_transactions`, à usage unique, expirant en 10 minutes, et repérée par un cookie `SameSite=Lax`.
  - **Session :**
    - elle est stockée dans `noyau.sessions` : identifiant aléatoire de 256 bits, 12 h glissantes, 7 jours au plus ;
    - le cookie `HttpOnly`, `Secure`, `SameSite=Lax` ne porte que cet identifiant ;
    - la déconnexion supprime la ligne.
  - **Routes :** toutes exigent la session, sauf `/healthz`, `/readyz`, `/version` et le parcours de connexion. Toute écriture exige en plus l'en-tête `X-Zoltar-Request: 1` (anti-CSRF).
  - **Webhooks :** il n'y a aucune route `/webhooks`. Ce préfixe répond 404.

### AD-17 — Interrupteurs, flags et réglages [ADOPTED]

- **Binds :** F9 ; FR-12, FR-13, FR-15, FR-25, FR-26 ; ADR-0003
- **Prevents :** un flag seulement visuel ; un flag basculé par redéploiement ; une brique éteinte qui reste lue ; une configuration de brique dans le noyau.
- **Rule :**
  - **L'interrupteur d'une brique** est dans le noyau. Quand il est éteint :
    - les routes `/api/<brique>/...` répondent `503 module_disabled`, et la SPA masque les écrans de la brique ;
    - les lectures faites pour la brique sont sautées (AD-23) ;
    - `/api/admin`, la session et `/api/sync` restent disponibles.
  - **Un flag** est une constante déclarée dans le paquet public du module qui le possède :
    - la migration qui l'introduit crée sa ligne, désactivée, et un flag absent de la base compte comme désactivé ;
    - l'api est l'autorité : chaque route, commande ou lecture de source derrière un flag le vérifie côté serveur (`404 feature_disabled`), et la SPA lit `GET /api/flags` seulement pour sa navigation ;
    - retirer le flag du code retire sa ligne dans une migration *contract* ;
    - flags et interrupteurs sont lus avec un cache de 5 secondes au plus ;
    - le smoke test vérifie qu'un flag déclaré est désactivé sur une base neuve et que sa route est refusée.
  - **Les réglages d'une brique** vivent dans son schéma (`cockpit.settings`) et s'éditent par ses routes (`/api/cockpit/settings`).

### AD-18 — Secrets et variables requises

- **Binds :** all ; NFR-6 ; ADR-0001
- **Prevents :** un jeton en clair au repos ; une variable avec une valeur de repli ; une sous-commande qui exige des variables dont elle n'a pas besoin ; une clé qui sert à deux usages.
- **Rule :**
  - **Les jetons d'accès** aux sources sont chiffrés en AES-256-GCM (`cipher.NewGCMWithRandomNonce`), avec l'identifiant de la source en données associées. Une clé sert à un seul usage : celle des jetons ne fait rien d'autre.
  - **Les variables** suivent le contrat d'ADR-0001 (`ZOLTAR_*`, requises, sans défaut, fail-fast), avec une fonction de chargement par sous-commande, comme `config.PortFrom` pour `healthcheck` :
    - la clé de chiffrement ;
    - l'adresse autorisée ;
    - le client OAuth de connexion ;
    - un client OAuth par fournisseur de source, requis à partir de la release qui livre son connecteur ;
    - l'URL publique ;
    - l'URL du signal de surveillance.
  - **Côté infra**, l'adresse autorisée et les secrets OAuth vont dans `secrets.sops.env`, jamais dans un `config.env` commité.
  - Ce contrat étendu est acté par une ADR qui amende ADR-0001.

### AD-19 — Aucune sortie, sauf un signal sans contenu

- **Binds :** all ; NFR-3, NFR-4, NFR-5
- **Prevents :** un canal de sortie qui compléterait la « lethal trifecta » ; une exception qui ferait jurisprudence.
- **Rule :**
  - Zoltar n'envoie rien vers l'extérieur et n'appelle aucune API en écriture.
  - **Seule exception :** `zoltar-api sync` envoie à l'URL du service de surveillance une requête sans corps ni paramètre portant une donnée. Cette exception amende NFR-4 : elle est actée par l'ADR qui amende ADR-0001, et NFR-4 est mise à jour dans le PRD.
  - Aucun LLM dans la brique 1.

### AD-20 — Moteur de plan déterministe

- **Binds :** F5 ; FR-12 à FR-16 ; SM-1, SM-C1
- **Prevents :** deux implémentations des règles ; une proposition non reproductible ; un plan validé modifié par la synchro ou par un changement de réglages.
- **Rule :**
  - **La proposition de plan** est une fonction pure du domaine `cockpit`. En entrée : les calls, les sujets en attente (AD-24), les réglages et la date civile. En sortie : des plages avec leur raison. Elle n'est jamais stockée.
  - **La raison** est un code de règle et des paramètres (`{"rule": "overdue", "days": 2}`). Sa phrase française est rendue à un seul endroit du front.
  - **L'ouverture** passe par la commande idempotente `POST /api/cockpit/days/{date}/open`. Seule la première ouverture émet `proposal_opened`.
  - **`plan_validated`** porte toutes les plages :
    - les calls, avec leur identifiant, leur début et leur fin ;
    - les sujets, avec leur identifiant, leur début, leur fin, leur durée, l'indicateur « durée réduite », le code et les paramètres de leur raison.
    Un plan validé ne se recalcule jamais avec les réglages courants.
  - **Les changements qui touchent un plan validé** (FR-16) se calculent à la lecture. Seules une réouverture et une nouvelle validation modifient le plan.
  - **Un test de référence** (FR-13) fige le résultat sur un jeu de données d'exemple.

### AD-21 — API en commandes

- **Binds :** adaptateurs `http`, `web/` ; NFR-12
- **Prevents :** une API CRUD qui contournerait le chemin d'écriture d'AD-7 ; des formats d'erreur multiples ; un écran qui attend une source externe.
- **Rule :**
  - L'API JSON est sous `/api`, avec un préfixe par propriétaire : `/api/cockpit/...`, `/api/admin/...`, `/api/sync`, `/api/flags`. Les clés JSON sont en `snake_case`.
  - Les écritures sont des commandes nommées d'après l'intention, en `POST` : par exemple `POST /api/cockpit/days/{date}/validate`. Elles ne sont jamais des `PUT` ou des `PATCH` sur une ressource.
  - Les lectures servent les projections et les photos en base. Elles n'appellent jamais une source externe.
  - Il n'y a qu'un format d'erreur : `{"error": {"code": "...", "message": "..."}}`, avec un `code` stable et un message en français.

### AD-22 — Administration servie par le noyau

- **Binds :** F1, F9 ; FR-1, FR-2, FR-25, FR-26 ; NFR-9
- **Prevents :** un interrupteur qui verrouille l'écran qui le rallume ; deux flux OAuth ; un jeton qui sort du noyau ; deux rafraîchissements concurrents d'un même jeton.
- **Rule :**
  - L'administration est servie par un adaptateur HTTP du noyau, sous `/api/admin`, et par un écran `admin` de la SPA distinct des écrans des briques. Elle couvre les clients, les sources, la connexion OAuth des sources, les interrupteurs et les flags.
  - **Le flux OAuth d'une source appartient entièrement au noyau** : lancement, `state` et PKCE, retour, échange du code, chiffrement, stockage et rafraîchissement. Il est servi sous `/api/admin/sources/{id}/oauth/...`, et un jeton ne sort jamais du noyau.
  - Le rafraîchissement d'un jeton se fait sous un verrou consultatif par source, et le nouveau jeton est écrit avant toute utilisation.
  - Les jours non travaillés et les réglages du cockpit restent des routes du cockpit. Ils sont indisponibles quand la brique est éteinte.
  - Chaque environnement a sa base, donc sa configuration. En staging, seuls des comptes de test sont connectés.

### AD-23 — Ports du noyau implémentés par les briques [ADOPTED]

- **Binds :** F2 ; FR-3, FR-4, FR-8, FR-22, FR-25 ; NFR-10
- **Prevents :** un noyau qui lit le calendrier du cockpit ; une source lue pour une brique éteinte ; un sujet Slack qui disparaît avant d'avoir été vu.
- **Rule :**
  - Le paquet public du noyau déclare l'interface `SyncConsumer`, avec cinq méthodes :
    - `Name()` ;
    - `Enabled(ctx)` ;
    - `NeededSources(ctx)` : les flags qui portent sur une source y sont appliqués ;
    - `WantsScheduledSync(ctx, date civile)` ;
    - `AfterSync(ctx, résultat)`.
  - Chaque brique l'implémente, et `cmd` enregistre les implémentations au démarrage.
  - La synchro planifiée lit une source seulement si un consommateur activé la demande **et** accepte la date. La synchro à la demande ignore la date.
  - Le cockpit répond pour la date à partir de son flux `calendar` (du lundi au vendredi, hors jours déclarés).
  - Dans `AfterSync`, le cockpit ajoute un `topic_discovered` pour chaque message Slack nouveau, dans sa propre transaction et selon le chemin d'AD-7.

### AD-24 — Un seul calcul de l'état d'un sujet

- **Binds :** F4, F5, F6 ; FR-7, FR-10, FR-12, FR-16, FR-17
- **Prevents :** deux définitions de « en attente » ou de « prochain jour travaillé » ; deux compteurs différents pour un même client.
- **Rule :**
  - L'état d'un sujet (en attente, planifié, traité, reporté, écarté, clos à la source, source en échec) est calculé par **une seule fonction pure du domaine**, `TopicState`. Ses entrées :
    - l'élément de photo, s'il existe ;
    - le flux `topic` ;
    - la projection `topic_history`, construite à partir des seuls événements ;
    - la date civile du jour.
  - « Prochain jour travaillé à venir » se calcule toujours à partir du jour courant.
  - Un sujet d'un plan validé dont la journée n'est pas close est « planifié », et pas « en attente ».
  - La proposition, la vue par client, le bilan, les signalements et le journal appellent tous cette fonction.

### AD-25 — Contrat de lecture du noyau

- **Binds :** F3, F4 ; FR-6, FR-7, FR-8, FR-13, FR-15 ; NFR-6
- **Prevents :** deux connecteurs qui exposent des formes ou des unités incomparables ; une photo qui stocke plus que le nécessaire.
- **Rule :**
  - Le paquet public du noyau expose des types de valeur (en temps UTC). Leurs champs forment la liste fermée de ce qui est stocké :
    - **`Call`** : `ID`, `SourceID`, `ClientID`, `Start`, `End`, `AllDay` et `Date` (s'il dure toute la journée), `Title`, `Attendees`, `JoinURL`, `MyResponse` ;
    - **`Ticket`** : `ID`, `SourceID`, `ClientID`, `Ref`, `Title`, `Status`, `Due` (date civile), `Priority` (`urgent`, `high`, `medium`, `low` ou `none`, normalisée par le connecteur), `EstimateMinutes`, `URL` ;
    - **`SlackMessage`** : `ID`, `SourceID`, `ClientID`, `Author`, `PostedAt`, `Excerpt` (280 caractères au plus, tronqué par le connecteur), `URL` ;
    - **`SourceStatus`** : `SourceID`, `LastSuccess`, `Failure`.
  - Une estimation en points n'est pas une durée : `EstimateMinutes` reste vide, et la durée par défaut s'applique.
  - Les lectures prennent un intervalle UTC ou une liste de clients et renvoient tout, sans pagination.
  - Le filtrage métier (calls refusés, conflits, qualification) est fait par le cockpit. Le connecteur ne filtre que selon les droits et l'assignation.

### AD-26 — Clients, contexte perso, retrait et effacement

- **Binds :** F1 ; FR-1, FR-9, FR-13, FR-19, FR-23, FR-24, Q4
- **Prevents :** deux représentations du contexte perso ; un journal qui perd le nom d'un client retiré ; un effacement confondu avec un retrait.
- **Rule :**
  - Le contexte perso est une ligne de `noyau.clients` avec `kind = personal`. Elle est créée par migration, unique, ni retirable ni effaçable. Un `client_id` n'est jamais nul.
  - **Retirer** un client (FR-1) le marque `retired_at`, ce qui est réversible : sa synchro s'arrête et ses sujets sortent des candidats, mais son nom, ses `topic_refs`, ses `labels` et son journal restent. L'API du noyau expose aussi les clients retirés.
  - **Effacer** un client est une commande distincte et irréversible, dont la politique dépend de Q4. Elle supprime ses photos, ses sources, ses jetons, ses `topic_refs` et ses `labels`, et remplace son nom par un libellé neutre. Les événements restent.

### AD-27 — Build et CI

- **Binds :** all ; ADR-0001, ADR-0002 ; CLAUDE.md (outils épinglés, `make check`)
- **Prevents :** un `go build`, `vet` ou lint qui échoue faute de `web/dist` ; un front jamais testé en CI ; des tests Postgres qui ne tournent nulle part.
- **Rule :**
  - **Le Dockerfile** a une étape `node:26.14.0-…@sha256:…`, qui lance `npm ci` puis `npm run build` dans `web/`. Son `web/dist` est copié dans l'étape golang avant `go build`.
  - **Un `web/dist/index.html` de remplacement est commité**, pour que `go vet`, les tests et le lint compilent sans front construit. `web/node_modules` et le reste de `web/dist` sont ignorés par git et par `.dockerignore`.
  - **`scripts/ci.sh web`** lance, dans l'image Node lue dans le Dockerfile : `tsc --noEmit`, ESLint, Vitest, puis `vite build`. Il s'ajoute à un stage Jenkins et à `make check`.
  - **`scripts/ci.sh db-tests`** crée un réseau Docker, démarre `postgres:18@sha256:…`, puis lance `go test -tags integration ./...`. Il s'ajoute aussi à `make check`.
  - Un test d'intégration échoue si les variables `PG*` manquent : jamais de `t.Skip` silencieux.

## Conventions de cohérence

| Sujet | Convention |
| --- | --- |
| Langue | Identifiants en anglais (Go, TypeScript, SQL, types d'événements, routes, clés JSON), comme le code existant. Docs, commentaires, messages d'erreur et commits en français. |
| Glossaire | Journée = `Day` ; Sujet = `Topic` ; Sujet manuel = `ManualTopic` ; Plage = `Slot` ; Proposition de plan = `PlanProposal` ; Plan du jour = `DayPlan` ; Raison = `Reason` ; Bilan = `Review` ; Clôture = `Close` ; Traité = `Handled` ; Reporté = `CarriedOver` ; Écarté = `Dismissed` ; Découvert en retard = `FoundLate` ; Imprévu = `Unplanned` ; Journal = `Journal` ; Client = `Client` ; Contexte perso = `Personal` ; Source = `Source` ; Call = `Call` ; Jour non travaillé = `DayOff`. |
| Noms | Schémas Postgres = noms de modules ; tables et clés JSON en `snake_case` ; routes au pluriel pour les collections. |
| Identifiants et temps | UUIDv7, ou UUIDv5 pour les éléments synchronisés (AD-9) ; dates `AAAA-MM-JJ`, instants RFC 3339 UTC (AD-12). |
| Erreurs Go | Erreurs enveloppées avec `%w` ; erreurs du domaine typées, traduites en `code` d'API par l'adaptateur HTTP. |
| Logs | `log/slog` en JSON ; jamais de contenu de source ni de jeton (AD-11). |
| Dépendances | Bibliothèque standard d'abord ; aucun SDK de fournisseur ; toute nouvelle dépendance est justifiée dans la story qui l'introduit. |
| Tests | Le domaine est testé sans base. Les adaptateurs sont testés contre un vrai Postgres (`-tags integration`). Des tests vérifient la reconstruction des projections (AD-7), le sens des imports (AD-1) et le plan de référence (AD-20). |
| Frontend | React Router en mode données (`createBrowserRouter`), sans `@react-router/dev` ; un seul module client d'API (`fetch`, qui ajoute l'en-tête d'AD-16) ; aucune bibliothèque d'état global tant que le besoin n'existe pas. |

## Pile technique

| Nom | Version |
| --- | --- |
| Go (toolchain, paquet standard `uuid`) | 1.27.4 |
| pgx | v5.13.0 |
| PostgreSQL (version 18 gardée délibérément, 19.0 sortie le 2026-11-19) | 18 |
| golang.org/x/oauth2 | v0.38.0 |
| github.com/coreos/go-oidc/v3 | v3.22.0 |
| Node.js (build du front uniquement) | 26.14.0 LTS |
| TypeScript | 6.0.3 |
| React et react-dom | 19.3.1 |
| React Router | 8.5.3 |
| Vite | 8.4.1 |
| @vitejs/plugin-react | 6.3.1 |
| Vitest | 5.1.2 |
| ESLint | 10.16.0 |
| typescript-eslint | 8.74.0 |
| Image d'exécution | distroless static-debian13 nonroot, épinglée par digest |

## Amorce de structure

```text
cmd/zoltar-api/            # racine de composition ; serve, healthcheck, migrate, sync, rebuild-projections
internal/
  config/ buildinfo/       # existants ; feuilles
  httpapi/                 # existant ; assemble le mux : santé, /api, SPA
  platform/                # technique, sans domaine : eventstore, postgres, civiltime, crypto, httpx
  noyau/                   # paquet public : types de lecture, SyncConsumer, ItemTopicID, flags
    internal/              # connecteurs (google, microsoft, ics, jira, linear, slack), photos, synchro,
                           # sessions, OAuth, adaptateur http /api/admin
  cockpit/                 # paquet public : SyncConsumer du cockpit, flags, routes
    internal/
      domain/              # Day, Topic, Calendar, moteur de plan, TopicState (Go pur)
      app/                 # commandes et requêtes
      postgres/            # événements, projecteurs, topic_refs, labels, settings
      http/                # adaptateur /api/cockpit
migrations/                # paquet Go ; SQL embarqué, séquence unique
web/                       # paquet Go (embed all:dist) + projet Vite/React ; écrans cockpit et admin
```

```mermaid
graph LR
  subgraph tailnet["tailnet (Tailscale)"]
    pc["PC de l'utilisateur"]
  end
  subgraph vps["VPS unique"]
    traefik["Traefik<br/>tailnet-only"]
    subgraph env["zoltar-staging / zoltar-prod"]
      api["zoltar-api serve"]
      jobs["zoltar-api migrate / sync<br/>(éphémères, lancés par l'infra)"]
      pg[("Postgres 18<br/>schémas noyau, cockpit")]
    end
  end
  pc --> traefik --> api
  api --> pg
  jobs --> pg
  jobs -->|"lecture seule"| sources["Google · Microsoft 365 · ICS · Jira · Linear · Slack"]
  api -->|"lecture seule (synchro à la demande)"| sources
  api -->|"OIDC"| google["Google (connexion)"]
  jobs -->|"signal sans contenu"| surv["service de surveillance (hors VPS)"]
  pg -.->|"sauvegarde quotidienne et avant migrate (infra)"| backup["stockage hors VPS"]
```

```mermaid
sequenceDiagram
  participant W as web
  participant H as http (cockpit)
  participant A as app (cockpit)
  participant N as noyau (paquet public)
  participant D as domaine
  participant P as Postgres
  W->>H: POST /api/cockpit/days/2026-12-08/validate
  H->>A: commande ValidatePlan
  A->>P: verrou day-sequence ; journées antérieures closes ?
  A->>P: lire le flux day/2026-12-08
  A->>N: calls et éléments du jour
  A->>D: décider (automate, TopicState, réglages)
  D-->>A: événement plan_validated
  A->>P: une transaction : ajout (version attendue) + projections + topic_refs
  H-->>W: 200, plan du jour
```

## Correspondance entre fonctionnalités et architecture

| Fonctionnalité | Où elle vit | Régie par |
| --- | --- | --- |
| F1 Clients et sources | `noyau` (admin, OAuth) | AD-22, AD-26, AD-10 |
| F2 Synchronisation | `noyau` (synchro), `zoltar-api sync`, `SyncConsumer` | AD-15, AD-23, AD-10 |
| F3 Calls du jour | photos `noyau`, lues par `cockpit` | AD-25, AD-12, AD-11 |
| F4 Sujets en attente | photos `noyau` + flux `topic` + `TopicState` | AD-4, AD-9, AD-24 |
| F5 Proposition de plan | domaine `cockpit` | AD-3, AD-20, AD-24 |
| F6 Bilan du soir | flux `day` | AD-5, AD-6, AD-7 |
| F7 Journal | projections `cockpit` + `topic_refs` + `labels` | AD-6, AD-7, AD-26 |
| F9 Interrupteur et flags | `noyau` + paquets publics des modules | AD-17, AD-22 |
| NFR-1 Accès | `noyau` (sessions, OIDC) | AD-16 |
| NFR-2, 4, 5 Lecture seule, aucune sortie, contenu non fiable | connecteurs, `web/` | AD-10, AD-11, AD-19 |
| NFR-6 Minimisation | photos, textes effaçables, chiffrement | AD-6, AD-18, AD-25 |
| NFR-8 Restauration | `migrate` + zoltar-infra | AD-14, Différé |
| NFR-12 Affichage < 2 s | lectures en base seulement | AD-21 |
| SM-1, SM-3, SM-C1 | `proposal_opened`, `plan_validated` | AD-4, AD-20 |
| SM-2, SM-4 | `topic_found_late`, `day_closed` | AD-5 |

## ADR à écrire

| ADR | Objet |
| --- | --- |
| zoltar, à numéroter | Contrat d'exécution étendu : sous-commandes et rejet des inconnues, variables par sous-commande, `migrate` au déploiement, plage de schémas, signal de surveillance et exception à NFR-4. Amende ADR-0001. |
| zoltar, à numéroter | Build du front embarqué : étape Node, paquet `web`, `ci.sh web`, `db-tests`. Amende ADR-0001 et ADR-0002 ; mise à jour du `CLAUDE.md`. |
| zoltar ADR-0005 (écrite) | Event sourcing pour la brique 1 (Q5) : périmètre, agrégats, projections synchrones. Une seconde ADR conclura le pari (SM-5). |
| zoltar-infra | Prod en `tailnet-only` et retrait du routeur `hooks.staging`. |
| zoltar-infra | Service de tâches (`migrate`, `sync`), réseau de sortie, étape `migrate` dans `deploy.yml`, sauvegarde. |

## Différé

| Sujet | Pourquoi ça peut attendre | Quand y revenir |
| --- | --- | --- |
| Projections asynchrones | Le mode synchrone suffit à ce volume (AD-7). | Chantier de labo, une fois le cycle plan et bilan utilisé au quotidien. |
| Événements de changement émis par le noyau | Une seule brique consomme les photos. | Quand la brique 3 consommera les mêmes données. |
| Crypto-shredding | AD-6 couvre l'effacement. | Piste de labo ultérieure. |
| Instantanés d'agrégats | Les flux restent courts. | Si la relecture d'un flux dépasse quelques millisecondes. |
| Outil de migration (exécuteur maison ou goose) | Sans effet sur AD-14. | Première story qui crée une table. |
| Bibliothèques du front au-delà de React Router | Un seul module client d'API. | Quand un besoin d'état partagé apparaît. |
| Écrans et parcours détaillés | Aucun document UX ; l'ossature ne fixe que l'API. | `bmad-ux` ou les stories de l'étape 2. |
| Rôles Postgres par module (`migrate` propriétaire, `serve` et `sync` restreints) | AD-2 est vérifiée par le code et les tests. | Durcissement, après l'étape 2. |
| Service de tâches dans zoltar-infra : `zoltar-jobs`, même image et digest, sans label Traefik, `healthcheck` désactivé, limite mémoire propre, `GOMEMLIMIT`, réseau de sortie dédié | Relève de zoltar-infra. | Avant la première story `migrate` ou `sync` déployée. |
| Étape `migrate` dans `deploy.yml` (après la sauvegarde, avant `up` ; un échec arrête le déploiement) | Relève de zoltar-infra. | Avant la première story qui crée une table. |
| Sauvegarde quotidienne hors VPS, restauration testée chaque mois, signal de fin de sauvegarde | Relève de zoltar-infra (NFR-8). | Avant la tranche fine en prod. |
| Prod en `tailnet-only`, retrait de `hooks.staging` | Relève d'une ADR de zoltar-infra. | Avant la tranche fine en prod. |
| Déclencheur de la synchro et rattrapage (par exemple un timer systemd `Persistent=true`) | Relève de zoltar-infra. | Avant la tranche fine en prod. |
| Sonde externe et outil de surveillance (service hébergé ou Uptime Kuma) | Relève de zoltar-infra. | Avant l'étape 2. |
| Épinglage par digest de `postgres:18` dans zoltar-infra | Relève de zoltar-infra. | Prochaine modification de la stack. |
| App OAuth Google des sources en statut « In production » (en « Testing », les jetons de rafraîchissement expirent en 7 jours) | Configuration dans la console Google. | Avant de connecter l'agenda perso en prod. |
| Rotation de la clé de chiffrement | Un seul utilisateur, une seule clé. | Première rotation nécessaire. |
| ADR de conclusion du pari (SM-5) | Elle conclut un usage réel. | Après un mois d'usage du cycle plan et bilan. |
| Q1 Slack, Q2 équilibre et retard, Q3 durée par défaut, Q4 rétention et politique d'effacement | Questions de produit portées par le PRD. | Selon les échéances fixées dans le PRD. |
| Messagerie (NATS), OpenTelemetry, exécution durable (Temporal) | Un seul pari par brique (R2). | Briques suivantes. |
