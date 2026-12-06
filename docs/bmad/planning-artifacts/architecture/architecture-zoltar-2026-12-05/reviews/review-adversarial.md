---
type: review
lens: adversarial
target: ../ARCHITECTURE-SPINE.md
context: [../../../prds/prd-zoltar-2026-12-05/prd.md, ../.memlog.md]
created: '2026-12-05'
---

# Revue adversariale de l'ossature — Zoltar, brique 1

## Consigne

Attaquer l'ossature en adversaire. Construire deux unités du niveau inférieur (epics ou stories) qui respectent chaque AD à la lettre, mais dont les constructions sont incompatibles : formes de données partagées qui divergent, deux propriétaires pour une même entité, chemins de mutation d'état en conflit. Chaque paire trouvée est un trou à fermer par un AD nouveau ou resserré.

## Verdict

L'ossature est solide sur ce qu'elle tranche : sens des dépendances, frontière des schémas, périmètre de l'event sourcing, chemin d'écriture, sécurité des contenus. En revanche, elle laisse ouvertes presque toutes les **coutures** : entre le noyau et le cockpit (API publique, jour travaillé, besoin des sources), entre les flux (`day` J et J+1, `day` et `calendar`), et entre les événements et les données qu'ils ne contiennent pas (`topic_refs`, état « en attente »). Quinze paires conformes mais incompatibles ont été construites. Trois sont **bloquantes** : deux viennent de contradictions internes à l'ossature (T1, T2), la troisième d'une règle trop vague pour être implémentée deux fois à l'identique (T3). Il faut les fermer avant de découper les epics.

## Synthèse

| # | Trou | Unités en conflit | Gravité | AD touché |
| --- | --- | --- | --- | --- |
| T1 | Brique éteinte = écran d'admin inaccessible : impossible de la rallumer | interrupteur et flags × écran d'admin | Critique | AD-17, AD-10 → AD-22 nouveau |
| T2 | La synchro du noyau doit lire le flux `calendar` du cockpit, ce que AD-1 et AD-2 interdisent | synchro planifiée × jours non travaillés | Critique | AD-15, AD-10 → AD-23 nouveau |
| T3 | Encodage de l'identité d'un sujet issu d'une source non fixé | connecteur Jira × écarter un sujet / journal | Critique | AD-9 resserré |
| T4 | « Photo écrasée » : source en échec ou Slack incrémental = sujets faussement clos ou disparus | connecteur Slack × sujets en attente ; connecteur Jira × signalement du plan | Élevée | AD-10, AD-4 resserrés |
| T5 | `topic_refs` : qui écrit, quand, quel titre ; hors du chemin d'AD-7 | ajustement et validation × clôture × sujets manuels | Élevée | AD-6, AD-7 resserrés |
| T6 | L'état « en attente » est calculé à deux endroits, avec deux définitions de « prochain jour travaillé » | proposition de plan × bilan × vue par client | Élevée | AD-24 nouveau |
| T7 | Cycle de vie de la Journée et règles entre flux non garantis | ajustement × bilan × clôture imposée × jours non travaillés | Élevée | AD-5 resserré |
| T8 | Flux de connexion OAuth des sources : route, jetons, client OAuth partagé avec la connexion | connexion OAuth × connecteur Jira/Slack × session | Élevée | AD-17, AD-18 resserrés |
| T9 | Forme de l'API publique du noyau (types, fuseau, filtrage, unités) | tranche fine agenda × connecteur Jira/Linear × moteur de plan | Moyenne | AD-12 resserré, AD-25 nouveau |
| T10 | Règles configurables et durée par défaut : aucun propriétaire | proposition de plan × écran d'admin | Moyenne | AD-4, AD-17 resserrés |
| T11 | Synchro à la demande pendant `sync` : retour, durée, arrêt, verrou | synchro à la demande × synchro planifiée | Moyenne | AD-15 resserré |
| T12 | Sessions : stockage et clé non fixés | connexion Google × écran d'admin / OAuth des sources | Moyenne | AD-16, AD-18 resserrés |
| T13 | Flags lus par le front ou par l'api, portée sur la synchro | tranche fine × interrupteur et flags × synchro | Moyenne | AD-17 resserré |
| T14 | Forme du client : contexte perso, client retiré, journal | sujets manuels × imprévus × journal × admin | Moyenne | AD-26 nouveau |
| T15 | Forme de `plan_validated`, ouvertures répétées, vocabulaire du memlog | ajustement × bilan × mesure SM-C1 | Faible | AD-8, AD-20 resserrés |

---

## T1 — Brique éteinte, admin inaccessible [Critique]

**Unités.** U1 « interrupteur et flags » (FR-25). U2 « écran d'administration » (FR-1, FR-2, FR-22, FR-26).

