# Epic 2 Context: Mon agenda perso synchronisé

<!-- Compiled from planning artifacts. Edit freely. Regenerate with compile-epic-context if planning docs change. -->

## Goal

Livrer la tranche fine de la brique 1 : l'utilisateur rattache son agenda Google perso au contexte perso et autorise Zoltar à le lire. L'agenda est synchronisé chaque jour travaillé avant 5 h (heure de Cotonou) et à la demande. Par l'API, l'utilisateur voit l'état de chaque source et ses calls du jour, et la synchro saute les jours déclarés non travaillés. En prod, le connecteur reste derrière le flag `source_google_calendar`. L'epic pose les fondations que réutiliseront les sources des clients (epics 7 à 9) : sources et OAuth dans le noyau, chiffrement des jetons, photos, synchro exclusive, port `SyncConsumer`. Il ouvre aussi le pari de l'event sourcing avec `platform/eventstore` et le flux `calendar`. Comme l'agenda est perso, le risque d'accès aux sources des clients (R1) ne bloque pas cet epic.

## Stories

- Story 2.1 : Connecter mon agenda Google
- Story 2.2 : Connecteur Google et photo des calls
- Story 2.3 : Synchroniser mon agenda à la demande
- Story 2.4 : Déclarer des jours non travaillés
- Story 2.5 : Synchronisation planifiée avant 5 h
- Story 2.6 : Voir l'état de mes sources
- Story 2.7 : Voir mes calls du jour

## Requirements & Constraints

- **Sources** : une source est rattachée à un client ou au contexte perso, et plusieurs sources d'une même sorte sont possibles. Tout ce qui est lu d'une source porte son client. Une source se désactive et se réactive sans perdre son jeton. La reconnecter garde son identifiant.
- **Fraîcheur** : chaque jour travaillé, à 5 h, chaque source a été lue depuis moins d'une heure ou est marquée en échec. La synchro à la demande rafraîchit les calls sans jamais modifier un plan du jour.
- **Échec visible** : chaque source expose sa dernière lecture réussie et, en cas d'échec, son motif. Un indicateur global permet au futur front d'afficher l'avertissement en haut de l'écran.
- **Calls** : ordre chronologique, heure de Cotonou ; événements refusés exclus ; chevauchements signalés ; événements « toute la journée » à part et hors conflits ; un call qui passe minuit apparaît dans chaque journée touchée.
- **Jours non travaillés** : ces jours-là, pas de synchro planifiée, pas de proposition, pas de clôture demandée.
- **Lecture seule, aucune sortie** : seul le scope `calendar.readonly` est demandé, sans aucune méthode d'écriture. La seule sortie admise est le signal de surveillance sans corps de `sync`.
- **Contenu non fiable** : titres et participants sont stockés et renvoyés tels quels, sans interprétation. Un lien n'est renvoyé que si son schéma est `http` ou `https`. Aucun contenu de source ni jeton n'apparaît dans les logs ou les réponses.
- **Minimisation** : on ne stocke que les champs du type `Call`, et les jetons sont chiffrés au repos.
- **Performance** : une lecture de l'API ne lit que la base, jamais une source externe, et répond en moins de 2 s.
- **Staging** : comptes de test uniquement. Avant de connecter l'agenda perso en prod, l'app OAuth des sources doit passer « In production », car en « Testing » les jetons de rafraîchissement expirent en 7 jours. L'action est à consigner dans la story.

## Technical Decisions

- **Sources et OAuth dans le noyau** :
  - table `noyau.sources` (UUIDv7) ;
  - administration sous `/api/admin/sources`, flux OAuth sous `/api/admin/sources/{id}/oauth/...` (`state` et PKCE, usage unique, 10 min, lié à la session) ;
  - sauf le retour, à l'URI fixe `/api/admin/sources/oauth/callback` : Google n'accepte que des URI de retour déclarées à l'avance, l'id de la source vient de la transaction ;
  - client OAuth des sources distinct de celui de la connexion ;
  - un jeton ne sort jamais du noyau ; son rafraîchissement se fait sous un verrou consultatif par source, et le nouveau jeton est écrit avant usage.
- **Chiffrement** :
  - AES-256-GCM via `cipher.NewGCMWithRandomNonce`, avec l'id de source en AAD (un déchiffrement avec un autre id doit échouer) ;
  - clé `ZOLTAR_TOKEN_KEY` (32 octets), à usage unique ;
  - code dans `platform/crypto`.
- **Variables requises sans repli** :
  - `serve` exige la clé et le client OAuth Google des sources ;
  - `sync` ne charge que `PG*`, la clé, les clients OAuth des sources et `ZOLTAR_MONITOR_URL`, qui est un secret jamais journalisé.
- **Flag** :
  - `source_google_calendar` est une constante du paquet public du noyau, créée désactivée par migration ;
  - désactivé, l'OAuth répond 404 `feature_disabled` et la source n'est pas lue (appliqué dans `NeededSources`) ;
  - le smoke test vérifie le flag.
- **Connecteur** :
  - interface par sorte, `net/http` et `encoding/json` seulement, sans SDK ;
  - lit aujourd'hui et demain en intervalles UTC, toutes pages comprises ;
  - testé contre un faux serveur HTTP.
