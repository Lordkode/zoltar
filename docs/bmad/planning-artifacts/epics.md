---
status: final
stepsCompleted: [1, 2, 3, 4]
inputDocuments:
  - docs/bmad/planning-artifacts/prds/prd-zoltar-2026-12-05/prd.md
  - docs/bmad/planning-artifacts/prds/prd-zoltar-2026-12-05/addendum.md
  - docs/bmad/planning-artifacts/architecture/architecture-zoltar-2026-12-05/ARCHITECTURE-SPINE.md
  - docs/adr/0001-go-api-minimale-et-contrat-image.md
  - docs/adr/0002-ci-jenkins.md
  - docs/adr/0003-methode-bmad.md
  - docs/adr/0004-protection-des-branches.md
  - docs/adr/0005-event-sourcing-brique-1.md
---

# zoltar — Découpage en epics

## Vue d'ensemble

Ce document découpe la brique 1 de Zoltar, le cockpit de la journée, en epics et en stories implémentables. Il part du PRD et de l'ossature d'architecture.

**API d'abord.** Il n'existe pas de document UX. Les stories de ce document livrent l'API (routes, commandes, codes d'erreur, JSON), les sous-commandes et le stockage. Les écrans (cockpit, bilan, journal, administration) seront conçus plus tard avec Claude Design, à partir des pages fournies par l'utilisateur. Les stories du front seront détaillées à ce moment-là.

## Inventaire des exigences

### Exigences fonctionnelles

**F1. Clients et sources**
- FR-1 : Je peux déclarer un client avec son nom, et le retirer. Un client ajouté par configuration apparaît sans modification du code. Le retirer arrête sa synchronisation et conserve son journal.
- FR-2 : Je peux rattacher à un client ou au contexte perso un ou plusieurs agendas (Google, Microsoft 365, ICS), outils de tickets (Jira, Linear) et canaux Slack. Plusieurs sources d'une même sorte sont possibles par client. Tout ce qui est lu d'une source est rattaché à son client. Un client sans source accessible fonctionne avec des sujets manuels seulement.

**F2. Synchronisation**
- FR-3 : Zoltar lit toutes les sources actives chaque jour travaillé avant 5 h (heure de Cotonou). À 5 h, chaque source a été lue depuis moins d'une heure, ou elle est marquée en échec.
- FR-4 : Je peux lancer une synchronisation à tout moment. Ensuite, les calls et les sujets en attente reflètent les sources, et le plan du jour n'est pas modifié.
- FR-5 : Pour chaque source, le cockpit expose l'heure de la dernière lecture réussie. Une source en échec est signalée visiblement, avec son motif (accès refusé, jeton expiré, source injoignable).

**F3. Calls du jour**
- FR-6 : Le cockpit affiche les calls du jour, toutes sources d'agenda confondues, dans l'ordre chronologique et à l'heure de Cotonou. Chaque call a ses heures de début et de fin, son titre, ses participants, son lien de connexion et son client. Les événements refusés sont exclus. Les calls qui se chevauchent sont signalés en conflit.

**F4. Sujets**
- FR-7 : Zoltar collecte les tickets ouverts qui me sont assignés (référence, titre, client, statut, échéance, priorité, lien). Chaque sujet est qualifié « en retard », « à échéance » ou « assigné ». Un ticket fermé ou désassigné passe « clos à la source ».
- FR-8 : Zoltar collecte les messages racine nouveaux du canal Slack déclaré pour un client et en fait des sujets (auteur, heure, extrait court, lien).
- FR-9 : Je peux créer un sujet manuel, rattaché à un client ou au contexte perso, avec une date cible. Un sujet dont la date cible est demain est candidat à la proposition de demain.
- FR-10 : Pour chaque client, le cockpit expose le nombre de sujets en attente et leur liste, y compris ceux que la proposition n'a pas retenus. Un client qui a des sujets en attente est toujours visible.
- FR-11 : Je peux écarter un sujet Slack ou manuel. Il ne revient plus dans les propositions.

**F5. Proposition de plan**
- FR-12 : Chaque jour travaillé, Zoltar calcule une proposition de plan horodatée. Les calls occupent leurs heures et les sujets en attente remplissent les créneaux libres, entre des heures de début et de fin configurables. Un sujet qui ne tient plus dans les créneaux reste en attente. Un sujet plus long que le plus grand créneau libre y est placé avec une durée réduite et la mention « durée réduite ».
- FR-13 : Les sujets sont ordonnés par des règles fixes, configurables et déterministes, sans IA. Ordre : (1) équilibre entre clients, avec au moins une plage par client qui a des sujets en attente, sans plage garantie pour le contexte perso ; (2) en retard, du plus ancien au plus récent ; (3) à échéance aujourd'hui ; (4) sujets Slack de moins de 24 h ; (5) priorité de l'outil ; (6) ancienneté. L'équilibre prime sur l'urgence. Un jeu de données de référence fixe la proposition attendue.
- FR-14 : Chaque sujet de la proposition porte sa raison : la règle appliquée et la donnée qui l'a déclenchée.
- FR-15 : Chaque sujet reçoit une durée proposée : l'estimation du ticket si l'outil en fournit une, sinon une durée par défaut configurable.
- FR-16 : Je peux modifier la durée et l'heure d'un sujet, en retirer un, en ajouter un parmi ceux en attente, puis valider pour obtenir le plan du jour. Les calls ne sont pas modifiables. Un sujet retiré reste en attente. L'ouverture et la validation sont horodatées (SM-C1). Après validation, la synchronisation ne modifie jamais le plan, mais les changements qui le touchent sont signalés (nouveau call en chevauchement, sujet planifié clos à la source). Je peux alors rouvrir l'ajustement et valider à nouveau.

**F6. Bilan du soir**
- FR-17 : Au bilan, je marque les sujets planifiés traités, et les autres sont reportés. Un sujet reporté est candidat au prochain jour travaillé à venir. Un ticket traité redevient candidat tant qu'il est ouvert et assigné. Un sujet Slack ou manuel traité n'est plus proposé.
- FR-18 : Au bilan, je peux signaler un sujet découvert en retard. Le signalement est conservé dans le journal et compté par mois (SM-2).
- FR-19 : Je peux ajouter un imprévu au bilan, avec un client et un libellé court. Il apparaît dans le journal.
- FR-20 : Je clôture la journée en validant le bilan. Une journée clôturée n'est plus modifiable. La clôture rend disponible la proposition du jour travaillé suivant.
- FR-21 : Si un jour travaillé précédent n'est pas clôturé, Zoltar le signale et exige sa clôture avant d'exposer la proposition de plan. Les journées en attente de clôture sont présentées de la plus ancienne à la plus récente.
- FR-22 : Je peux déclarer à l'avance un jour non travaillé. Ce jour-là, pas de synchronisation de 5 h, pas de proposition, pas de clôture demandée.

**F7. Journal**
- FR-23 : Chaque journée clôturée est conservée dans le journal : date, sujets traités, reportés, découverts en retard et imprévus, chacun avec son client. Le journal ne garde que la référence, le titre et le client.
- FR-24 : Je peux consulter le journal sur un intervalle de dates, filtré par client, groupé par client pour chaque jour.

**F9. Pilotage**
- FR-25 : Je peux éteindre toute la brique sans redéploiement. Éteinte, elle est inaccessible et aucune source n'est lue pour son compte. La rallumer ne demande que de basculer l'interrupteur.
- FR-26 : Une fonctionnalité inachevée peut être cachée en prod par un flag de livraison, puis rendue visible sans redéploiement. Je suis le seul à le basculer. Il est testé de bout en bout (désactivé en prod, activable en staging) puis retiré du code une fois la fonctionnalité stable.

### Exigences non fonctionnelles