**Divergence conforme aux AD.**
- AD-17 place l'écran d'admin **dans le cockpit** et l'interrupteur dans le même écran.
- U1 lit FR-25 (« brique éteinte : le cockpit est inaccessible ») et AD-17, et applique un middleware à toutes les routes du module `cockpit`, admin comprise. C'est conforme.
- U2 monte l'admin sous `/api/admin/...` dans l'adaptateur HTTP du cockpit, comme le dit la table de correspondance (« écran d'admin du cockpit »). C'est conforme.
- Résultat : une fois l'interrupteur basculé, plus aucune route ne permet de le rebasculer. FR-25 (« la rallumer ne demande que de basculer l'interrupteur ») devient impossible sans accès direct à la base, ce que CLAUDE.md et l'esprit d'AD-17 interdisent.
- Variante : U2 décide au contraire que l'admin échappe à l'interrupteur, mais rien ne dit où vit son code. Le noyau n'a pas d'adaptateur HTTP dans l'ossature (le diagramme ne montre qu'une « API publique Go »).

**AD nouveau proposé — AD-22, Administration hors des briques.**
> - L'administration (clients, sources, connexion OAuth, interrupteur, flags, jours non travaillés) est servie par un adaptateur HTTP du **noyau**, sous `/api/admin`, et par un écran `web/admin` distinct des écrans des briques.
> - L'interrupteur d'une brique ne coupe que les routes de cette brique (`/api/<brique>/...`) et les lectures de sources faites pour elle. Il ne coupe jamais `/api/admin`, ni la session.
> - Les jours non travaillés, qui vivent dans le flux `calendar` du cockpit, sont déclarés par une route du cockpit. Quand la brique est éteinte, l'écran d'admin indique que cette déclaration est indisponible.

---

## T2 — Le jour travaillé et le besoin des sources traversent la frontière à l'envers [Critique]

**Unités.** U1 « synchro planifiée » (FR-3, FR-22). U2 « jours non travaillés » (FR-22).

**Divergence conforme aux AD.**
- AD-15 : « `sync` décide seule si le jour est travaillé (**flux `calendar`**) ». AD-5 : le flux `calendar` est un flux du **cockpit**. AD-1 : `noyau` ne dépend d'aucune brique. AD-2 : aucun module ne lit le schéma d'un autre.
- U1 met la synchro dans le noyau (table de correspondance : « F2 → `noyau` (synchro) »). Pour obéir à AD-15 sans violer AD-1/AD-2, elle place la décision dans `cmd/zoltar-api sync`, qui peut importer les deux modules. La synchro à la demande (dans `serve`) appelle directement `noyau.Sync()` : elle saute donc la vérification du jour.
- U2 expose `cockpit.IsWorkday(date)` et attend que *toutes* les synchros l'appellent. Un week-end, la synchro à la demande de U1 lit les sources alors que U2 croit l'avoir empêché, ou inversement : si U1 avait mis la vérification dans le code commun, le bouton « synchroniser » ne ferait rien le samedi (FR-4 dit « à tout moment »).
- Même trou pour AD-10 : « le noyau ne lit une source que si au moins un module actif en a besoin ». Le noyau ne connaît pas ses briques. Une unité code une table `noyau.source_consumers`, une autre se contente de l'interrupteur global du cockpit. Les deux sont conformes.

**AD nouveau proposé — AD-23, Ports du noyau implémentés par les briques.**
> - Le noyau déclare, dans son paquet public, une interface `SyncConsumer` : `Name() string`, `Enabled(ctx) bool`, `WantsScheduledSync(ctx, date civile) (bool, error)`, `NeededSources(ctx) ([]SourceID, error)`.
> - Chaque brique l'implémente. `cmd/zoltar-api` les enregistre auprès du noyau au démarrage (composition), sans import du noyau vers la brique.
> - La synchro planifiée lit une source si et seulement si au moins un consommateur activé la demande **et** accepte la date. La synchro à la demande ignore `WantsScheduledSync` et ne consulte que `Enabled` et `NeededSources`.
> - AD-15 est corrigé : « `sync` demande aux consommateurs enregistrés si la date est à synchroniser » remplace « `sync` décide seule (flux `calendar`) ».

---

## T3 — Identité d'un sujet issu d'une source [Critique]

**Unités.** U1 « connecteur Jira » (FR-7). U2 « écarter un sujet » (FR-11) puis U3 « journal » (FR-23).