- **Photos** :
  - une lecture complète et réussie remplace la photo et `LastSuccess` dans une seule transaction ;
  - un échec ne touche pas la photo et n'enregistre que le motif `access_denied`, `token_expired` ou `unreachable` ;
  - `not_synced` (aucune lecture réussie depuis 4 h du jour travaillé courant) est calculé à la lecture, jamais stocké.
- **Contrat de lecture** :
  - `Call` : `ID`, `SourceID`, `ClientID`, `Start`, `End`, `AllDay`, `Date`, `Title`, `Attendees`, `JoinURL`, `MyResponse` ;
  - `SourceStatus` : `SourceID`, `LastSuccess`, `Failure` ;
  - l'id d'un élément vaut `noyau.ItemTopicID(sourceID, externalID)` (UUIDv5, espace de noms constant), calculé sur l'id d'occurrence ;
  - pas de pagination ; le filtrage métier (refus, conflits) est fait par le cockpit.
- **Temps** : `platform/civiltime` est le seul paquet qui charge un fuseau (`Africa/Porto-Novo` avec `time/tzdata`). Instants en `timestamptz` UTC, RFC 3339 ; dates `AAAA-MM-JJ`.
- **Synchro** :
  - un seul code pour `POST /api/sync` (202 en arrière-plan dans `serve`, ou 409 `sync_in_progress`) et pour `zoltar-api sync` ;
  - `pg_try_advisory_lock` (clé constante de `platform`) sur une connexion réservée, pris et relâché sur cette même connexion ;
  - une transaction par source ;
  - SIGTERM : abandon de la source en cours sans l'écrire, sortie dans le délai d'ADR-0001 ;
  - `sync` attend le verrou pendant un délai borné, refuse un schéma trop ancien et sort avec le code 0 si rien n'est à lire ;
  - le signal n'est envoyé que si chaque source nécessaire a été lue depuis moins d'une heure ;
  - `GET /api/sync/status` expose la dernière synchro réussie.
- **`SyncConsumer`** :
  - déclaré par le noyau (`Name`, `Enabled`, `NeededSources`, `WantsScheduledSync`, `AfterSync`), implémenté par le cockpit et enregistré par `cmd` ;
  - brique éteinte : aucune source lue pour elle ;
  - la synchro planifiée exige un consommateur activé qui demande la source **et** accepte la date ; la synchro à la demande ignore la date ;
  - `NeededSources` renvoie les sources actives des clients non retirés.
- **Event sourcing** :
  - `platform/eventstore` est générique : position globale, type et id de flux, version unique par flux, type, version de schéma, charge JSON `snake_case`, instant ;
  - concurrence optimiste par version attendue ;
  - sa table vit dans le schéma `cockpit` ;
  - un seul chemin d'écriture : charger le flux, décider dans le domaine, puis ajouter les événements et mettre à jour la projection dans la même transaction ;
  - un `GET` n'écrit jamais d'événement ; un type publié est immuable.
- **Flux `calendar`** :
  - flux unique ; `day_off_declared` et `day_off_withdrawn` ne portent que la date ;
  - le retrait d'un jour passé donne 409 avec un code stable ;
  - domaine `Calendar` en Go pur (horloge et identifiants injectés), interdit par test d'importer `pgx`, `net/http` ou `platform`.
- **Routes du cockpit** :
  - `/api/cockpit/days-off/{date}/declare|withdraw`, `GET /api/cockpit/days-off?from=&to=` ;
  - `GET /api/cockpit/sources` (avec `has_failures`) et `GET /api/cockpit/days/{date}/calls` (`conflict` avec l'id de l'autre call, `all_day`, 400 `invalid_date`) ;
  - toutes indisponibles brique éteinte ; erreurs via `httpx` et documentées dans le README.

## Cross-Story Dependencies

- **Dans l'epic** :
  - 2.1 (sources, OAuth, chiffrement, flag) précède 2.2 (connecteur et photo) ;
  - 2.3 s'appuie sur 2.2 et crée `SyncConsumer` et le verrou ;
  - 2.4 crée `eventstore` et le flux `calendar`, puis complète `WantsScheduledSync` (2.3 répond du lundi au vendredi) ;
  - 2.5 réutilise le code de 2.3 et le calendrier de 2.4 ;
  - 2.6 et 2.7 lisent les photos et l'état de lecture de 2.2.
- **Avec l'epic 1** : l'epic réutilise la chaîne `/api` (session, anti-CSRF, schéma), l'administration sous `/api/admin`, les clients et le contexte perso, l'interrupteur `cockpit`, les flags et leur cache de 5 s, et les migrations en séquence unique. Il ajoute la sous-commande `sync`.
- **Epics suivants** :
  - la règle `day_has_activity` est reportée à l'epic 4 (flux `day`) ;
  - `AfterSync` sert aux sujets Slack (epic 9) ;
  - les epics 7 à 9 ajoutent un connecteur et un flag chacun ;
  - l'écran d'administration (6.3) peut suivre 2.1.
- **Prérequis zoltar-infra** (humain, hors repo) :
  - avant 2.1 : secrets de la clé des jetons et du client OAuth Google des sources, réseau de sortie vers Google ;
  - avant 2.5 : déclencheur de `sync` vers 4 h avec rattrapage, URL du signal en secret, surveillance hors du VPS ;
  - avant d'activer le flag en prod : prod tailnet-only, sauvegarde quotidienne hors du VPS avec restauration testée, `postgres:18` épinglé par digest.