- NFR-1, accès : moi seul. Toute page et toute API exigent une authentification.
- NFR-2, lecture seule : Zoltar ne demande aux sources que des droits de lecture et n'y écrit jamais.
- NFR-3, aucune action sans validation : hors de la synchronisation et du report des sujets non marqués, rien sans ma validation.
- NFR-4, aucun envoi vers l'extérieur : ni mail, ni message, ni appel d'API en écriture. *Exception prévue par AD-19 : un signal de surveillance sans contenu. Le PRD n'est pas encore amendé.*
- NFR-5, contenu non fiable : le texte des sources est affiché sans être interprété, et aucune règle n'en dépend (modèle de la « lethal trifecta »).
- NFR-6, minimisation : seuls les champs nécessaires sont stockés, et les jetons d'accès sont chiffrés au repos.
- NFR-7, fraîcheur : voir FR-3 et FR-5.
- NFR-8, restauration : sauvegarde quotidienne hors du VPS, sauvegarde avant chaque migration, restauration testée chaque mois (perte maximale d'un jour, restauration en moins de 2 h). *Relève surtout de zoltar-infra.*
- NFR-9, staging : uniquement des comptes de test. Aucune donnée de client en staging.
- NFR-10, plateforme et modules : la brique se branche sur le noyau par un contrat stable. Elle ne modifie pas les autres briques et n'en dépend pas.
- NFR-11, fuseau : toutes les heures sont en heure de Cotonou (UTC+1).
- NFR-12, temps d'affichage : moins de 2 s à partir des données synchronisées.

### Exigences complémentaires (architecture et ADR)

**Point de départ** : pas de gabarit de démarrage. Le projet est brownfield : l'api Go existe déjà (`cmd/zoltar-api` avec `healthcheck`, `internal/config`, `internal/httpapi` avec `/healthz`, `/readyz` et `/version`, `internal/buildinfo`, Dockerfile distroless, Jenkinsfile et `scripts/ci.sh`). Les premières stories étendent ce socle.

**Structure et paradigme**
- AR-1 (AD-1) : monolithe modulaire. Les modules `internal/noyau` et `internal/cockpit` ont leurs détails sous `internal/<module>/internal/`. Les dépendances vont à sens unique (cockpit → noyau public → platform → config, buildinfo), et `cmd` est la racine de composition. Un test d'architecture vérifie le sens des imports.
- AR-2 (AD-2) : un schéma Postgres par module (`noyau`, `cockpit`). Aucune lecture ni écriture du schéma d'un autre module. Les croisements de données se font en mémoire.
- AR-3 (AD-3) : domaine en Go pur. Horloge, dates civiles et générateur d'identifiants sont injectés ; `time.Now()`, `uuid.NewV7()` et l'aléa direct sont interdits dans le domaine.
- AR-4 (paquet `platform`) : `eventstore`, `postgres`, `civiltime`, `crypto`, `httpx`. Purement technique, sans domaine.

**Event sourcing (pari de la brique, ADR-0005)**
- AR-5 (AD-4) : les événements vivent dans le module `cockpit` uniquement.
  - Flux `day` : `proposal_opened` (avec, par client, les sujets en attente), `plan_validated`, `plan_reopened`, `topic_handled`, `topic_found_late`, `unplanned_added`, `day_closed`.
  - Flux `topic` : `manual_topic_created`, `topic_discovered`, `topic_dismissed`.
  - Flux `calendar` : `day_off_declared`, `day_off_withdrawn`.

  L'état des sources est en photos (tables classiques du noyau). « Clos à la source », « en retard », « reporté » et « en échec » se calculent à la lecture. Un `GET` n'écrit jamais d'événement.
- AR-6 (AD-5) : automate du flux `day` (opened → validated ⇄ reopened → closed, plus closed direct), codé une seule fois dans le domaine.
  - `topic_handled` n'est permis qu'à l'état validated, pour un sujet du dernier plan validé. Une revalidation ne peut pas retirer un sujet déjà traité.
  - Les règles entre flux sont vérifiées par la commande sous le verrou consultatif `day-sequence` :
    - on ne peut ouvrir ou valider D que si les jours travaillés depuis la date de mise en service jusqu'à D−1 sont clos ;
    - un jour avec de l'activité ne peut pas être déclaré non travaillé (`day_has_activity`) ;
    - on ne peut pas retirer la déclaration d'un jour passé.
  - La projection `open_days` liste les journées à clôturer. La concurrence est optimiste, par version attendue.
- AR-7 (AD-6) : aucun texte dans un événement. `cockpit.topic_refs` (référence, titre, client figé, lien) est écrite par une seule fonction dans la transaction de l'événement. `cockpit.labels` contient les textes saisis. Ces deux tables sont hors reconstruction.
- AR-8 (AD-7) : un seul chemin d'écriture. Charger le flux, décider dans le domaine, puis ajouter les événements, mettre à jour les projections et écrire `topic_refs` ou `labels`, le tout dans une seule transaction. `zoltar-api rebuild-projections`, avec un test d'équivalence.
- AR-9 (AD-8) : format d'un événement : position globale, type et id de flux, version unique par flux, type, version de schéma, charge JSON en `snake_case`, instant. Un type publié est immuable ; il évolue par une nouvelle version de schéma convertie à la lecture.

**Identités, temps, contenu**
- AR-10 (AD-9) : identifiant externe stable et opaque (Jira : id numérique ; Linear : UUID ; Slack : `channel_id`+`ts` ; agenda : id d'occurrence). Les éléments synchronisés reçoivent un UUIDv5, calculé par la seule fonction `noyau.ItemTopicID(sourceID, externalID)`. Les autres identifiants sont des UUIDv7.
- AR-11 (AD-12) : instants en `timestamptz` UTC et RFC 3339. `platform/civiltime` est le seul paquet qui charge un fuseau (`Africa/Porto-Novo`, `time/tzdata`). Les dates circulent au format `AAAA-MM-JJ`.
- AR-12 (AD-11) : le texte des sources est stocké sans interprétation, dans une liste fermée de champs. Aucune règle ne dépend du texte libre. Aucun contenu de source ni jeton n'apparaît dans les logs (`log/slog` JSON).

**Binaire, migrations, build**
- AR-13 (AD-13) : un seul binaire `zoltar-api` avec les sous-commandes `serve` (par défaut), `healthcheck`, `migrate`, `sync` et `rebuild-projections`. Un argument inconnu affiche l'usage et sort avec le code 2, **à livrer avant la première image qui introduit `migrate` ou `sync`**. La SPA est embarquée (`web`, `//go:embed all:dist`) et servie sur la même origine, avec un repli vers `index.html`.
- AR-14 (AD-14) : seule `zoltar-api migrate` modifie le schéma. Migrations SQL embarquées (paquet `migrations`), en une séquence unique, avec l'outil (exécuteur maison ou goose) choisi à la première story qui crée une table. Le binaire porte une version de schéma minimale : base en dessous ⇒ `/readyz` et `/api` répondent 503 `schema_incompatible`, `/healthz` reste à 200, et `sync` et `rebuild-projections` sortent en erreur. Migrations expand/contract.
- AR-15 (AD-27) :
  - le Dockerfile gagne une étape Node `26.14.0` épinglée par digest (`npm ci`, `npm run build`) ;
  - un `web/dist/index.html` de remplacement est commité ;
  - `scripts/ci.sh web` (tsc, ESLint, Vitest, vite build) ;
  - `scripts/ci.sh db-tests` (Postgres 18 épinglé, `go test -tags integration`), ajoutés à Jenkins et à `make check` ;
  - pas de `t.Skip` silencieux si les variables `PG*` manquent.

**Synchronisation et connecteurs**
- AR-16 (AD-15) :
  - synchro planifiée par `zoltar-api sync`, lancée par zoltar-infra dans un conteneur éphémère ;
  - synchro à la demande par `POST /api/sync`, qui répond 202 ou 409 `sync_in_progress` ;
  - `pg_try_advisory_lock` sur une connexion réservée, une transaction par source ;
  - arrêt propre sur SIGTERM ;
  - signal de surveillance envoyé seulement si chaque source nécessaire a été lue depuis moins d'une heure ;
  - l'heure de la dernière synchro réussie est exposée.
- AR-17 (AD-10) : connecteurs du noyau, une interface par sorte (agenda, ICS, tickets, Slack), sans méthode d'écriture et avec des scopes minimaux (`calendar.readonly`, `Calendars.Read`, `channels:history` ou `groups:history`, jetons Jira et Linear en lecture). Une lecture réussie remplace la photo ; une lecture en échec ne touche pas la photo et enregistre le motif (`access_denied`, `token_expired`, `unreachable`). Est affichée `not_synced` une source sans lecture réussie depuis 4 h du jour travaillé. `net/http` uniquement, sans SDK.
- AR-18 (AD-23) : l'interface `SyncConsumer` (`Name`, `Enabled`, `NeededSources`, `WantsScheduledSync`, `AfterSync`) est déclarée par le noyau, implémentée par le cockpit et enregistrée par `cmd`. Le cockpit répond « jour travaillé » à partir de son flux `calendar`. `AfterSync` émet `topic_discovered` pour chaque nouveau message Slack.
- AR-19 (AD-25) : contrat de lecture du noyau. Types `Call`, `Ticket` (priorité normalisée en `urgent`, `high`, `medium`, `low` ou `none` ; `EstimateMinutes` vide pour une estimation en points), `SlackMessage` (extrait de 280 caractères au plus) et `SourceStatus`. Pas de pagination. Le filtrage métier est fait par le cockpit.
- AR-20 (AD-24) : une seule fonction pure `TopicState` calcule l'état d'un sujet, à partir de la photo, du flux `topic`, de la projection `topic_history` et de la date. Tous les usages passent par elle.

**Accès, secrets, sortie**
- AR-21 (AD-16) :
  - connexion OIDC Google par un client OAuth dédié, avec `email_verified` et une adresse autorisée (variable requise) ;
  - transaction OIDC en base (`noyau.oauth_transactions`, usage unique, 10 min) ;
  - sessions en base (256 bits, 12 h glissantes, 7 j au plus), cookie `HttpOnly`, `Secure`, `SameSite=Lax` ;
  - en-tête `X-Zoltar-Request: 1` sur toute écriture ;
  - pas de route `/webhooks` (404) ;
  - l'accès réseau tailnet-only relève de zoltar-infra.
- AR-22 (AD-18) : jetons chiffrés en AES-256-GCM (`cipher.NewGCMWithRandomNonce`), avec l'id de source en AAD et une clé à usage unique. Variables `ZOLTAR_*` requises sans défaut, chargées par sous-commande : clé, adresse autorisée, client OAuth de connexion, un client OAuth par fournisseur de source, URL publique, URL du signal.
- AR-23 (AD-19) : aucune sortie, sauf le signal de surveillance sans corps de `zoltar-api sync`. Aucun LLM.

**Moteur de plan, API, administration**
- AR-24 (AD-20) :
  - la proposition est une fonction pure (calls, sujets en attente, réglages, date → plages avec leur raison), jamais stockée ;
  - la raison est un code et des paramètres (`{"rule":"overdue","days":2}`) ;
  - `POST /api/cockpit/days/{date}/open` est idempotent ;
  - `plan_validated` porte toutes les plages, et un plan validé n'est jamais recalculé ;
  - les changements qui touchent un plan validé sont calculés à la lecture ;
  - un test de référence fige le plan attendu.
- AR-25 (AD-21) : API JSON sous `/api`, avec un préfixe par propriétaire (`/api/cockpit`, `/api/admin`, `/api/sync`, `/api/flags`) et des clés en `snake_case`. Les écritures sont des commandes `POST` (pas de PUT ni de PATCH). Les lectures ne viennent que de la base. Format d'erreur unique : `{"error":{"code","message"}}`.
- AR-26 (AD-17) : interrupteur de brique dans le noyau. Brique éteinte ⇒ 503 `module_disabled` sur `/api/cockpit` et lectures de sources sautées, tandis que `/api/admin`, la session et `/api/sync` restent disponibles. Les flags sont des constantes du module propriétaire, créés désactivés par migration et vérifiés côté serveur (404 `feature_disabled`). `GET /api/flags` est réservé à la navigation. Cache de 5 s au plus. Le smoke test vérifie le flag. Réglages dans `cockpit.settings` via `/api/cockpit/settings`.
- AR-27 (AD-22) : administration du noyau sous `/api/admin` : clients, sources, OAuth des sources sous `/api/admin/sources/{id}/oauth/...`, interrupteurs et flags. Un jeton ne sort jamais du noyau. Le rafraîchissement d'un jeton se fait sous un verrou par source. Jours non travaillés et réglages restent dans le cockpit.
- AR-28 (AD-26) : le contexte perso est une ligne `kind = personal` créée par migration, ni retirable ni effaçable. `client_id` n'est jamais nul. Retirer (`retired_at`) est réversible. Effacer est une commande distincte et irréversible (photos, sources, jetons, `topic_refs`, `labels` supprimés ; nom neutralisé), dont la politique dépend de Q4.

**Contraintes du repo et d'infra (ADR-0001 à 0004, CLAUDE.md)**
- AR-29 : contrat d'image (ADR-0001) : variables requises sans repli, `/healthz` sans base, HEALTHCHECK, arrêt propre sur SIGTERM, image `tree-<hash>` jamais reconstruite. La logique de CI va dans `scripts/ci.sh`. Outils épinglés. Bibliothèque standard d'abord. `make check` avant chaque commit.
- AR-30 : ADR à écrire pendant les epics :
  - contrat d'exécution étendu (amende ADR-0001 : sous-commandes, variables, `migrate`, plage de schémas, signal et exception NFR-4) ;
  - build du front embarqué (amende ADR-0001 et ADR-0002) ;
  - ADR de conclusion du pari (SM-5), après un mois d'usage.

  Côté zoltar-infra (hors de ce repo) : prod tailnet-only, service de tâches `migrate`/`sync`, étape `migrate` dans le déploiement, sauvegarde, déclencheur de la synchro, sonde externe.
- AR-31 (§6 du PRD) : ordre de livraison imposé.
  1. Tranche fine : un agenda Google, interrupteur, sauvegarde ; en prod derrière un flag.
  2. Cycle plan et bilan sur l'agenda et des sujets manuels.
  3. Sources des clients une par une (Microsoft 365, Google, ICS, Jira, Linear, Slack), chacune après vérification de R1.

### Exigences de design UX

Aucun document UX. Les écrans seront conçus ultérieurement avec Claude Design, à partir des pages fournies par l'utilisateur. Seule contrainte d'interface déjà fixée par l'architecture : affichage du texte des sources en texte brut (pas de `dangerouslySetInnerHTML`), liens rendus seulement en `http` et `https`, phrases des raisons rendues à un seul endroit du front, un seul module client d'API qui ajoute l'en-tête anti-CSRF.

### Couverture des FR

| FR | Epic | Objet |
| --- | --- | --- |
| FR-1 | E1 | Déclarer et retirer un client |
| FR-2 | E2, E7 | Rattacher des sources : agenda Google perso (E2), agendas des clients (E7) ; tickets (E8) et Slack (E9) suivent le même mécanisme |
| FR-3 | E2 | Synchronisation avant 5 h |
| FR-4 | E2 | Synchronisation à la demande |
| FR-5 | E2 | État de chaque source |
| FR-6 | E2, E7 | Calls du jour |
| FR-7 | E8 | Sujets des outils de tickets |
| FR-8 | E9 | Sujets Slack |
| FR-9 | E3 | Sujet manuel |
| FR-10 | E3 | Sujets par client |
| FR-11 | E3, E9 | Écarter un sujet (manuel en E3, Slack en E9) |
| FR-12 | E4 | Proposition horodatée |
| FR-13 | E4 | Règles fixes et plan de référence |
| FR-14 | E4 | Raison de chaque sujet |
| FR-15 | E4, E8 | Durée par défaut (E4), estimation du ticket (E8) |
| FR-16 | E4, E8 | Ajuster, valider, rouvrir (E4) ; signalement « clos à la source » (E8) |
| FR-17 | E5, E8 | Marquer traité, report (E5) ; ticket traité qui revient (E8) |
| FR-18 | E5 | Découvert en retard |
| FR-19 | E5 | Imprévus |
| FR-20 | E5 | Clôture |
| FR-21 | E5 | Clôture imposée des journées oubliées |
| FR-22 | E2 | Jours non travaillés |
| FR-23 | E5 | Conservation du bilan |
| FR-24 | E5 | Consultation du journal |
| FR-25 | E1 | Interrupteur de module |
| FR-26 | E1 | Flags de livraison |

## Liste des epics

Ordre : E1 → E2 → E3 → E4 → E5, puis E6, E7, E8 et E9 dans l'ordre voulu (E7 à E9 dépendent de R1). E10 après E5.

Les epics 3, 4 et 5 modifient tous le domaine et l'application du cockpit. Leur fusion en un seul epic « Cycle plan et bilan » a été examinée puis écartée : l'epic 3 met en place le pari de l'event sourcing sur un agrégat simple, et ce retour d'expérience peut changer la construction du flux `day` des epics 4 et 5. Pour la même raison de risque, les sources des clients restent en trois epics (7, 8, 9), car un refus d'accès (R1) chez un seul fournisseur ne doit pas bloquer les autres.

Les stories d'écran de l'epic 6 peuvent être tirées en avant dès que leur API est livrée et que les pages de design sont disponibles : 6.2 après 1.4, 6.3 après 2.1, 6.5 après 3.3, 6.8 après 4.1, 6.4 après 4.5, 6.6 après 5.3, 6.7 après 5.6. Le cockpit peut ainsi servir dès l'epic 4.

### Prérequis zoltar-infra

Travail hors de ce repo, à faire avant de déployer la story indiquée. Aucune story de ce repo ne touche au VPS.

| Avant | Prérequis dans zoltar-infra |
| --- | --- |
| 1.2 (déployée en staging) | Service de tâches (`zoltar-jobs` : même image et digest, sans label Traefik, `healthcheck` désactivé, limite mémoire, `GOMEMLIMIT`) ; étape `migrate` dans `deploy.yml`, après la sauvegarde et avant `up`, un échec arrêtant le déploiement |
| 1.4 | Secrets dans `secrets.sops.env` : adresse autorisée, client OAuth de connexion ; URL publique ; URI de retour déclarée dans la console Google |
| 2.1 | Secrets : clé de chiffrement des jetons, client OAuth Google des sources ; réseau de sortie vers les fournisseurs |
| 2.5 | Déclencheur de `zoltar-api sync` vers 4 h avec rattrapage (par exemple un timer systemd `Persistent=true`) ; URL du signal en secret ; outil de surveillance hors du VPS |
| Tranche fine en prod (activation de `source_google_calendar`) | Prod en `tailnet-only` (ADR infra) et retrait de `hooks.staging` ; sauvegarde quotidienne hors du VPS et restauration testée (NFR-8) ; épinglage de `postgres:18` par digest |
| 7.x, 8.x, 9.x | Secrets du client OAuth (ou du jeton) de chaque fournisseur |

### Epic 1 : Accès et administration
Je me connecte avec Google (moi seul), je déclare et retire mes clients, j'allume et j'éteins la brique, je bascule un flag de livraison. Socle d'exécution : sous-commandes et rejet des inconnues (avant toute image avec `migrate` ou `sync`), `migrate` et plage de schémas compatibles, sessions, chiffrement, variables requises, contexte perso ; ADR « contrat d'exécution étendu » et amendement de NFR-4.
**FR couvertes :** FR-1, FR-25, FR-26

### Epic 2 : Mon agenda perso synchronisé
Je connecte mon agenda Google perso, il est synchronisé chaque jour travaillé avant 5 h et à la demande, je vois l'état de la source et mes calls du jour par l'API, et la synchro saute mes jours non travaillés. Tranche fine du PRD (§6, étape 1), derrière un flag en prod. Premier flux en event sourcing : `calendar`.
**FR couvertes :** FR-2 (agenda Google), FR-3, FR-4, FR-5, FR-6, FR-22

### Epic 3 : Sujets manuels et vue par client
Je crée et j'écarte des sujets manuels, et je vois les sujets en attente de chaque client. Introduit le flux `topic`, `labels`, `TopicState`, les projections et `rebuild-projections`.
**FR couvertes :** FR-9, FR-10, FR-11 (sujets manuels)

### Epic 4 : Le plan du matin
J'ouvre la proposition de plan, je vois la raison de chaque sujet, j'ajuste, je valide et je peux rouvrir. Moteur de plan pur avec test de référence ; flux `day` (ouverture, validation, réouverture).
**FR couvertes :** FR-12, FR-13, FR-14, FR-15 (durée par défaut), FR-16

### Epic 5 : Le bilan du soir et le journal
Je marque les sujets traités, je signale un sujet découvert en retard, j'ajoute des imprévus, je clôture ; Zoltar m'impose la clôture des journées oubliées ; je consulte le journal. Le cycle plan et bilan est complet par l'API.
**FR couvertes :** FR-17, FR-18, FR-19, FR-20, FR-21, FR-23, FR-24

### Epic 6 : Interface du cockpit
Je fais tout cela dans mon navigateur. Build du front embarqué (étape Node, `ci.sh web`, paquet `web`). Epic à détailler quand les pages conçues avec Claude Design seront fournies.
**FR couvertes :** aucune nouvelle ; rend visibles FR-5, FR-6, FR-10, FR-14, FR-16, FR-21, FR-24 et l'administration

### Epic 7 : Agendas des clients
Je vois les calls de chaque client : Microsoft 365, Google, ICS. Chaque connecteur n'est branché en prod qu'après vérification de R1.
**FR couvertes :** FR-2, FR-6 (étendues aux agendas des clients)

### Epic 8 : Tickets des clients
Les tickets Jira et Linear qui me sont assignés deviennent des sujets qualifiés et estimés ; un ticket fermé passe clos à la source et est signalé sur le plan du jour ; un ticket traité revient tant qu'il est ouvert.
**FR couvertes :** FR-7, FR-15 (estimation), FR-16 (signalement), FR-17 (ticket traité)

### Epic 9 : Sujets Slack
Les messages racine du canal déclaré deviennent des sujets, que je peux écarter. Dépend en partie de Q1.
**FR couvertes :** FR-8, FR-11 (sujets Slack)

### Epic 10 : Effacer un client
J'efface définitivement les données d'un client (AR-28). Bloqué par Q4.
**FR couvertes :** aucune (AR-28, Q4)

## Epic 1 : Accès et administration

Je me connecte avec Google (moi seul), je déclare et retire mes clients, j'allume et j'éteins la brique, je bascule un flag de livraison. L'epic pose le socle d'exécution : sous-commandes, migrations, API fermée par défaut, modules.

### Story 1.1 : Sous-commandes explicites et contrat d'exécution étendu

En tant qu'exploitant de Zoltar,
je veux que `zoltar-api` rejette toute sous-commande qu'il ne connaît pas,
afin qu'une ancienne image ne démarre jamais un serveur quand l'infra lui demande `migrate` ou `sync`.

**Critères d'acceptation :**

**Given** le binaire `zoltar-api`
**When** je le lance sans argument ou avec `serve`
**Then** il démarre le serveur comme aujourd'hui

**Given** le binaire
**When** je le lance avec `healthcheck`
**Then** le comportement actuel est inchangé (seule `ZOLTAR_API_PORT` est requise)

**Given** le binaire
**When** je le lance avec un argument inconnu (par exemple `foo`, ou `migrate` avant sa livraison)
**Then** il affiche l'usage sur stderr et sort avec le code 2, sans lire la configuration ni ouvrir de connexion
**And** une ADR « contrat d'exécution étendu », qui amende ADR-0001, est écrite : sous-commandes et rejet des inconnues, variables par sous-commande, `migrate` au déploiement, plage de schémas compatibles, signal de surveillance et exception à NFR-4
**And** NFR-4 est mise à jour dans le PRD pour renvoyer à cette exception
**And** `make check` passe, et le smoke test vérifie le code 2 sur un argument inconnu

### Story 1.2 : Migrations de schéma hors du démarrage

En tant qu'exploitant,
je veux une sous-commande `zoltar-api migrate` et un serveur qui refuse de servir sur un schéma trop ancien,
afin que l'infra enchaîne sauvegarde, migration et démarrage, et puisse revenir à l'image précédente sans revenir sur le schéma.

**Critères d'acceptation :**

**Given** une base vide
**When** je lance `zoltar-api migrate`
**Then** les migrations SQL embarquées par le paquet `migrations` sont appliquées dans une séquence unique, et la version atteinte est journalisée
**And** l'outil (exécuteur maison ou goose v3.30.2) est choisi dans la story, après comparaison des deux options, et justifié s'il ajoute une dépendance
**And** seule `migrate` modifie le schéma : `serve` ne l'applique jamais

**Given** une base dont la version est inférieure à la version minimale embarquée
**When** `serve` démarre
**Then** `/healthz` répond 200, tandis que `/readyz` et toute route `/api` répondent 503 `{"error":{"code":"schema_incompatible","message":"…"}}`

**Given** une base plus récente que le binaire
**When** `serve` démarre
**Then** elle est acceptée
**And** `migrate` ne charge que les variables dont elle a besoin (`PG*`), et une variable manquante la fait échouer (fail-fast)
**And** `scripts/ci.sh db-tests` démarre `postgres:18` épinglé par digest sur un réseau Docker et lance `go test -tags integration ./...` ; il s'ajoute à `make check` et à un stage Jenkins
**And** un test d'intégration échoue si une variable `PG*` manque (jamais de `t.Skip` silencieux)
**And** les tests d'intégration couvrent une base neuve, une base à jour et une base trop ancienne

### Story 1.3 : Modules et API fermée par défaut

En tant qu'utilisateur unique,
je veux que toute route `/api` exige une session et réponde dans un format d'erreur unique,
afin qu'aucune donnée ne soit jamais accessible sans authentification (NFR-1).

**Critères d'acceptation :**

**Given** la structure `internal/platform`, `internal/noyau` (paquet public et `internal/`) et `internal/httpapi`
**When** les tests tournent
**Then** un test d'architecture échoue si `noyau` importe une brique, si `platform` importe un module, ou si un paquet importe le `internal/` d'un autre module (AD-1)

**Given** une requête sans cookie de session valide
**When** elle vise n'importe quelle route `/api/...`
**Then** elle reçoit 401 `{"error":{"code":"unauthenticated","message":"…"}}`, avec un message en français

**Given** une requête d'écriture (POST) sans l'en-tête `X-Zoltar-Request: 1`
**When** elle vise `/api/...`
**Then** elle reçoit 403 `csrf_header_missing`, même avec une session
**And** `/healthz`, `/readyz` et `/version` restent publics
**And** tout chemin `/webhooks...` répond 404
**And** les erreurs du domaine sont typées et traduites en `code` par un seul utilitaire (`platform/httpx`)

### Story 1.4 : Se connecter avec Google

En tant qu'utilisateur unique,
je veux me connecter avec mon compte Google, et que personne d'autre ne le puisse,
afin d'accéder à Zoltar en sécurité.

**Critères d'acceptation :**

**Given** les variables requises `ZOLTAR_ALLOWED_EMAIL`, le client OAuth de connexion (identifiant et secret) et `ZOLTAR_PUBLIC_URL`
**When** l'une d'elles manque au démarrage de `serve`
**Then** le démarrage échoue avec un message clair, sans valeur de repli

**Given** que je ne suis pas connecté
**When** j'appelle la route de lancement de la connexion
**Then** Zoltar crée une transaction OIDC (`state`, `nonce`, PKCE) dans `noyau.oauth_transactions` (usage unique, 10 min), repérée par un cookie `SameSite=Lax`, et me redirige vers Google

**Given** un retour de Google avec `email_verified` vrai et l'adresse autorisée
**When** Zoltar traite le rappel
**Then** une session est créée dans `noyau.sessions` (identifiant aléatoire de 256 bits), et le cookie `HttpOnly`, `Secure`, `SameSite=Lax` ne porte que cet identifiant

**Given** une autre adresse, une adresse non vérifiée, un `state` inconnu ou déjà utilisé, ou une transaction expirée
**When** Zoltar traite le rappel
**Then** aucune session n'est créée, et la réponse porte un code d'erreur stable

**Given** une session
**When** elle reste inactive 12 h, ou qu'elle a plus de 7 jours
**Then** elle est refusée (401)
**And** chaque requête authentifiée prolonge la session, dans la limite des 7 jours
**And** la déconnexion (`POST`, avec l'en-tête anti-CSRF) supprime la ligne de session
**And** `GET /api/me` renvoie l'adresse connectée
**And** aucun jeton ni aucun code OIDC n'apparaît dans les logs
**And** les dépendances `golang.org/x/oauth2` v0.38.0 et `github.com/coreos/go-oidc/v3` v3.22.0 sont justifiées dans la story

### Story 1.5 : Déclarer et retirer des clients

En tant qu'utilisateur,
je veux déclarer mes clients et les retirer depuis l'administration,
afin d'ajouter un client sans toucher au code (FR-1).

**Critères d'acceptation :**

**Given** une base migrée
**When** je consulte `GET /api/admin/clients`
**Then** le contexte perso y figure : une ligne `kind = personal`, créée par migration, unique

**Given** une session
**When** j'envoie `POST /api/admin/clients` avec un nom
**Then** le client est créé avec un UUIDv7 et apparaît dans la liste, sans modification du code

**Given** un client actif
**When** j'envoie `POST /api/admin/clients/{id}/retire`
**Then** il est marqué `retired_at`, reste listé (avec cet état) et reste exposé par le paquet public du noyau

**Given** un client retiré
**When** j'envoie `POST /api/admin/clients/{id}/reactivate`
**Then** il redevient actif

**Given** le contexte perso
**When** je tente de le retirer
**Then** la réponse est 409 `personal_context_immutable`
**And** un nom vide ou en double est refusé, avec un code d'erreur stable
**And** les noms de clients ne vivent qu'en base, jamais dans le repo

### Story 1.6 : Interrupteur de module et flags de livraison

En tant qu'utilisateur,
je veux éteindre la brique cockpit et basculer des flags sans redéployer,
afin de couper une brique ou de cacher une fonctionnalité inachevée en prod (FR-25, FR-26).

**Critères d'acceptation :**

**Given** l'interrupteur du module `cockpit` (table du noyau, allumé à la migration)
**When** j'envoie `POST /api/admin/modules/cockpit/disable`
**Then** au plus 5 s plus tard, toute route `/api/cockpit/...` répond 503 `module_disabled`, tandis que `/api/admin`, la session et `/api/sync` restent disponibles

**Given** la brique éteinte
**When** j'envoie `POST /api/admin/modules/cockpit/enable`
**Then** au plus 5 s plus tard, les routes du cockpit répondent de nouveau

**Given** un flag déclaré comme constante dans le paquet public de son module, et la migration qui crée sa ligne désactivée
**When** la base est neuve
**Then** le flag est désactivé, et une route qui le vérifie répond 404 `feature_disabled`
**And** un flag absent de la base compte comme désactivé
**And** `GET /api/admin/flags` liste les flags, et `POST /api/admin/flags/{name}/enable|disable` les bascule, avec effet en 5 s au plus
**And** `GET /api/flags` expose l'état des flags pour la navigation du front, mais c'est l'api qui fait autorité
**And** le module `cockpit` existe avec son paquet public, enregistré par `cmd`, et le test d'architecture d'AD-1 le couvre
**And** le smoke test vérifie, pour chaque flag déclaré, qu'il est désactivé sur une base neuve et que sa route est refusée

## Epic 2 : Mon agenda perso synchronisé

Je connecte mon agenda Google perso. Il est synchronisé chaque jour travaillé avant 5 h et à la demande. Je vois l'état de la source et mes calls du jour par l'API, et la synchro saute mes jours non travaillés. C'est la tranche fine du PRD (§6, étape 1), derrière un flag en prod. Le pari de l'event sourcing commence ici, avec le flux `calendar`.

### Story 2.1 : Connecter mon agenda Google

En tant qu'utilisateur,
je veux rattacher mon agenda Google au contexte perso et autoriser Zoltar à le lire,
afin que Zoltar puisse le synchroniser (FR-2).

**Critères d'acceptation :**

**Given** une session
**When** j'envoie `POST /api/admin/sources` avec un client (ou le contexte perso), la sorte `google_calendar` et un libellé
**Then** la source est créée avec un UUIDv7 dans `noyau.sources`, rattachée à son client, à l'état « non connectée »

**Given** une source Google
**When** je lance `/api/admin/sources/{id}/oauth/start`
**Then** Zoltar me redirige vers Google avec le seul droit `calendar.readonly`, `state` et PKCE, par le client OAuth des sources (distinct de celui de la connexion)

**Given** un retour OAuth dont le `state` est inconnu, déjà utilisé, expiré (10 min) ou lancé par une autre session
**When** Zoltar le traite
**Then** il est rejeté avec un code stable, et aucun jeton n'est stocké

**Given** le retour de Google
**When** Zoltar échange le code
**Then** le jeton est chiffré en AES-256-GCM (`cipher.NewGCMWithRandomNonce`), avec l'identifiant de la source en données associées, puis stocké, et il ne sort jamais du noyau
**And** la clé de chiffrement (`ZOLTAR_TOKEN_KEY`, 32 octets) et le client OAuth Google des sources sont des variables requises par `serve`, sans repli
**And** un jeton déchiffré avec l'identifiant d'une autre source est rejeté (test)
**And** reconnecter une source garde son identifiant
**And** le connecteur Google est derrière le flag `source_google_calendar` : désactivé, l'OAuth est refusé (404 `feature_disabled`)
**And** une source peut être désactivée et réactivée sans perdre son jeton
**And** aucun jeton n'apparaît dans les logs ni dans une réponse d'API
**And** avant de connecter l'agenda perso en prod, l'app OAuth Google des sources est passée en statut « In production » (en « Testing », les jetons de rafraîchissement expirent en 7 jours) ; l'action est consignée dans la story

### Story 2.2 : Connecteur Google et photo des calls

En tant qu'utilisateur,
je veux que Zoltar sache lire mon agenda Google et en garder une photo fidèle,
afin que mes calls soient disponibles sans interroger Google à chaque affichage (FR-2, FR-6).

**Critères d'acceptation :**

**Given** une source Google connectée
**When** le service de lecture du noyau la lit
**Then** les événements d'aujourd'hui et de demain sont lus en intervalles UTC calculés par `platform/civiltime` (seul paquet qui charge un fuseau : `Africa/Porto-Novo`, `time/tzdata` importé), toutes pages comprises

**Given** une lecture complète et réussie
**When** la source est écrite
**Then** sa photo de calls est remplacée et son `LastSuccess` mis à jour, dans une seule transaction

**Given** une lecture en échec (403, jeton révoqué, réseau)
**When** la source est traitée
**Then** la photo n'est pas touchée, et seul le motif est enregistré : `access_denied`, `token_expired` ou `unreachable`

**Given** un jeton expiré
**When** la source est lue
**Then** il est rafraîchi sous un verrou consultatif propre à la source, et le nouveau jeton est écrit avant usage
**And** les champs stockés sont exactement ceux du type `Call` d'AD-25. L'identifiant est `noyau.ItemTopicID(sourceID, externalID)` (UUIDv5, espace de noms constant), calculé à partir de l'id d'occurrence.
**And** le connecteur n'utilise que `net/http` et `encoding/json`, n'a aucune méthode d'écriture et ne journalise aucun contenu
**And** les tests du connecteur tournent contre un faux serveur HTTP, et ceux de l'écriture de la photo contre un vrai Postgres

### Story 2.3 : Synchroniser mon agenda à la demande

En tant qu'utilisateur,
je veux lancer une synchronisation quand je le souhaite,
afin que mes calls reflètent mon agenda (FR-4).

**Critères d'acceptation :**

**Given** le paquet public du noyau, qui déclare `SyncConsumer` (`Name`, `Enabled`, `NeededSources`, `WantsScheduledSync`, `AfterSync`), et le cockpit qui l'implémente, enregistré par `cmd`
**When** la brique cockpit est allumée
**Then** `NeededSources` renvoie les sources actives des clients non retirés, flags appliqués (une source dont le flag est désactivé n'est pas lue), et `WantsScheduledSync` répond vrai du lundi au vendredi (la story 2.4 y ajoute l'exclusion des jours déclarés)

**Given** une session
**When** j'envoie `POST /api/sync`
**Then** la synchro part en arrière-plan dans `serve`, lit chaque source nécessaire dans sa propre transaction (story 2.2), et la réponse est 202

**Given** une synchro en cours (verrou `pg_try_advisory_lock` pris sur une connexion réservée pendant toute la synchro, et relâché sur cette même connexion)
**When** j'envoie `POST /api/sync`
**Then** la réponse est 409 `sync_in_progress`

**Given** la brique cockpit éteinte
**When** une synchro tourne
**Then** aucune source n'est lue pour son compte (FR-25)
**And** sur SIGTERM, la synchro abandonne la source en cours sans l'écrire, et `serve` s'arrête dans le délai d'ADR-0001

### Story 2.4 : Déclarer des jours non travaillés

En tant qu'utilisateur,
je veux déclarer à l'avance un jour férié ou un congé,
afin que Zoltar ne synchronise pas et ne me demande rien ce jour-là (FR-22).

**Critères d'acceptation :**

**Given** le magasin d'événements générique `platform/eventstore` (position globale, type et id de flux, version unique par flux, type, version de schéma, charge JSON `snake_case`, instant), avec sa table dans le schéma `cockpit`
**When** deux ajouts concurrents visent la même version d'un flux
**Then** l'un échoue sur un conflit, et rien n'est écrit pour lui

**Given** une date future, ou une date passée (par exemple un jour de maladie oublié)
**When** j'envoie `POST /api/cockpit/days-off/{date}/declare`
**Then** `day_off_declared` est ajouté au flux unique `calendar`, et la projection des jours non travaillés est mise à jour dans la même transaction

**Given** un jour déclaré, futur ou aujourd'hui
**When** j'envoie `POST /api/cockpit/days-off/{date}/withdraw`
**Then** `day_off_withdrawn` est ajouté

**Given** un jour passé
**When** je tente de retirer sa déclaration
**Then** la réponse est 409, avec un code stable

**Given** une date
**When** le cockpit répond à `WantsScheduledSync`
**Then** il répond vrai du lundi au vendredi, sauf pour les jours déclarés
**And** `GET /api/cockpit/days-off?from=&to=` liste les jours déclarés
**And** le domaine `Calendar` est du Go pur. Il reçoit l'horloge et le générateur d'identifiants par injection, et un test d'architecture l'interdit d'importer `pgx`, `net/http` ou `platform`.
**And** l'événement ne contient que la date
**And** la règle `day_has_activity` (refus de déclarer un jour qui a de l'activité, passé ou non) est reportée à l'epic 4, qui crée le flux `day`

### Story 2.5 : Synchronisation planifiée avant 5 h

En tant qu'utilisateur,
je veux que mon agenda soit lu chaque jour travaillé avant 5 h, avec un signal quand c'est fait,
afin de trouver des données fraîches en ouvrant Zoltar (FR-3).

**Critères d'acceptation :**

**Given** un jour travaillé
**When** l'infra lance `zoltar-api sync`
**Then** les sources demandées par un consommateur activé qui accepte la date sont lues, par le même code que la synchro à la demande

**Given** un jour non travaillé, ou la brique éteinte
**When** `zoltar-api sync` tourne
**Then** il ne lit aucune source pour le cockpit, sort avec le code 0 et n'envoie pas de signal

**Given** une synchro à la demande en cours
**When** `zoltar-api sync` démarre
**Then** il attend la libération du verrou pendant un délai borné, puis sort en erreur s'il ne l'obtient pas

**Given** une synchro planifiée terminée
**When** chaque source nécessaire a été lue avec succès depuis moins d'une heure
**Then** une requête sans corps ni paramètre de donnée est envoyée à `ZOLTAR_MONITOR_URL`. Sinon, rien n'est envoyé.
**And** `sync` ne charge que ses variables (`PG*`, clé de chiffrement, clients OAuth des sources, URL du signal) et refuse de tourner si le schéma est trop ancien
**And** sur SIGTERM, il rend la main dans le délai d'ADR-0001
**And** l'heure de la dernière synchro réussie est exposée par `GET /api/sync/status`
**And** `ZOLTAR_MONITOR_URL` est traitée comme un secret (elle porte souvent un jeton) : jamais journalisée
**And** le déclencheur (timer à 4 h, rattrapage) reste à zoltar-infra

### Story 2.6 : Voir l'état de mes sources

En tant qu'utilisateur,
je veux voir, pour chaque source, sa dernière lecture réussie et son éventuel échec,
afin qu'une source en panne ne passe jamais inaperçue (FR-5).

**Critères d'acceptation :**

**Given** des sources
**When** j'appelle `GET /api/cockpit/sources`
**Then** chaque source donne son client, sa sorte, `last_success` (RFC 3339) et, en cas d'échec, son motif

**Given** une source active sans lecture réussie depuis 4 h du jour travaillé courant
**When** j'appelle la route
**Then** elle est en échec avec le motif `not_synced`, calculé à la lecture et jamais stocké

**Given** au moins une source en échec
**When** j'appelle la route
**Then** la réponse porte un indicateur global `has_failures`, qui permettra au front d'afficher l'avertissement en haut de l'écran
**And** la lecture n'appelle aucune source externe

### Story 2.7 : Voir mes calls du jour

En tant qu'utilisateur,
je veux obtenir la liste de mes calls d'une journée,
afin de savoir à quelle heure je suis pris (FR-6).

**Critères d'acceptation :**

**Given** des photos d'agenda
**When** j'appelle `GET /api/cockpit/days/{date}/calls`
**Then** les calls de la date civile (heure de Cotonou) sont renvoyés dans l'ordre chronologique, chacun avec `start` et `end` en RFC 3339, son titre, ses participants, son lien de connexion et son client

**Given** un événement que j'ai refusé (`MyResponse = declined`)
**When** je liste les calls
**Then** il est absent

**Given** deux calls qui se chevauchent
**When** je liste les calls
**Then** chacun porte `conflict: true`, avec l'identifiant de l'autre

**Given** un événement qui dure toute la journée
**When** je liste les calls
**Then** il apparaît à part (`all_day`), sans heures et hors du calcul des conflits

**Given** un call qui passe minuit, ou un événement toute-la-journée sur plusieurs jours
**When** je liste les calls de chacune des journées touchées
**Then** il apparaît dans chacune, avec ses heures réelles, et les conflits ne sont calculés que sur la partie comprise dans la journée
**And** un lien de connexion n'est renvoyé que si son schéma est `http` ou `https`
**And** le titre et les participants sont renvoyés tels quels, sans interprétation (NFR-5)
**And** une date mal formée donne 400 `invalid_date`
**And** la réponse est servie en moins de 2 s sur un jeu de données réaliste (NFR-12)

## Epic 3 : Sujets manuels et vue par client

Je crée et j'écarte des sujets manuels, et je vois les sujets en attente de chaque client. L'epic introduit le flux `topic`, `cockpit.labels`, `TopicState` et la reconstruction des projections.

Décision de découpage : un sujet manuel est « à venir » avant sa date cible et « en attente » à partir d'elle. La date cible sert à la fois de date de début et d'échéance : le sujet est « à échéance » le jour J et « en retard » ensuite.

### Story 3.1 : Créer un sujet manuel

En tant qu'utilisateur,
je veux créer un sujet à la main pour un client ou pour le contexte perso, avec une date cible,
afin de ne rien avoir à retenir de ce qui naît pendant un call (FR-9, UJ-2).

**Critères d'acceptation :**

**Given** un client actif ou le contexte perso
**When** j'envoie `POST /api/cockpit/topics/manual` avec `client_id`, `title` et `target_date`
**Then** un flux `topic` est créé (UUIDv7) avec `manual_topic_created`. L'événement contient l'identifiant du sujet, le `client_id`, l'identifiant du libellé et la date cible, sans aucun texte.
**And** le titre est écrit dans `cockpit.labels` (identifiant, `client_id`, texte), dans la même transaction que l'événement et la projection `topic_history`, selon le chemin unique d'AD-7
**And** la réponse renvoie le sujet créé

**Given** un client retiré ou inconnu, un titre vide ou de plus de 200 caractères, ou une date invalide
**When** je crée le sujet
**Then** la réponse est 400 ou 409 avec un code stable, et rien n'est écrit
**And** l'existence et l'état du client sont vérifiés par le paquet public du noyau, jamais en lisant le schéma `noyau` (AD-2)
**And** un test vérifie qu'aucun événement du flux `topic` ne contient de texte libre

### Story 3.2 : Écarter un sujet manuel

En tant qu'utilisateur,
je veux écarter un sujet qui ne me concerne plus,
afin qu'il ne revienne plus dans mes propositions (FR-11).

**Critères d'acceptation :**

**Given** un sujet manuel non écarté
**When** j'envoie `POST /api/cockpit/topics/{id}/dismiss`
**Then** `topic_dismissed` est ajouté à son flux, avec la version attendue vérifiée, et le sujet est « écarté »

**Given** un sujet déjà écarté
**When** je l'écarte de nouveau
**Then** la réponse est 409 `topic_already_dismissed`, et rien n'est écrit

**Given** un identifiant inconnu
**When** je l'écarte
**Then** la réponse est 404 `topic_not_found`
**And** aucune commande ne permet d'annuler un écartement

### Story 3.3 : Voir les sujets en attente de chaque client

En tant qu'utilisateur,
je veux voir, pour chaque client, le nombre de sujets en attente et leur liste,
afin qu'aucun client ne disparaisse de ma vue (FR-10).

**Critères d'acceptation :**

**Given** la fonction pure `TopicState` du domaine (entrées : élément de photo éventuel, flux `topic`, projection `topic_history`, date civile du jour)
**When** elle évalue un sujet manuel
**Then** elle renvoie « à venir » avant la date cible, « en attente » à partir d'elle, ou « écarté », et c'est la seule fonction du code qui calcule un état de sujet

**Given** des sujets de plusieurs clients
**When** j'appelle `GET /api/cockpit/topics/by-client`
**Then** chaque client qui a au moins un sujet en attente apparaît avec `pending_count` et la liste de ses sujets en attente (identifiant, titre lu dans `labels`, date cible, qualification `overdue`, `due_today` ou `assigned`), et ses sujets à venir figurent dans une liste `upcoming` séparée

**Given** un client retiré
**When** j'appelle la route
**Then** ses sujets ne sont pas comptés comme candidats
**And** les sujets écartés n'apparaissent pas
**And** les qualifications sont calculées à la lecture, à partir de la date civile du jour, jamais stockées
**And** la date du jour est injectée : les tests de `TopicState` n'utilisent jamais l'horloge réelle
**And** le glossaire des conventions de l'architecture gagne « à venir » = `Upcoming`, et le glossaire du PRD l'état « à venir »

### Story 3.4 : Reconstruire les projections

En tant qu'exploitant,
je veux reconstruire toutes les projections du cockpit à partir des événements,
afin de corriger un projecteur ou de vérifier qu'aucune projection n'a été écrite à la main (AD-7).

**Critères d'acceptation :**

**Given** une base avec des événements `calendar` et `topic`
**When** je lance `zoltar-api rebuild-projections`
**Then** les tables de projection du cockpit sont vidées puis reconstruites en rejouant les événements par position globale, dans une transaction
**And** `cockpit.labels` (et plus tard `cockpit.topic_refs`) n'est pas touchée, car ce ne sont pas des projections
**And** un test d'intégration vérifie que l'état est identique avant et après la reconstruction
**And** la sous-commande refuse de tourner si le schéma est trop ancien, et prend un verrou consultatif dédié
**And** elle ne charge que les variables `PG*`

## Epic 4 : Le plan du matin

J'ouvre la proposition de plan, je vois la raison de chaque sujet, j'ajuste, je valide et je peux rouvrir. L'epic livre le moteur de plan pur avec son test de référence, et le flux `day` (ouverture, validation, réouverture). La règle qui exige que les journées antérieures soient closes (FR-21) arrive à l'epic 5, avec la clôture.

### Story 4.1 : Régler ma journée type

En tant qu'utilisateur,
je veux régler les heures de ma journée, la durée par défaut d'un sujet et les règles d'ordre,
afin que la proposition corresponde à ma façon de travailler (FR-12, FR-13, FR-15).

**Critères d'acceptation :**

**Given** une base migrée
**When** j'appelle `GET /api/cockpit/settings`
**Then** j'obtiens les valeurs initiales de `cockpit.settings` : début 06:30, fin 18:00, durée par défaut 60 min (hypothèse pour Q3), règles dans l'ordre du PRD, date de mise en service vide

**Given** une session
**When** j'envoie `POST /api/cockpit/settings/update` avec des valeurs valides
**Then** elles sont enregistrées et utilisées par la prochaine proposition, et la date de mise en service, une fois fixée, marque le premier jour suivi

**Given** une fin avant le début, une durée nulle ou plus longue que la journée, un ordre de règles incomplet, ou une date de mise en service dans le futur
**When** je mets à jour les réglages
**Then** la réponse est 400 avec un code stable
**And** les réglages sont une table classique du schéma `cockpit`, pas des événements (AD-4)
**And** la brique éteinte rend ces routes indisponibles (503)

### Story 4.2 : Moteur de plan déterministe

En tant qu'utilisateur,
je veux que la proposition de plan suive des règles fixes et explicables,
afin de comprendre chaque place et de faire confiance au plan (FR-12, FR-13, FR-14, FR-15).

**Critères d'acceptation :**

**Given** la fonction pure du domaine `Propose(calls, sujets en attente, réglages, date)`
**When** elle est appelée deux fois avec les mêmes entrées
**Then** elle renvoie exactement les mêmes plages (FR-13)

**Given** des calls et des sujets
**When** la proposition est calculée
**Then** les calls occupent leurs heures, les sujets remplissent les créneaux libres entre le début et la fin de journée, et chaque sujet reçoit sa durée : l'estimation si elle existe, sinon la durée par défaut (FR-15)

**Given** plusieurs clients avec des sujets en attente
**When** la proposition est calculée
**Then** chaque client, hors contexte perso, reçoit au moins une plage pour son sujet le mieux classé par les règles 2 à 6. L'équilibre prime sur l'urgence, et les règles 2 à 6 ne départagent que les sujets à égalité sur les précédentes.

**Given** un sujet plus long que le plus grand créneau libre
**When** il est placé
**Then** il prend ce créneau avec une durée réduite et `reduced: true`

**Given** des sujets qui ne tiennent plus dans les créneaux restants
**When** la proposition est calculée
**Then** ils restent hors de la proposition et restent en attente
**And** chaque plage de sujet porte une raison faite d'un code de règle et de paramètres : `client_balance`, `overdue` (`days`), `due_today`, `slack_recent` (`hours`), `priority` (`level`), `age` (`days`)
**And** les règles 4 et 5 lisent des champs optionnels (sujet Slack, priorité) : sans données, elles ne départagent rien
**And** un jeu de données de référence (plusieurs clients, journée chargée), documenté en français, et son plan attendu sont figés par un test (AD-20)
**And** le moteur n'importe ni horloge, ni base, ni HTTP

### Story 4.3 : Ouvrir la proposition du jour

En tant qu'utilisateur,
je veux ouvrir la proposition de plan de ma journée,
afin de voir à 6 h ce que Zoltar me propose et pourquoi (FR-12, FR-14, FR-16, UJ-1).

**Critères d'acceptation :**

**Given** un jour travaillé, aujourd'hui
**When** j'envoie `POST /api/cockpit/days/{date}/open` pour la première fois
**Then** `proposal_opened` est ajouté au flux `day/{date}`, avec, par client, les identifiants des sujets en attente (dénominateur de SM-3). La réponse contient la proposition calculée (calls et plages de sujets, avec leur raison) et les sujets en attente non retenus.

**Given** une journée déjà ouverte
**When** je l'ouvre de nouveau
**Then** aucun événement n'est ajouté, et la proposition est recalculée à partir des données courantes

**Given** un jour non travaillé, une date différente d'aujourd'hui, ou une date de mise en service vide ou postérieure à la date
**When** je tente de l'ouvrir
**Then** la réponse est 409 (`day_off`, `not_today`, `service_not_started`)

**Given** un jour dont le flux `day` n'est pas vide
**When** je tente de le déclarer non travaillé
**Then** la réponse est 409 `day_has_activity` (règle reportée de la story 2.4)
**And** `GET /api/cockpit/days/{date}` renvoie l'état de la journée (`not_opened`, `opened`, `validated`, `reopened`, `closed`) sans écrire d'événement
**And** l'automate du flux `day` est codé une seule fois dans le domaine
**And** la proposition n'est jamais stockée

### Story 4.4 : Ajuster et valider mon plan

En tant qu'utilisateur,
je veux modifier la proposition et la valider,
afin d'avoir un plan du jour qui me convienne (FR-16, UJ-1).

**Critères d'acceptation :**

**Given** une journée ouverte
**When** j'envoie `POST /api/cockpit/days/{date}/validate` avec les plages de sujets ajustées (identifiant, début, fin, durée, indicateur de durée réduite, raison)
**Then** `plan_validated` est ajouté avec toutes les plages : les calls (identifiant, début, fin), lus dans la photo au moment de la validation, et les sujets. La journée passe à `validated`, et l'instant de l'événement horodate la validation (SM-C1).

**Given** un sujet ajouté qui n'était pas dans la proposition
**When** je valide
**Then** il est accepté s'il est en attente, avec la raison `manual_add`

**Given** un sujet retiré de la proposition
**When** je valide
**Then** il reste en attente pour les jours suivants

**Given** un plan sans aucune plage de sujet (journée faite seulement de calls, ou journée vide)
**When** je valide
**Then** la validation est acceptée

**Given** un sujet inconnu, écarté ou non en attente, deux plages de sujets qui se chevauchent, une plage hors des heures de la journée, ou une tentative de modifier un call
**When** je valide
**Then** la réponse est 400 ou 409 avec un code stable, et rien n'est écrit

**Given** un conflit de version sur le flux
**When** je valide
**Then** la réponse est 409 `concurrent_update`
**And** les sujets du plan validé sont « planifiés » pour `TopicState` et sortent des sujets en attente (AD-24)
**And** un plan validé n'est jamais recalculé avec les réglages courants

### Story 4.5 : Voir les changements et rouvrir mon plan

En tant qu'utilisateur,
je veux être averti quand la synchronisation touche mon plan validé, et pouvoir le rouvrir,
afin de garder un plan juste sans que Zoltar le modifie à ma place (FR-16, NFR-3).

**Critères d'acceptation :**

**Given** un plan validé, puis une synchro qui ajoute un call chevauchant une plage de sujet
**When** j'appelle `GET /api/cockpit/days/{date}`
**Then** le plan validé est renvoyé tel quel, avec une liste `changes` calculée à la lecture, qui contient `new_call_overlap` (le call et la plage touchée)

**Given** un sujet planifié qui n'est plus valide (écarté, ou plus tard clos à la source)
**When** je lis la journée
**Then** `changes` contient `topic_no_longer_pending` pour ce sujet

**Given** un plan validé
**When** j'envoie `POST /api/cockpit/days/{date}/reopen`
**Then** `plan_reopened` est ajouté, et une nouvelle proposition, partant du plan validé et des données courantes, est renvoyée pour ajustement

**Given** une journée rouverte
**When** je valide de nouveau
**Then** un nouveau `plan_validated` remplace le plan courant
**And** une synchro ne modifie jamais le plan validé
**And** aucun changement n'est stocké : tout est recalculé à la lecture

## Epic 5 : Le bilan du soir et le journal

Je marque les sujets traités, je signale un sujet découvert en retard, j'ajoute des imprévus et je clôture. Zoltar m'impose la clôture des journées oubliées, je consulte le journal et je mesure mon usage. À la fin de cet epic, le cycle plan et bilan est complet par l'API.

### Story 5.1 : Marquer les sujets traités

En tant qu'utilisateur,
je veux marquer au bilan les sujets planifiés sur lesquels j'ai travaillé, et corriger un marquage erroné,
afin que Zoltar sache ce qui est fait et ce qui revient (FR-17, UJ-3).

**Critères d'acceptation :**

**Given** une journée `validated`
**When** j'envoie `POST /api/cockpit/days/{date}/topics/{id}/handle` pour un sujet du dernier plan validé
**Then** `topic_handled` est ajouté

**Given** une journée qui n'est pas `validated` (ouverte, rouverte ou close), ou un sujet absent du dernier plan validé
**When** je marque le sujet
**Then** la réponse est 409 avec un code stable

**Given** un sujet marqué traité, dans une journée non close
**When** j'envoie `POST /api/cockpit/days/{date}/topics/{id}/unhandle`
**Then** `topic_handled_withdrawn` est ajouté, et le sujet redevient simplement planifié

**Given** un sujet non marqué
**When** je retire son marquage
**Then** la réponse est 409 `topic_not_handled`

**Given** une réouverture puis une nouvelle validation
**When** le nouveau plan ne contient plus un sujet marqué traité
**Then** la validation est refusée (409 `handled_topic_removed`)

**And** `GET /api/cockpit/days/{date}` indique, pour chaque plage de sujet, si elle est marquée
**And** AD-4 de l'ossature d'architecture est amendée : le flux `day` gagne `topic_handled_withdrawn` (correction par compensation)

### Story 5.2 : Signaler un retard découvert et ajouter des imprévus

En tant qu'utilisateur,
je veux signaler un sujet découvert en retard et noter ce que j'ai fait sans l'avoir prévu,
afin que le journal reflète ma vraie journée (FR-18, FR-19).

**Critères d'acceptation :**

**Given** une journée non close, quel que soit son état, même jamais ouverte
**When** j'envoie `POST /api/cockpit/days/{date}/found-late` avec un `topic_id` connu, ou bien un `client_id` et un libellé
**Then** `topic_found_late` est ajouté. Il ne porte que des identifiants : le libellé éventuel va dans `cockpit.labels`, dans la même transaction.

**Given** une journée non close
**When** j'envoie `POST /api/cockpit/days/{date}/unplanned` avec un `client_id` (ou le contexte perso) et un libellé court
**Then** `unplanned_added` est ajouté, avec l'identifiant du libellé

**Given** une journée close, une date future, un client inconnu, ou un libellé vide ou de plus de 200 caractères
**When** j'envoie l'une de ces commandes
**Then** la réponse est 400 ou 409 avec un code stable, et rien n'est écrit

### Story 5.3 : Clôturer la journée

En tant qu'utilisateur,
je veux clôturer ma journée en validant le bilan,
afin que tout ce qui n'est pas fait revienne au jour suivant sans effort (FR-17, FR-20).

**Critères d'acceptation :**

**Given** une journée non close, aujourd'hui ou passée
**When** j'envoie `POST /api/cockpit/days/{date}/close`
**Then** `day_closed` est ajouté, sur le dernier plan validé s'il existe, et la journée est figée

**Given** une journée jamais ouverte
**When** je la clôture
**Then** la clôture est acceptée (transition directe vers `closed`)

**Given** une journée close
**When** j'envoie n'importe quelle commande sur elle
**Then** la réponse est 409 `day_closed`

**Given** un sujet planifié non marqué traité, dans une journée close
**When** `TopicState` l'évalue
**Then** il est « reporté » et redevient en attente pour le prochain jour travaillé à venir, calculé à partir du jour courant, même si la journée close est passée

**Given** un sujet manuel traité, dans une journée close
**When** `TopicState` l'évalue
**Then** il est « traité » et n'est plus jamais proposé
**And** « reporté » n'est jamais stocké (AD-4)
**And** une date future est refusée (409 `day_in_future`)

### Story 5.4 : Imposer la clôture des journées oubliées

En tant qu'utilisateur,
je veux que Zoltar m'oblige à clôturer les journées oubliées avant de me proposer un plan,
afin que rien ne se perde entre deux journées (FR-21).

**Critères d'acceptation :**

**Given** la projection `open_days`
**When** j'appelle `GET /api/cockpit/days/pending-close`
**Then** j'obtiens les jours travaillés non clos, de la date de mise en service jusqu'à hier, du plus ancien au plus récent

**Given** au moins une journée travaillée antérieure non close
**When** j'ouvre ou je valide aujourd'hui
**Then** la réponse est 409 `previous_days_not_closed`, avec la liste des dates

**Given** toutes les journées antérieures closes
**When** j'ouvre aujourd'hui
**Then** l'ouverture réussit (FR-20)
**And** les règles entre flux sont vérifiées par la commande, dans une transaction qui prend le verrou consultatif `day-sequence`, jamais par le front
**And** les jours non travaillés et les jours antérieurs à la mise en service ne sont jamais exigés, et rien n'est exigé tant que la date de mise en service est vide
**And** un test couvre une clôture concurrente avec une ouverture

### Story 5.5 : Consulter le journal

En tant qu'utilisateur,
je veux consulter mes bilans sur une période, filtrés par client,
afin de garder la trace de ce que j'ai fait pour chaque client, en vue de la facturation (FR-23, FR-24).

**Critères d'acceptation :**

**Given** des journées closes
**When** j'appelle `GET /api/cockpit/journal?from=&to=&client_id=`
**Then** chaque jour clos de l'intervalle apparaît, groupé par client, avec ses sujets traités, ses sujets reportés, ses sujets découverts en retard et ses imprévus
**And** pour chaque élément, seuls la référence, le titre et le client sont renvoyés, lus dans `labels` (et plus tard `topic_refs`), jamais de contenu
**And** le client d'un élément est celui qui a été figé au moment de l'événement, et un client retiré garde son nom dans le journal
**And** le journal est servi par des projections construites à partir des seuls événements, couvertes par `rebuild-projections`
**And** un intervalle de plus de 366 jours, ou mal formé, est refusé (400)

### Story 5.6 : Mesurer mon usage

En tant qu'utilisateur,
je veux voir les mesures de succès de la brique sur un mois,
afin de savoir si le cockpit tient sa promesse (SM-1 à SM-4, SM-C1).

**Critères d'acceptation :**

**Given** un mois
**When** j'appelle `GET /api/cockpit/metrics?month=AAAA-MM`
**Then** j'obtiens, calculé uniquement à partir des événements :
- SM-1 : les matins ouverts sur les jours travaillés ;
- SM-2 : le nombre de sujets découverts en retard ;
- SM-3 : par semaine, les clients qui avaient des sujets en attente (d'après `proposal_opened`) et ceux qui ont eu au moins un sujet traité ;
- SM-4 : les journées closes le soir même ;
- SM-C1 : la durée entre l'ouverture et la première validation, par jour.
**And** aucune donnée de mesure n'est stockée hors des événements

## Epic 6 : Interface du cockpit

Je fais tout cela dans mon navigateur. L'epic livre d'abord le socle du front embarqué. Les stories d'écran sont détaillées à partir des pages conçues avec Claude Design, que l'utilisateur fournira : aucun écran métier n'est inventé avant.

### Story 6.1 : Socle du front embarqué

En tant qu'utilisateur,
je veux que Zoltar serve une application web depuis la même image que l'API,
afin d'utiliser le cockpit dans mon navigateur sans un deuxième artefact à déployer (AD-13, AD-27).

**Critères d'acceptation :**

**Given** le projet `web/` (React 19.3.1, TypeScript 6.0.3, Vite 8.4.1, React Router 8.5.3 en mode données)
**When** je construis l'image
**Then** une étape `node:26.14.0` épinglée par digest lance `npm ci` puis `npm run build`, et le `web/dist` produit est copié avant `go build`
**And** le paquet Go `web` embarque `dist` (`//go:embed all:dist`), et un `web/dist/index.html` de remplacement est commité pour que `go vet`, les tests et le lint passent sans build du front

**Given** l'api lancée
**When** je demande un chemin hors de `/api` et des routes techniques
**Then** `index.html` est servi, et les fichiers statiques sont servis avec les bons types MIME
**And** `scripts/ci.sh web` lance `tsc --noEmit`, ESLint, Vitest puis `vite build` dans l'image Node lue dans le Dockerfile ; il s'ajoute à `make check` et à un stage Jenkins
**And** un seul module client d'API (`fetch`) ajoute `X-Zoltar-Request: 1` aux écritures et traduit `{"error":{…}}`
**And** les réponses de la SPA portent `Content-Security-Policy: default-src 'self'` (sans script inline), `frame-ancestors 'none'`, `X-Content-Type-Options: nosniff` et `Referrer-Policy: no-referrer`
**And** une règle ESLint interdit `dangerouslySetInnerHTML`, et un utilitaire unique ne rend un lien que si son schéma est `http` ou `https`
**And** une ADR « build du front embarqué » amende ADR-0001 et ADR-0002, et le `CLAUDE.md` est mis à jour
**And** la page servie se limite à une coquille : redirection vers la connexion si `GET /api/me` répond 401, sinon une page vide

### Story 6.2 : Écran de connexion et de déconnexion (à détailler)

À détailler à partir des pages Claude Design. API utilisée : story 1.4.

### Story 6.3 : Écran d'administration (à détailler)

Clients, sources, connexion OAuth, interrupteur et flags. À détailler à partir des pages Claude Design. API utilisée : stories 1.5, 1.6 et 2.1.

### Story 6.4 : Cockpit du matin (à détailler)

Calls, avertissement des sources en échec, proposition avec ses raisons, ajustement, validation, changements, réouverture, journées à clôturer d'abord. La phrase française de chaque raison est rendue à un seul endroit du front (AD-20). À détailler à partir des pages Claude Design. API utilisée : stories 2.6, 2.7, 4.3 à 4.5 et 5.4.

### Story 6.5 : Sujets par client et synchro à la demande (à détailler)

Vue par client, création et écartement d'un sujet manuel, synchro à la demande. À détailler à partir des pages Claude Design. API utilisée : stories 2.3 et 3.1 à 3.3.

### Story 6.6 : Bilan du soir (à détailler)

Marquage et annulation, découvert en retard, imprévus, clôture. À détailler à partir des pages Claude Design. API utilisée : stories 5.1 à 5.3.

### Story 6.7 : Journal et mesures (à détailler)

À détailler à partir des pages Claude Design. API utilisée : stories 5.5 et 5.6.

### Story 6.8 : Réglages et jours non travaillés (à détailler)

À détailler à partir des pages Claude Design. API utilisée : stories 2.4 et 4.1.

## Epic 7 : Agendas des clients

Je vois les calls de chaque client : Google Workspace, Microsoft 365 et ICS. Chaque connecteur est derrière son propre flag de source, désactivé à la création. Il ne passe en prod qu'après une fiche R1 (droits demandés, accord administrateur, clause du contrat, décision), rangée dans `docs/r1/` sous un alias de client, jamais sous le nom réel. En staging, seuls des comptes de test sont connectés (NFR-9). Les trois stories sont indépendantes entre elles.

### Story 7.1 : Agenda Google d'un client

En tant qu'utilisateur,
je veux rattacher l'agenda Google Workspace d'un client,
afin de voir ses calls à côté des miens (FR-2, FR-6).

**Critères d'acceptation :**

**Given** un client et une source `google_calendar` qui lui est rattachée
**When** je la connecte par OAuth
**Then** le connecteur de l'epic 2 est réutilisé tel quel, et ses calls portent le `client_id` de la source

**Given** un compte qui donne accès à plusieurs agendas
**When** je configure la source
**Then** je choisis l'identifiant de l'agenda à lire (`primary` par défaut)

**Given** plusieurs sources d'agenda pour un même client ou pour des clients différents
**When** je liste les calls du jour
**Then** ils sont fusionnés dans l'ordre chronologique, et les conflits entre sources sont signalés

**Given** un tenant qui exige l'accord d'un administrateur
**When** l'OAuth ou la lecture échoue
**Then** la source est en échec (`access_denied`), sans affecter les autres sources
**And** la fiche R1 du client est rédigée dans `docs/r1/`, sous un alias

### Story 7.2 : Agenda Microsoft 365

En tant qu'utilisateur,
je veux rattacher un agenda Microsoft 365,
afin de voir les calls des clients qui utilisent Outlook (FR-2, FR-6).

**Critères d'acceptation :**

**Given** une source `microsoft_calendar`, et le client OAuth Microsoft (variables requises à partir de cette release)
**When** je la connecte
**Then** seuls le droit délégué `Calendars.Read` et `offline_access` sont demandés, et le jeton est chiffré comme dans la story 2.1

**Given** une lecture réussie par Graph `calendarView` sur l'intervalle UTC
**When** la photo est écrite
**Then** les champs correspondent au type `Call` : `responseStatus` devient `MyResponse`, `onlineMeeting.joinUrl` devient `JoinURL`, `isAllDay` devient `AllDay`. Les heures sont demandées en UTC, et l'identifiant externe est l'id de l'occurrence.

**Given** une réponse paginée (`@odata.nextLink`)
**When** le connecteur lit la source
**Then** toutes les pages sont lues avant d'écrire la photo (lecture complète, AD-10)

**Given** un refus de consentement par l'administrateur du tenant, ou un 401 ou 403
**When** la source est traitée
**Then** elle est en échec (`access_denied` ou `token_expired`)
**And** le connecteur est derrière le flag `source_microsoft_calendar`, n'utilise que `net/http`, et est testé contre un faux serveur Graph
**And** la fiche R1 est rédigée dans `docs/r1/`, sous un alias

### Story 7.3 : Agenda ICS publié

En tant qu'utilisateur,
je veux rattacher l'agenda ICS publié par un client,
afin de voir ses calls même quand l'accès direct m'est refusé (FR-2, R1, repli).

**Critères d'acceptation :**

**Given** une source `ics_calendar`
**When** je saisis son URL
**Then** l'URL est traitée comme un secret : chiffrée comme un jeton, jamais renvoyée en entier par l'API ni journalisée, et seul le schéma `https` est accepté

**Given** une lecture réussie
**When** le flux ICS est analysé
**Then** sont gérés les événements simples et toute-la-journée, les fuseaux `TZID`, les récurrences `RRULE` développées sur l'intervalle lu, les exceptions (`EXDATE`, `RECURRENCE-ID`) et les annulations (`STATUS:CANCELLED`). Le résultat est une photo de `Call`, dont l'identifiant externe est `UID` + date de l'occurrence.

**Given** un flux de plus de 5 Mo, un format invalide ou une URL injoignable
**When** la source est traitée
**Then** elle est en échec (`unreachable`, ou `access_denied` sur 401 ou 403), et la photo est conservée
**And** `MyResponse` reste vide, faute de pouvoir lire de façon fiable ma participation dans un ICS
**And** toute URL dont la résolution DNS vise une adresse de boucle locale, privée ou de lien local est refusée, y compris après une redirection (anti-SSRF)
**And** la story compare un analyseur maison (sous-ensemble utile de la RFC 5545) et une bibliothèque, et justifie le choix
**And** le connecteur est derrière le flag `source_ics_calendar`, et la fiche R1 est rédigée dans `docs/r1/`, sous un alias

## Epic 8 : Tickets des clients

Les tickets Jira et Linear qui me sont assignés deviennent des sujets qualifiés et estimés. Un ticket fermé passe « clos à la source » et est signalé sur le plan du jour. Un ticket traité revient tant qu'il est ouvert.

Pendant la migration Jira → Linear (R3), un même ticket peut exister dans les deux outils et apparaître deux fois. Il n'est pas dédoublonné : aucun identifiant commun n'est fiable, et AD-11 interdit toute règle fondée sur le texte. L'écartement reste réservé aux sujets Slack et manuels (FR-11). À revoir au début de la migration.

### Story 8.1 : Connecteur Jira

En tant qu'utilisateur,
je veux que Zoltar lise les tickets Jira qui me sont assignés,
afin que les tickets d'un client arrivent dans le cockpit (FR-2, FR-7).

**Critères d'acceptation :**

**Given** une source `jira` avec un accès en lecture seule (OAuth 2.0 avec `read:jira-work`, ou jeton d'API à droits limités ; le choix est justifié dans la story, et un jeton classique non limité est refusé au nom de NFR-2)
**When** la synchro la lit
**Then** elle interroge `assignee = currentUser() AND statusCategory != Done` en ne demandant que les champs utiles, lit toutes les pages, puis remplace la photo de tickets
**And** chaque `Ticket` respecte AD-25 : l'identifiant externe est l'id numérique, la clé (`SC-589`) va dans `Ref`, la priorité est normalisée (`urgent`, `high`, `medium`, `low`, `none`) par une table de correspondance documentée, l'échéance devient une date civile, `timeoriginalestimate` est converti en minutes et les points sont ignorés

**Given** un 401, un 403 ou un site injoignable
**When** la source est traitée
**Then** elle est en échec, et la photo est conservée
**And** le connecteur n'a aucune méthode d'écriture, n'utilise que `net/http`, et est testé contre un faux serveur
**And** l'URL du site Jira, et toute URL dont la résolution DNS vise une adresse de boucle locale, privée ou de lien local est refusée, y compris après une redirection (anti-SSRF)
**And** il est derrière le flag `source_jira`, et la fiche R1 est rédigée dans `docs/r1/`, sous un alias

### Story 8.2 : Les tickets deviennent des sujets

En tant qu'utilisateur,
je veux que mes tickets ouverts deviennent des sujets qualifiés, proposés et suivis jusqu'à leur fermeture,
afin qu'aucun ticket d'un client ne m'échappe (FR-7, FR-15, FR-16, FR-17).

**Critères d'acceptation :**

**Given** un ticket présent dans une photo réussie
**When** `TopicState` l'évalue
**Then** il est en attente (sauf s'il est planifié ou traité aujourd'hui), avec la qualification `overdue` (nombre de jours), `due_today` ou `assigned`, calculée à la lecture

**Given** un ticket absent de la dernière photo réussie de sa source
**When** `TopicState` l'évalue
**Then** il est « clos à la source » et n'est plus candidat

**Given** une source en échec
**When** ses tickets sont évalués
**Then** ils gardent leur dernier état connu, avec la marque « source en échec », et ne passent jamais « clos à la source » à tort

**Given** un ticket traité au bilan, toujours ouvert et assigné
**When** arrive le prochain jour travaillé à venir
**Then** il redevient candidat (FR-17)

**Given** un sujet issu d'un ticket
**When** j'envoie `POST /api/cockpit/topics/{id}/dismiss`
**Then** la réponse est 409 `topic_not_dismissable`, et rien n'est écrit (FR-11 réserve l'écartement aux sujets Slack et manuels)

**Given** un ticket planifié qui passe clos à la source
**When** je lis la journée
**Then** `changes` contient `topic_no_longer_pending` (FR-16)
**And** au premier événement qui cite un ticket, une seule fonction écrit sa ligne dans `cockpit.topic_refs` (référence, titre, client figé, lien), dans la même transaction. La ligne n'est ensuite mise à jour qu'à partir d'une photo réussie, et n'est jamais vidée par l'absence du ticket.
**And** les tickets alimentent la proposition (règle 5 sur la priorité, durée tirée de l'estimation pour FR-15), la vue par client et le journal, avec leur référence
**And** `rebuild-projections` ne touche pas `topic_refs`

### Story 8.3 : Connecteur Linear

En tant qu'utilisateur,
je veux que Zoltar lise les tickets Linear qui me sont assignés,
afin de suivre aussi le client 2 pendant sa migration de Jira vers Linear (FR-2, FR-7, R3).

**Critères d'acceptation :**

**Given** une source `linear` avec un accès en lecture seule (OAuth avec le droit `read`, ou clé personnelle limitée à la lecture ; le choix est justifié)
**When** la synchro la lit
**Then** une requête GraphQL lit les tickets qui me sont assignés dont l'état n'est ni `completed` ni `canceled`, toutes pages comprises, puis la photo est remplacée
**And** l'identifiant externe est l'UUID, et l'identifiant lisible va dans `Ref`
**And** la priorité est normalisée : 1 → `urgent`, 2 → `high`, 3 → `medium`, 4 → `low`, 0 → `none`
**And** `dueDate` devient l'échéance, et l'estimation en points laisse `EstimateMinutes` vide

**Given** un client avec une source Jira et une source Linear
**When** les deux sont lues
**Then** leurs tickets coexistent comme sujets distincts, rattachés au même client (FR-2, R3)
**And** le connecteur est derrière le flag `source_linear`, est testé contre un faux serveur, et sa fiche R1 est rédigée dans `docs/r1/`, sous un alias

## Epic 9 : Sujets Slack

Les messages racine du canal déclaré deviennent des sujets, que je peux écarter. L'epic dépend en partie de Q1 (espace Slack du canal `tech-support`, public ou privé). Par minimisation (NFR-6), l'auteur d'un message est stocké par son seul identifiant Slack, sans droit `users:read`.

### Story 9.1 : Connecteur Slack

En tant qu'utilisateur,
je veux que Zoltar lise les messages racine du canal déclaré pour un client,
afin que les demandes du canal `tech-support` arrivent dans le cockpit (FR-2, FR-8).

**Critères d'acceptation :**

**Given** une source `slack_channel` avec l'identifiant du canal
**When** je la connecte par OAuth
**Then** seul `channels:history` est demandé, ou `groups:history` si le canal est privé (Q1), et jamais `users:read`

**Given** une lecture réussie
**When** le connecteur lit `conversations.history` depuis la dernière lecture réussie (`oldest`), toutes pages comprises
**Then** la photo ne contient que les messages racine : les réponses en fil et les messages système (`subtype`) sont exclus

**Given** une source Slack jamais lue avec succès
**When** elle est lue pour la première fois
**Then** seuls les messages des 7 derniers jours sont lus (constante documentée), pour ne pas transformer tout l'historique du canal en sujets
**And** chaque `SlackMessage` respecte AD-25 : l'identifiant externe est `channel_id` + `ts`, `Excerpt` est tronqué par le connecteur à 280 caractères, `URL` est le lien vers le message, et `Author` est l'identifiant Slack de l'auteur

**Given** une limite de débit (429)
**When** la source est traitée
**Then** le connecteur respecte `Retry-After` dans le temps imparti, ou met la source en échec `unreachable` sans écrire de photo partielle
**And** la story vérifie et consigne dans la fiche R1 (`docs/r1/`, sous un alias) le mode d'installation de l'app chez le client et les limites de débit qui s'appliquent réellement à `conversations.history`
**And** FR-8 est amendée dans le PRD : l'auteur est l'identifiant Slack (minimisation)
**And** le connecteur est derrière le flag `source_slack`, n'a aucune méthode d'écriture, et est testé contre un faux serveur

### Story 9.2 : Les messages Slack deviennent des sujets

En tant qu'utilisateur,
je veux que chaque nouveau message racine devienne un sujet, que je peux traiter ou écarter,
afin de ne manquer aucune demande sans être noyé sous le canal (FR-8, FR-11, FR-13).

**Critères d'acceptation :**

**Given** une synchro qui lit de nouveaux messages racine
**When** le noyau appelle `AfterSync` du cockpit
**Then** un `topic_discovered` (identifiant seul) est ajouté pour chaque message dont le flux `topic` est vide, et sa ligne `topic_refs` est écrite dans la même transaction (AD-7)

**Given** un sujet Slack déjà découvert
**When** une synchro le relit
**Then** aucun nouvel événement n'est ajouté

**Given** un sujet Slack absent des photos suivantes
**When** `TopicState` l'évalue
**Then** il reste en attente : il n'est jamais clos à la source, et ne sort que s'il est traité ou écarté

**Given** un sujet Slack
**When** j'envoie `POST /api/cockpit/topics/{id}/dismiss`
**Then** il est écarté et ne revient plus (FR-11)
**And** un sujet Slack de moins de 24 h active la règle 4 (`slack_recent`, `hours`)
**And** un sujet Slack traité n'est plus proposé (FR-17)
**And** une erreur dans `AfterSync` est journalisée, sans contenu, et n'annule pas la photo déjà écrite

## Epic 10 : Effacer un client

J'efface définitivement les données d'un client (AD-26). L'epic est bloqué par Q4.

### Story 10.1 : Effacer définitivement un client

En tant qu'utilisateur,
je veux effacer toutes les données d'un client qui l'exige,
afin de respecter mes engagements contractuels (R1, NFR-6, Q4).

**Critères d'acceptation :**

**Given** Q4 tranchée (délai de conservation et périmètre de l'effacement), avec sa politique consignée dans le PRD
**When** la story démarre
**Then** les critères ci-dessous sont confirmés ou ajustés selon cette politique. La story est bloquée tant que Q4 n'est pas tranchée.

**Given** le port `ClientEraser`, déclaré par le paquet public du noyau, implémenté par chaque brique et enregistré par `cmd`, sur le modèle de `SyncConsumer`
**When** les tests d'architecture tournent
**Then** le noyau n'importe aucune brique et ne touche jamais le schéma `cockpit`, et AD-23 est amendée dans l'ossature d'architecture pour déclarer ce port

**Given** un client retiré
**When** j'envoie `POST /api/admin/clients/{id}/erase` avec le nom du client en écho comme confirmation
**Then** le noyau supprime ses photos, ses sources et ses jetons, puis appelle `ClientEraser` de chaque brique enregistrée (le cockpit supprime ses `topic_refs` et ses `labels`), et le nom du client est remplacé par un libellé neutre

**Given** un client actif
**When** je tente de l'effacer
**Then** la réponse est 409 `client_not_retired`

**Given** le contexte perso
**When** je tente de l'effacer
**Then** la réponse est 409 `personal_context_immutable`
**And** les événements restent intacts : le journal et les mesures continuent de fonctionner, avec le libellé neutre à la place des titres effacés
**And** `rebuild-projections` reste équivalent après un effacement
**And** l'effacement est irréversible et journalisé (identifiant et instant, sans nom)