**Divergence conforme aux AD.**
- AD-9 : le sujet « dérive son identifiant de ce couple » (source, identifiant externe). Aucun encodage n'est fixé. Les conventions disent « Identifiants : UUIDv7 », ce qui ne peut pas s'appliquer à un identifiant dérivé.
- U1 renvoie `ItemID{SourceID uuid, ExternalID string}` et prend pour `ExternalID` la **clé** Jira (`SC-589`).
- U2 code la clé du flux `topic` en `"<sourceUUID>:<externalID>"` (texte), U3 code la clé de `topic_refs` en UUIDv5 du même couple. Les deux tables ne se joignent plus.
- Fuite d'AD-6 : avec l'encodage texte de U2, la référence `SC-589` se retrouve dans la clé du flux, donc dans des événements immuables. Effacer le client (AD-6) ne l'efface pas.
- Stabilité : une clé Jira change quand le ticket change de projet, alors que l'id numérique ne change pas. Pour Google, un événement récurrent a un `id` par occurrence et un `iCalUID` commun. Pour Slack, `ts` n'est unique que dans un canal. Supprimer et recréer une source (nouveau `SourceID`) produit de nouveaux sujets : un sujet Slack écarté (FR-11) revient.

**AD resserré — AD-9, Identité des sujets.**
> - L'identifiant externe est l'identifiant **stable et opaque** fourni par l'outil (Jira : id numérique ; Linear : UUID ; Slack : `channel_id` + `ts` ; Google/Microsoft : id de l'occurrence), jamais une clé lisible. La référence lisible (`SC-589`) est un champ de la photo.
> - L'identifiant d'un sujet issu d'une source est un **UUIDv5** calculé par une seule fonction du paquet public du noyau, `noyau.ItemTopicID(sourceID, externalID)`, avec un espace de noms constant versionné dans le code.
> - Cet UUID est la clé du flux `topic`, de `topic_refs`, des plages de `plan_validated` et de toute projection. Aucune autre représentation du couple ne circule.
> - Une source garde son `SourceID` tant qu'elle n'est pas supprimée. La reconnecter (nouveau jeton) ne change pas son identifiant.

---

## T4 — Sémantique de la « photo écrasée » [Élevée]

**Unités.** U1 « connecteur Slack » (FR-8) × U2 « vue des sujets en attente » (FR-10). U3 « connecteur Jira » (FR-7) × U4 « signalement sur le plan du jour » (FR-16).

**Divergence conforme aux AD.**
- AD-10 : « une lecture produit une photo normalisée qui **remplace la précédente** ». FR-8 : « chaque message racine **nouveau depuis la dernière synchronisation** devient un sujet ».
- U1 lit les messages depuis la dernière lecture réussie et remplace la photo. Les messages de la veille disparaissent de la photo. U2, qui croise photos et événements (AD-4), ne trouve plus les sujets Slack non traités : ils sortent de FR-10 sans avoir été traités ni écartés. C'est exactement le problème que le cockpit doit régler (SM-2).
- U3, sur une erreur `401`, remplace la photo par une photo vide et note « jeton expiré ». U4 calcule « clos à la source » à la lecture (AD-4) : tous les sujets Jira planifiés de ce client apparaissent clos et, d'après FR-17, sortent des propositions. Une autre implémentation de U3 garde l'ancienne photo en cas d'échec ; elle est tout aussi conforme.
- AD-4 ne distingue pas « absent de la photo » (ticket fermé ou réassigné), « source en échec », « source retirée » et « client retiré ».

**AD resserré — AD-10 et AD-4.**
> - AD-10 : une lecture **en échec ne touche pas la photo** ; elle ne met à jour que l'état de lecture. Seule une lecture complète et réussie remplace la photo d'une source.
> - AD-10 : la photo d'une source de tickets contient les tickets ouverts qui me sont assignés. La photo d'un canal Slack contient les messages racine **d'une fenêtre glissante** (durée configurable, par défaut couvrant au moins le plus ancien sujet Slack encore en attente), pas seulement les nouveaux.
> - AD-4 : « clos à la source » se calcule **uniquement** pour un sujet issu d'un ticket dont la source a une dernière lecture réussie postérieure à la dernière apparition du ticket. Un sujet dont la source est en échec est « source en échec », jamais « clos ».
> - AD-4 : un sujet Slack absent de la photo n'est jamais clos ; il reste en attente jusqu'à être traité ou écarté. Son texte affiché vient de `topic_refs` (T5).

---

## T5 — `topic_refs` : qui écrit, quand, quel titre [Élevée]

**Unités.** U1 « ajustement et validation » (FR-16). U2 « clôture » (FR-20, FR-23). U3 « sujets manuels » (FR-9).

**Divergence conforme aux AD.**
- AD-6 dit **ce que** contient `cockpit.topic_refs` (référence et titre, clé = id du sujet), pas **qui** l'écrit ni **quand**. AD-7 réserve les projections aux projecteurs, mais `topic_refs` est une « table classique », donc hors de cette règle.
- U1 écrit la ligne à la validation du plan, avec le titre lu dans la photo à cet instant. U2 l'écrit (ou la réécrit) à la clôture, avec le titre du moment. Le journal montre l'un ou l'autre selon l'ordre d'exécution. Si le ticket est fermé entre la validation et la clôture, U2 ne trouve plus de titre dans la photo et écrase la ligne avec un titre vide.
- U3 : le titre d'un sujet manuel est une valeur saisie par l'utilisateur, donc autorisée dans l'événement `manual_topic_created` (AD-6). U3 la met dans l'événement **et** dans `topic_refs`. Deux sources de vérité pour le même titre ; effacer le client efface l'une et pas l'autre.
- Un sujet Slack écarté ou en attente n'a pas de ligne, puisque personne ne l'a écrite. FR-10 doit alors lire la photo, qui peut l'avoir perdu (T4).
- La reconstruction (AD-7) ne peut pas recréer `topic_refs`, puisque les événements ne contiennent pas les titres. Un test de reconstruction écrit par une unité qui la traite comme une projection échoue.

**AD resserré — AD-6.**
> - `cockpit.topic_refs` n'est **pas** une projection. Elle est écrite par une seule fonction de l'application, `rememberTopic`, appelée dans la **même transaction** que l'ajout de tout événement qui cite un sujet issu d'une source (`plan_validated`, `topic_handled`, `topic_found_late`, `topic_dismissed`).
> - La ligne contient référence, titre, `client_id` et lien. Elle est insérée si elle n'existe pas, et mise à jour seulement à partir d'une photo réussie ; elle n'est jamais vidée par l'absence du ticket.
> - Le titre d'un sujet manuel et le libellé d'un imprévu vivent **dans l'événement** (saisie de l'utilisateur), jamais dans `topic_refs`.
> - Effacer un client = supprimer ses lignes de `topic_refs` et ses photos. Le test de reconstruction d'AD-7 exclut `topic_refs` explicitement.

---

## T6 — L'état « en attente » a deux propriétaires [Élevée]

**Unités.** U1 « proposition de plan » (FR-12, FR-13). U2 « bilan » (FR-17). U3 « vue par client » (FR-10).

**Divergence conforme aux AD.**
- Aucun AD ne dit où se calcule l'état d'un sujet (en attente, planifié, traité, reporté, écarté, clos). AD-4 dit seulement que « clos » et « en retard » sont calculés à la lecture.
- U1 écrit une fonction `pendingTopics(photos, dayStreams, topicStreams)` dans l'application. U3 construit une projection `topic_status` alimentée par les événements `day` et `topic`. Les deux respectent AD-7.
- Règle FR-17, « un sujet traité issu d'un ticket redevient candidat **dès le prochain jour travaillé à venir** » : U1 compare à l'horloge (« à venir » = après aujourd'hui) ; U3 compare à la date de la journée clôturée (« le jour travaillé suivant cette date »). Quand je clôture lundi le vendredi oublié (FR-21), U3 rend le sujet candidat pour lundi, U1 pour mardi.
- Un sujet planifié aujourd'hui figure-t-il dans les en attente (FR-10) ? U1 dit non, U3 dit oui (il n'est ni traité ni reporté). Le compteur par client diffère entre deux écrans.
- La projection de U3 mélange photos et événements pour être rapide (NFR-12). Elle ne se reconstruit plus à partir des seuls événements (AD-7).

**AD nouveau proposé — AD-24, Un seul calcul de l'état d'un sujet.**
> - L'état d'un sujet est calculé par **une seule fonction pure du domaine** `cockpit`, `TopicState(item?, topicStream, history, today)`, où `history` est la projection `topic_history` (dernière planification, dernier traitement, date de la journée concernée, écarté), reconstruite à partir des seuls événements.
> - Les photos du noyau sont croisées en mémoire, à la lecture (AD-2) ; aucune projection ne copie une donnée de photo.
> - « Prochain jour travaillé à venir » est toujours calculé à partir de `today` (horloge injectée), jamais à partir de la date de la journée clôturée.
> - Un sujet planifié dans une journée validée non clôturée est « planifié » et n'est pas compté parmi les en attente.
> - Proposition, bilan, vue par client et journal appellent tous cette fonction.

---

## T7 — Cycle de vie de la Journée et règles entre flux [Élevée]

**Unités.** U1 « ajustement et validation » (FR-16). U2 « bilan » (FR-17 à FR-19). U3 « clôture imposée » (FR-21). U4 « jours non travaillés » (FR-22).

**Divergence conforme aux AD.**
- AD-5 liste les événements du flux `day`, mais pas les transitions permises. « On ne marque que ce qui a été planifié » ne dit pas *planifié dans quelle version* du plan.
- U1 autorise la réouverture à tout moment avant la clôture. U2 autorise le marquage dès qu'un plan a été validé. Séquence possible : valider, marquer X traité, rouvrir, retirer X, revalider. X est traité sans être planifié. Ou : rouvrir, puis clôturer sans revalider. Quel plan compte, le dernier validé ou aucun ?
- U3 doit clôturer une journée **jamais ouverte** (oubliée entièrement). U2 interdit la clôture sans plan validé ; U3 l'exige. Les deux sont conformes.
- Règle entre flux : « la clôture rend disponible la proposition du jour suivant » (FR-20, FR-21). La concurrence optimiste d'AD-5 ne protège qu'un flux. U3 met le blocage dans le front (redirection). U1 ne vérifie rien côté api. `POST /api/days/J+1/validate` passe alors que J n'est pas clôturée.
- U4 déclare non travaillé un jour dont le flux `day` a déjà un plan validé, ou retire la déclaration d'un jour passé, qui devient d'un coup une journée à clôturer (FR-21).

**AD resserré — AD-5.**
> - Le flux `day` suit un automate unique, codé dans le domaine : `vide → proposée (opened) → validée ⇄ rouverte → close`. Le marquage (traité, découvert en retard, imprévu) n'est permis qu'à l'état `validée`. Une réouverture **annule les marquages** des sujets retirés à la revalidation. La clôture n'est permise qu'aux états `vide` et `validée`. Une clôture à l'état `vide` (journée oubliée) ne reporte aucun sujet.
> - Règles entre flux, vérifiées par la **commande** de l'application et jamais par le front : ouvrir ou valider la journée D exige que tout jour travaillé antérieur à D, et postérieur à la mise en service, soit clos. La vérification et l'ajout se font dans une transaction qui prend un verrou consultatif `day-sequence`.
> - Déclarer non travaillé un jour dont le flux `day` n'est pas vide est refusé (code `day_has_activity`). Retirer la déclaration d'un jour passé est refusé.

---

## T8 — Connexion OAuth des sources [Élevée]

**Unités.** U1 « connexion OAuth d'une source » (tranche fine, Google). U2 « connecteur Jira » puis U3 « connecteur Slack ». U4 « session Google » (AD-16).

**Divergence conforme aux AD.**
- AD-17 : « la connexion OAuth des sources est en base (schéma `noyau`) et se gère depuis un écran d'administration du cockpit ». AD-18 : jetons chiffrés. Rien ne dit qui porte la redirection, le `state`, le PKCE ni l'échange du code.
- U1 met le callback dans l'adaptateur HTTP du cockpit (`/api/sources/{id}/oauth/callback`), échange le code et passe le jeton **en clair** à `noyau.SaveToken(sourceID, token)`. C'est conforme : AD-2 impose de passer par l'API Go.
- U2 met tout le flux dans le noyau, avec un `http.Handler` exporté par le paquet public du noyau et monté par `cmd`. Deux formes de callback, deux stockages du `state`, deux conventions de route.
- U4 réutilise « le client OAuth Google » (AD-18 n'en déclare qu'un) pour la connexion OIDC **et** pour l'accès à l'agenda : mêmes identifiants, écran de consentement commun. En staging, NFR-9 veut des comptes de test pour l'agenda alors que la connexion utilise mon adresse : un seul client OAuth mélange les deux.
- Rafraîchissement : U2 rafraîchit le jeton dans `sync` (conteneur éphémère), U1 dans `serve`. Deux rafraîchissements concurrents ; Jira invalide le jeton de rafraîchissement précédent à chaque usage, l'un des deux perd.

**AD resserré — AD-17 et AD-18.**
> - AD-17 : le flux OAuth des sources (début, `state` et PKCE, callback, échange, chiffrement, stockage, rafraîchissement) appartient **entièrement au noyau** et est servi sous `/api/admin/sources/{id}/oauth/...` (AD-22). Un jeton ne sort jamais du noyau, ni en clair ni chiffré.
> - AD-17 : le rafraîchissement d'un jeton se fait sous un verrou consultatif par source, et le nouveau jeton est écrit avant toute utilisation.
> - AD-18 : la connexion à Zoltar (OIDC) et l'accès aux agendas Google utilisent **deux clients OAuth distincts** et deux jeux de variables requises (`ZOLTAR_LOGIN_OAUTH_*`, `ZOLTAR_GOOGLE_SOURCE_OAUTH_*`). Il en va de même pour chaque fournisseur de source, une variable par fournisseur réellement branché.

---

## T9 — Forme de l'API publique du noyau [Moyenne]

**Unités.** U1 « tranche fine agenda Google » (FR-6). U2 « connecteur Jira » et U3 « connecteur Linear » (FR-7, FR-15). U4 « proposition de plan » (FR-12).

**Divergence conforme aux AD.**
- AD-12 : « le fuseau est fixé dans un seul paquet **du domaine** ». Quel domaine ? Celui du cockpit n'est pas importable par le noyau (AD-1). Celui du noyau est sous `internal/` et n'est pas importable par le cockpit. `platform` est « sans domaine ». La règle n'a pas d'emplacement légal.
- U1 expose `noyau.CallsOn(ctx, date string)` : le noyau convertit la date en intervalle UTC, avec sa propre constante de fuseau. U4 attend `noyau.Calls(ctx, from, to time.Time)` et découpe lui-même. Deux constantes de fuseau.
- Les événements « toute la journée » de Google n'ont pas d'instant. U1 les met à minuit UTC, U4 les ignore.
- FR-6 « événements refusés non affichés » : U1 les filtre dans le connecteur, U4 attend un champ `MyResponse` pour filtrer. FR-16 « nouveau call qui chevauche » doit alors savoir si un call refusé compte.
- FR-15 « estimation du ticket » : Jira fournit des secondes, Linear des **points**. U2 expose `Estimate time.Duration`, U3 `Estimate float64` en points. Le moteur pur (AD-20) reçoit deux formes.
- Retour de liste : U2 pagine (`cursor`), U3 renvoie tout. Erreurs : U2 renvoie l'état de lecture dans chaque réponse, U3 via un appel séparé.

**AD resserré — AD-12, et nouveau AD-25 Contrat de lecture du noyau.**
> - AD-12 : le fuseau `Africa/Porto-Novo` et la conversion date civile ↔ intervalle UTC vivent dans `internal/platform/civiltime`, seul paquet autorisé à charger un fuseau. Le domaine reçoit les dates civiles déjà calculées. `platform` reste sans notion métier : il ne connaît qu'un fuseau.
> - AD-25 : le paquet public du noyau expose des types de valeur sans pointeur vers ses tables : `Call{ID, SourceID, ClientID, Start, End time.Time (UTC), AllDay bool, Date (si AllDay), Title, Attendees, JoinURL, MyResponse}`, `Ticket{ID, SourceID, ClientID, Ref, Title, Status, Due *civil date, Priority *int (0 = plus haute, normalisée par le connecteur), EstimateMinutes *int (nil si l'outil ne donne pas de durée), URL}`, `SlackMessage{...}`, `SourceStatus{...}`.
> - AD-25 : les lectures prennent un intervalle UTC ou une liste de clients et renvoient tout, sans pagination. Le filtrage métier (refusés, conflits, qualification) est fait par le cockpit ; le connecteur ne filtre que sur les droits et l'assignation.
> - AD-25 : une estimation en points n'est **pas** une durée : `EstimateMinutes` reste nil et la durée par défaut s'applique (FR-15).

---

## T10 — Règles configurables et durée par défaut [Moyenne]

**Unités.** U1 « proposition de plan » (FR-12, FR-13, FR-15). U2 « écran d'admin » (AD-17).

**Divergence conforme aux AD.**
- AD-4 liste la configuration en tables classiques du noyau : « clients, sources, jetons, flags, interrupteur ». Les heures de début et de fin de journée, les règles 1 à 6 et la durée par défaut (Q3) n'y sont pas. AD-4 dit aussi que le cockpit ne stocke en événements que les décisions de l'utilisateur, et « seulement là ».
- U1 crée `cockpit.settings`, une table CRUD : c'est un stockage hors événements dans le cockpit, mais aucun AD ne l'interdit pour la configuration.
- U2 met ces réglages dans `noyau.settings`, puisque « la configuration est dans le noyau ». Le noyau stocke alors une configuration propre à une brique ; le cockpit doit passer par l'API du noyau pour lire ses propres règles.
- U1 lit la configuration *courante* pour afficher la raison d'un plan validé hier ; U2 s'attend à ce que le plan validé reste lisible même si les règles changent.

**AD resserré — AD-4 et AD-17.**
> - La configuration **propre à une brique** (heures de journée, ordre et activation des règles, durée par défaut, fenêtre Slack) vit dans le schéma de la brique, en table classique `cockpit.settings`, et s'administre par une route de la brique. Le noyau ne contient que la configuration commune (clients, sources, jetons, flags, interrupteurs).
> - `plan_validated` porte la raison et la durée de chaque plage telles qu'affichées à la validation. Un plan validé ne se recalcule jamais avec les réglages courants.

---

## T11 — Synchro à la demande pendant `sync` [Moyenne]

**Unités.** U1 « synchro à la demande » (FR-4). U2 « synchro planifiée » (FR-3).

**Divergence conforme aux AD.**
- AD-15 : verrou pris → « elles sortent sans rien faire ». U1 répond `200` au bouton alors que rien n'a été lu ; FR-4 promet que l'état reflète les sources. Une autre version de U1 répond `409`. Une troisième lance une goroutine et répond `202`.
- U1 synchrone dure plusieurs dizaines de secondes, au-delà du délai d'arrêt sur SIGTERM (ADR-0001 : < 10 s) ; un déploiement coupe la synchro au milieu. Avec la règle actuelle d'AD-10, la photo peut rester à moitié écrite.
- U2 trouve le verrou pris à 4 h 59 par U1 et sort sans signal : le service de surveillance déclenche une fausse alerte, ou U2 envoie le signal alors qu'elle n'a rien fait.
- Verrou consultatif de session et pool `pgx` : U1 prend `pg_try_advisory_lock` sur une connexion du pool et le relâche sur une autre. Le verrou fuit jusqu'au recyclage de la connexion. U2 utilise `pg_try_advisory_xact_lock` dans une transaction longue. Deux mécanismes pour un même verrou.

**AD resserré — AD-15.**
> - Le verrou est `pg_try_advisory_lock` sur une **connexion dédiée** tenue pendant toute la synchro, avec une clé constante définie dans `platform`.
> - La synchro à la demande est **asynchrone** : `POST /api/sync` renvoie `202` avec l'identifiant du lancement, ou `409 sync_in_progress` si le verrou est pris. Le cockpit interroge l'état des sources (FR-5).
> - Chaque source est écrite dans sa propre transaction (photo + état de lecture). Sur SIGTERM, la synchro termine la source en cours ou l'abandonne sans écrire, puis rend la main dans le délai d'ADR-0001.
> - `sync` planifiée qui trouve le verrou pris **attend** sa libération (délai borné, configurable), puis vérifie que chaque source a été lue depuis moins d'une heure. Elle n'envoie le signal qu'à cette condition.

---

## T12 — Sessions : où et avec quelle clé [Moyenne]

**Unités.** U1 « connexion Google » (AD-16). U2 « écran d'admin » ou « OAuth d'une source » (besoin d'un `state` temporaire).

**Divergence conforme aux AD.**
- AD-16 fixe les attributs du cookie, pas son contenu. AD-18 ne déclare pas de clé de session.
- U1 fait un cookie signé sans état, signé avec la clé AES des jetons (seule clé disponible). Une même clé sert deux usages ; la faire tourner déconnecte et rend les jetons illisibles en même temps.
- U2 stocke ses `state` OAuth dans une table `noyau.sessions` et s'attend à y trouver la session de connexion pour la révoquer.
- Déconnexion : U1 ne peut pas révoquer un cookie sans état ; U2 le peut.

**AD resserré — AD-16 et AD-18.**
> - AD-16 : la session est **stockée en base** (`noyau.sessions` : id aléatoire de 256 bits, expiration, dernier accès) ; le cookie ne contient que l'identifiant. Durée fixée (ex. 12 h glissantes, 7 jours absolus). La déconnexion supprime la ligne. Les `state` et vérificateurs PKCE des flux OAuth sont dans une table distincte, à usage unique, expirant en 10 minutes.
> - AD-18 : une clé sert à un seul usage. La clé de chiffrement des jetons ne signe rien d'autre.

---

## T13 — Flags lus par le front ou par l'api [Moyenne]

**Unités.** U1 « tranche fine » (flag sur l'agenda Google perso en prod). U2 « interrupteur et flags » (FR-26). U3 « synchro planifiée ».

**Divergence conforme aux AD.**
- AD-17 : « flags lus à chaque requête, cache ≤ 5 s ». Par qui ?
- U1 masque l'écran dans la SPA à partir de `GET /api/flags`. L'API reste ouverte ; le flag est « caché » au sens visuel seulement.
- U2 code les flags dans un middleware de l'api et renvoie `404` sur les routes cachées. Le front ne sait pas qu'il doit masquer le lien et affiche une erreur.
- Le flag de U1 porte en réalité sur une **source** (lire mon agenda perso en prod). U3, dans un conteneur éphémère sans requête HTTP, ne consulte aucun flag et lit l'agenda même flag désactivé.
- Noms de flags : U1 utilise une chaîne libre, U2 une constante Go. Un flag supprimé du code (FR-26) reste en base, ou l'inverse.

**AD resserré — AD-17.**
> - Un flag est une constante déclarée dans le paquet public du module qui le possède ; la migration qui l'introduit crée la ligne, désactivée. Retirer le flag du code retire la ligne dans une migration *contract*.
> - L'api est l'autorité : chaque route et chaque lecture de source derrière un flag le vérifient côté serveur (middleware ou garde de commande). Flag désactivé : `404 feature_disabled`. Le front lit `GET /api/flags` seulement pour masquer la navigation.
> - Un flag qui porte sur une lecture de source est consulté par la synchro, via `SyncConsumer.NeededSources` (AD-23).

---

## T14 — Forme du client, contexte perso, client retiré [Moyenne]

**Unités.** U1 « sujets manuels » (FR-9). U2 « imprévus » (FR-19). U3 « journal » (FR-23, FR-24). U4 « écran d'admin » (FR-1).

**Divergence conforme aux AD.**
- Le glossaire traite le contexte perso « comme un client partout, sauf exception » ; aucun AD ne fixe sa représentation.
- U1 met `client_id = null` pour le perso dans `manual_topic_created`. U2 crée une ligne client `kind = personal` et met son UUID dans `unplanned_added`. Les événements, immuables, gardent deux formes pour toujours (AD-8 impose alors une conversion à la lecture).
- FR-1 : retirer un client conserve ses entrées de journal. U4 supprime la ligne `noyau.clients`. U3 n'a plus de nom à afficher pour ces entrées. AD-6, à l'inverse, dit qu'*effacer* un client supprime `topic_refs` : « retirer » (FR-1) et « effacer » (Q4) ne sont pas distingués.

**AD nouveau proposé — AD-26, Clients.**
> - Le contexte perso est une ligne de `noyau.clients` avec `kind = personal`, créée par migration, unique et non supprimable. Tout `client_id` est un UUID non nul.
> - **Retirer** un client (FR-1) le marque `retired_at` : sa synchro s'arrête, son nom reste lisible pour le journal. **Effacer** un client (Q4) est une commande distincte : suppression de ses photos, de ses sources, de ses jetons et de ses lignes `topic_refs` ; le nom est remplacé par un libellé neutre ; les événements restent (AD-6).

---

## T15 — Points faibles mais réels [Faible]

- **Forme de `plan_validated`.** AD-20 dit qu'il « porte les plages » sans dire si les calls en font partie. U1 (validation) n'y met que les sujets ; U2 (signalement de chevauchement, FR-16) a besoin des heures de calls au moment de la validation pour signaler un *nouveau* call. Resserrer AD-20 : « `plan_validated` porte toutes les plages, calls compris (id du call, début, fin), chaque plage de sujet avec `topic_id`, début, fin, durée, `reduced`, code de raison et paramètres de raison. Le texte de la raison est rendu à l'affichage. »
- **Ouvertures répétées.** « Ouverture de la proposition » à chaque chargement de page ou une seule fois ? SM-C1 mesure entre ouverture et validation. Resserrer AD-5 : « `proposal_opened` n'est ajouté que si le flux est vide ; une réouverture ajoute `plan_reopened` ».
- **Vocabulaire du memlog.** Le memlog garde `plan_valide`, `sujet_traite`, `POST /api/journees/{date}/valider`, alors que l'ossature fixe l'anglais (`plan_validated`, `/api/days/{date}/validate`). Une story qui lit le memlog peut publier un type d'événement en français, qui ne pourra plus changer (AD-8). Ajouter une ligne `(decision)` au memlog qui annule ces exemples.
- **Découvert en retard hors plan.** AD-5 garantit « on ne marque que ce qui a été planifié ». FR-18 vise un sujet découvert en retard, souvent **non** planifié. Une unité refuse le signalement, une autre l'accepte. Préciser dans AD-5 que la règle porte sur `topic_handled` seulement.

---

## Ce qui résiste

Les tentatives suivantes n'ont pas produit de paire incompatible :
- deux stories qui stockent la même décision, l'une en CRUD, l'autre en événements (AD-4 et AD-7 ferment la porte) ;
- deux magasins d'événements (AD-8) ;
- un contenu de source dans un événement ou un log (AD-6, AD-11), sous réserve de T3 ;
- une écriture vers une source (AD-10, AD-19) ;
- deux artefacts déployés (AD-13), une migration au démarrage (AD-14).

## Ordre de fermeture conseillé

1. T1, T2, T3 : contradictions ou trous bloquants, à fermer avant de découper les epics.
2. T4 à T8 : à fermer avant l'étape 2 du PRD (cycle plan et bilan), qui les exerce tous.
3. T9 à T14 : à fermer avant la première story concernée (au plus tard l'étape 3, sources des clients).
4. T15 : corrections de rédaction.
