---
title: "Revue de réconciliation : ossature d'architecture ↔ PRD de la brique 1"
created: 2026-12-05
cible: ../ARCHITECTURE-SPINE.md
entrees:
  - ../../../prds/prd-zoltar-2026-12-05/prd.md
  - ../../../prds/prd-zoltar-2026-12-05/addendum.md
  - ../../../prds/prd-zoltar-2026-12-05/.memlog.md
---

# Revue de réconciliation : ossature ↔ PRD

## Verdict

L'ossature couvre bien le squelette (modules, event sourcing, lecture seule, accès, temps, migrations), mais plusieurs exigences du PRD n'ont pas atterri là où deux stories peuvent diverger : la persistance des sujets Slack, l'historique nécessaire à SM-3, la dérivation unique de l'état « en attente », le calendrier lu par le noyau, et l'écran d'administration placé derrière l'interrupteur qu'il doit rallumer. Deux contradictions directes avec le PRD sont à corriger : AD-11 (« texte stocké tel quel ») contre FR-8 et NFR-6 (extrait court, minimisation), et AD-6 (« effacer un client ») contre FR-1 (journal d'un client retiré conservé).

Gravités : **critique** = l'ossature rend une exigence impossible ou perd des données qu'on ne pourra pas reconstituer ; **haute** = contradiction ou divergence quasi certaine entre stories ; **moyenne** = invariant manquant mais rattrapable ; **basse** = précision utile.

---

## Constats critiques

### C1 — SM-3 n'est pas calculable : l'historique « en attente » n'existe nulle part

- **Ce qui manque.** SM-3 : « chaque client qui a eu des sujets en attente dans la semaine a au moins un sujet traité cette semaine-là, d'après le journal ». Le numérateur (sujets traités) vient du flux `day`. Le dénominateur (clients qui *avaient* des sujets en attente) ne peut pas l'être : AD-4 calcule « en attente » à la lecture à partir de photos **écrasées à chaque synchro**. Une fois la semaine passée, on ne sait plus quels clients avaient des tickets ou des messages en attente. AD-7 affirme lier SM-3 et prévenir « une mesure impossible à calculer sur le passé », mais les données ne sont pas conservées. Un mois perdu ne se rattrape pas.
- **Où dans le PRD.** §7 SM-3 ; FR-13 règle 1 (équilibre) ; FR-23.
- **Correctif proposé (à ajouter à AD-4 ou AD-20).**
  > L'événement `proposal_opened` porte, pour chaque client, la liste des identifiants de sujets en attente au moment de l'ouverture (identifiants seulement, conforme à AD-6). C'est la seule source du dénominateur de SM-3 ; aucune autre story ne reconstitue l'état « en attente » passé.

  Alternative : une table classique `cockpit.pending_snapshots` (date, client, nombre) écrite à chaque synchro planifiée. Moins pure, mais indépendante de l'ouverture du cockpit (un matin sans ouverture laisse sinon un trou). À trancher ; l'option événement est cohérente avec le pari.

### C2 — Les sujets Slack disparaissent à la synchro suivante

- **Ce qui manque.** FR-8 : « chaque message racine **nouveau depuis la dernière synchronisation** devient un sujet ». AD-4 et AD-10 : la photo est **remplacée** à chaque synchro, et le flux `topic` ne contient que « sujet manuel créé » et « sujet écarté ». Un sujet Slack n'existe donc que tant que son message est dans la dernière photo. Si le connecteur ne lit que les nouveaux messages (lecture littérale de FR-8), le sujet d'hier disparaît ce matin, avant d'être planifié, traité ou écarté. FR-10 (« un client qui a des sujets en attente est toujours visible »), FR-11 et FR-17 (« un sujet traité issu de Slack n'est plus proposé ») deviennent intenables. Contrairement aux tickets, un message Slack n'a pas d'état « fermé » à la source : rien ne dit quand il cesse d'être un sujet.
- **Où dans le PRD.** FR-8, FR-10, FR-11, FR-17 ; glossaire « Sujet ».
- **Correctif proposé (deux options, à trancher).**
  - **A — fenêtre de lecture.** Ajouter à AD-10 : « Le connecteur Slack lit une fenêtre glissante de N jours (configuration) ; la photo contient tous les messages racines de la fenêtre. Un sujet Slack sort des candidats quand il est traité, écarté ou hors fenêtre. » Simple, sans événement de lecture, mais un message non vu depuis N jours disparaît sans trace (contraire à SM-2).
  - **B — découverte en événement.** Ajouter un événement `topic_discovered` au flux `topic` (identifiant seulement, contenu dans `topic_refs`) pour les sujets Slack. Le sujet persiste jusqu'à traité ou écarté. Contredit légèrement le « pas d'événement de lecture » d'AD-4, mais c'est une décision de cycle de vie, pas une lecture.

  Dans les deux cas, AD-4 doit dire explicitement d'où un sujet Slack tire son existence.

---

## Constats de gravité haute

### H1 — AD-11 contredit FR-8 et NFR-6 : extrait court, minimisation

- **Ce qui manque.** AD-11 : « le texte des sources est **stocké tel quel** ». FR-8 : « un extrait court […] plutôt que texte complet, par minimisation ». NFR-6 : « ne stocke que les champs nécessaires ». AD-10 parle de « photo normalisée » sans dire quels champs. Une story de connecteur Jira peut légitimement stocker la description complète du ticket ; une story Slack peut stocker le message entier.
- **Où dans le PRD.** FR-8, FR-7 (liste des champs), FR-6 (champs d'un call), NFR-6, FR-23.
- **Correctif proposé.** Remplacer dans AD-11 « stocké tel quel » par « stocké **sans transformation de sens** (ni interprétation ni assainissement HTML côté serveur) », et ajouter à AD-10 :
  > La photo de chaque sorte de source a une liste fermée de champs, définie dans le noyau : call (début, fin, titre, participants, lien, statut de réponse), ticket (référence, titre, statut, assignation, échéance, priorité normalisée, estimation, lien), message Slack (auteur, horodatage, extrait tronqué à N caractères par le connecteur, lien). Aucun autre champ n'est stocké ; la troncature se fait avant l'écriture en base.

### H2 — Le noyau lit le flux `calendar` du cockpit : AD-15 viole AD-1 et AD-2

- **Ce qui manque.** AD-15 : « `sync` décide seule si le jour est travaillé (flux `calendar`) ». La synchro vit dans le noyau (AD-10) ; le flux `calendar` vit dans le module `cockpit` (AD-4). AD-1 interdit au noyau de dépendre d'une brique ; AD-2 lui interdit de lire le schéma `cockpit`. Deux équipes trancheront différemment : l'une importera le cockpit dans le noyau, l'autre dupliquera le calendrier.
- **Où dans le PRD.** FR-22, FR-3, NFR-10.
- **Correctif proposé.** Deux options :
  - **A (recommandée)** : les jours non travaillés sont une donnée commune (la brique 3, rapport mensuel, en aura besoin aussi). Déplacer le flux `calendar` dans le noyau (seul flux d'événements du noyau) ou en table classique du noyau, exposé par l'API publique du noyau. AD-4, AD-5 et AD-17 à aligner.
  - **B** : le noyau définit une interface `ReadNeed` (« un module a-t-il besoin de lire cette source aujourd'hui ? ») que le cockpit implémente et enregistre au démarrage ; la décision du jour travaillé reste dans le cockpit. Cohérent avec la dernière règle d'AD-10 (« ne lit que si un module actif en a besoin »), qui a besoin du même mécanisme d'inversion et ne le précise pas non plus.

### H3 — L'interrupteur de module verrouille l'écran qui permet de le rallumer

- **Ce qui manque.** AD-17 place l'écran d'administration (dont l'interrupteur) « dans le cockpit ». FR-25 : « brique éteinte : le cockpit est inaccessible » et « la rallumer ne demande que de basculer l'interrupteur ». Si l'écran d'admin est une route du cockpit, éteindre la brique rend l'interrupteur inaccessible ; le seul recours devient un `UPDATE` SQL en prod, ce que le PRD exclut (« sans redéploiement », et CLAUDE.md interdit de toucher au VPS).
- **Où dans le PRD.** FR-25, FR-26.
- **Correctif proposé (AD-17).**
  > L'écran et les routes d'administration (`/admin`, `/api/admin/...`) appartiennent au noyau et ne sont jamais coupés par l'interrupteur d'un module. Seules les routes du cockpit (`/api/days`, `/api/topics`, …) et ses écrans le sont. Brique éteinte, l'API du cockpit répond par un code d'erreur stable (`module_disabled`).

### H4 — « Retirer un client » n'est pas « effacer un client » (FR-1, Q4)

- **Ce qui manque.** FR-1 : retirer un client arrête sa synchro, et `[ASSUMPTION]` ses entrées du journal sont conservées. AD-6 ne connaît que l'effacement (« supprimer ses lignes dans `topic_refs` et ses photos »). Rien ne dit : (1) qu'un client retiré reste une ligne du noyau avec un état `retired` (sinon le journal perd le nom du client, et le cockpit ne peut pas faire de jointure, AD-2) ; (2) que l'API du noyau renvoie aussi les clients retirés pour le journal ; (3) ce que deviennent les sujets manuels en attente d'un client retiré (FR-10 les rendrait « toujours visibles ») ; (4) qui déclenche l'effacement, qui dépend de Q4.
- **Où dans le PRD.** FR-1, FR-10, FR-23, FR-24, Q4, R1.
- **Correctif proposé (nouvelle règle dans AD-17, renvoi depuis AD-6).**
  > Un client a un état : actif ou retiré. Le retrait est réversible : il arrête la lecture de ses sources et retire ses sujets des candidats, mais conserve sa ligne, ses `topic_refs` et son journal. L'effacement (AD-6) est une commande distincte, irréversible, dont la politique dépend de Q4. L'API publique du noyau expose les clients retirés pour le journal.

### H5 — FR-21 : quelles journées doivent être clôturées ?

- **Ce qui manque.** FR-21 impose de clôturer « un jour travaillé précédent non clôturé » avant d'afficher la proposition. L'ossature ne dit pas : (1) à partir de quelle date un jour travaillé existe (sinon, au premier lancement en prod, tous les jours ouvrés depuis 1970 sont « non clôturés ») ; (2) si un jour sans flux `day` (jamais ouvert : vacances non déclarées, maladie) doit être clôturé, et avec quel contenu (aucun plan, donc rien à marquer, seulement des imprévus) ; (3) où vit la requête « journées non clôturées » (projection dédiée, sinon une story parcourt tous les flux) ; (4) ce qui se passe si un jour est déclaré non travaillé **après coup** alors qu'il n'est pas clôturé, ou après sa clôture (deux agrégats, `day` et `calendar`, aucune règle transverse).
- **Où dans le PRD.** FR-21, FR-20, FR-22, UJ-3 cas limite, SM-4.
- **Correctif proposé (AD-5).**
  > Le cockpit a une date de mise en service (configuration, fixée à la première activation du module). Une journée à clôturer est un jour travaillé (AD-12, flux `calendar`) compris entre cette date et hier, sans événement `day_closed`. Un jour sans flux se clôture comme les autres, avec un bilan vide auquel on peut ajouter des imprévus. Une projection `cockpit.open_days` maintient cette liste. Déclarer non travaillé un jour déjà clôturé est refusé ; le déclarer pour un jour non clôturé le retire de la liste.

### H6 — Pas de dérivation unique de l'état d'un sujet ; « clos à la source » sur une photo en échec

- **Ce qui manque.**
  - L'état d'un sujet (en attente, planifié, traité, reporté, écarté, clos à la source) est calculé à la lecture (AD-4), en croisant photos, flux `topic` et tous les flux `day`. Aucun AD ne dit qu'il existe **une seule** fonction du domaine qui le calcule. Or FR-10, FR-12, FR-16 (signalements), FR-17 (ticket traité qui redevient candidat tant qu'il est ouvert et assigné ; Slack et manuel traités qui ne reviennent plus ; reporté candidat « au prochain jour travaillé à venir, même si je clôture une journée passée ») et le moteur de plan en dépendent tous. C'est la divergence la plus probable entre stories.
  - AD-10 ne dit pas ce que devient la photo quand la lecture **échoue**. Si une lecture en échec vide la photo, tous les tickets du client passent « clos à la source » ; les signalements de FR-16 annoncent à tort des sujets clos et FR-17 les retire des propositions. Le PRD veut l'inverse (FR-5 : l'échec doit être visible, pas silencieux).
- **Où dans le PRD.** Glossaire « États d'un sujet », FR-7, FR-10, FR-16, FR-17, FR-5.
- **Correctif proposé (AD-4 et AD-10).**
  > AD-4 : l'état d'un sujet est calculé par une seule fonction pure du domaine `cockpit` (`TopicState`), à partir de la photo, des événements du flux `topic`, de la projection des marquages par sujet et de la date du jour. Moteur de plan, liste par client, bilan et signalements l'appellent ; aucune autre story ne réimplémente ces règles.
  >
  > AD-10 : une lecture en échec ne remplace jamais la photo ; elle met seulement à jour l'état de lecture. « Clos à la source » ne se déduit que d'une photo issue d'une lecture réussie (ticket absent, fermé ou désassigné).

---

## Constats de gravité moyenne

### M1 — FR-16 et SM-C1 : l'« ouverture » n'est pas définie

- **Ce qui manque.** AD-4 fait de l'ouverture de la proposition un événement, c'est bien. Mais : (1) AD-21 dit que les lectures servent les projections ; si l'ouverture est déclenchée par un `GET`, une lecture écrit un événement, ce qui contredit AD-21 et AD-7 (rechargement, onglet en double, préchargement) ; (2) l'ouverture répétée (rechargement de la page, retour après une pause) n'a pas de règle : la première compte-t-elle seule ? (3) une réouverture après validation (FR-16) relance-t-elle le chronomètre de SM-C1 ? (4) une ouverture bloquée par FR-21 compte-t-elle pour SM-1 (« j'ouvre le cockpit 4 matins sur 5 ») ?
- **Où dans le PRD.** FR-16 (« horodate l'ouverture de la proposition et sa validation »), SM-C1, SM-1.
- **Correctif proposé (AD-20).**
  > L'ouverture est une commande explicite `POST /api/days/{date}/open`, envoyée par le front à l'affichage de la proposition, idempotente : seule la première ouverture d'une journée émet `proposal_opened`. SM-C1 se mesure entre `proposal_opened` et le premier `plan_validated` ; les cycles réouverture-validation sont mesurés à part (`adjustment_reopened` → `plan_validated` suivant). SM-1 se mesure sur `proposal_opened`.

  Si SM-1 doit compter les matins bloqués par FR-21, prévoir que la clôture forcée d'une journée passée porte l'instant d'arrivée.

### M2 — FR-18 : un sujet découvert en retard n'était, par définition, pas planifié

- **Ce qui manque.** AD-5 garantit « on ne marque que ce qui a été planifié » dans le flux `day`, et AD-4 range « sujet découvert en retard » parmi les marquages. Or FR-18 vise un sujet « découvert alors qu'il était déjà en retard faute de l'avoir vu » : il n'était presque jamais au plan, et parfois pas même dans Zoltar (source en échec, ticket non assigné). Une story appliquera la règle d'AD-5 et refusera le signalement ; SM-2 tombera à zéro par construction.
- **Où dans le PRD.** FR-18, SM-2, UJ-3.
- **Correctif proposé (AD-5).**
  > La règle « on ne marque que ce qui a été planifié » ne vaut que pour `topic_handled`. `topic_found_late` accepte tout sujet connu (identifiant de sujet) ou, à défaut, un libellé saisi et un client (même traitement qu'un imprévu, voir M3).

### M3 — Les textes saisis par l'utilisateur restent dans les événements immuables

- **Ce qui manque.** AD-6 autorise dans un événement « les valeurs saisies par l'utilisateur » : titre d'un sujet manuel, libellé d'un imprévu (FR-19), libellé d'un signalement. Ces textes décrivent souvent le travail chez un client (« corrigé le bug de paiement de X »). AD-6 promet qu'effacer un client revient à supprimer `topic_refs` et les photos ; ces textes, eux, restent pour toujours. Si Q4 conclut qu'il faut effacer le journal d'un client, l'ossature ne le permet pas, alors que c'est exactement ce qu'AD-6 voulait éviter.
- **Où dans le PRD.** FR-9, FR-19, FR-23, Q4, R1, NFR-6.
- **Correctif proposé (AD-6).**
  > Un texte libre saisi par l'utilisateur et rattaché à un client (titre de sujet manuel, libellé d'imprévu ou de signalement) suit la même règle qu'un contenu de source : il vit dans une table classique effaçable (`cockpit.topic_refs` ou `cockpit.labels`), et l'événement ne porte que son identifiant.

  Sinon, écrire explicitement dans AD-6 que l'effacement ne couvre pas les textes saisis, et l'ajouter à Q4.

### M4 — Flags de livraison : rien ne permet de les tester de bout en bout

- **Ce qui manque.** AD-17 dit où vivent les flags (en base, créés désactivés, cache de 5 s). FR-26 et ADR-0003 exigent un flag « testé de bout en bout : désactivé en prod, activable en staging », puis retiré du code. Il manque : (1) un registre des flags **dans le code** (nom, description), sans quoi une ligne absente en base a un comportement indéfini, et le retrait du code ne se vérifie pas ; (2) le comportement d'un flag inconnu ou absent (fermé par défaut) ; (3) l'application **côté serveur** (route et commande refusées), pas seulement le masquage dans la SPA ; (4) la façon dont la SPA connaît les flags (route de lecture) ; (5) le test lui-même. Le smoke test (`scripts/smoke.sh`) lance déjà l'image avec un vrai Postgres : c'est le lieu naturel.
- **Où dans le PRD.** FR-26, §6 étape 1 (tranche fine derrière un flag), ADR-0003.
- **Correctif proposé (AD-17).**
  > Les flags sont déclarés dans un registre Go du noyau ; un flag absent de la base est désactivé. Un flag s'applique côté serveur (route ou commande refusée avec le code `feature_disabled`) et la SPA lit l'état des flags par `GET /api/flags`. Le smoke test vérifie, sur l'image construite, qu'un flag déclaré est désactivé sur une base neuve et que sa route est refusée, puis qu'elle répond une fois le flag activé. Un test échoue si un flag du registre n'est plus référencé dans le code.

### M5 — NFR-12 (< 2 s) n'est porté par aucun AD ; la synchro à la demande dans `serve`

- **Ce qui manque.** NFR-12 figure dans `binds` mais aucune règle ne l'atteint. La conséquence architecturale est simple et doit être écrite : aucune requête de lecture du cockpit n'appelle une source externe, et le calcul de la proposition (fonction pure, AD-20) se fait sur les photos en base. Par ailleurs, AD-15 fait tourner la synchro à la demande (FR-4) **dans** `serve` : si elle est synchrone dans la requête HTTP, elle dépasse le délai d'affichage et bloque l'arrêt propre (ADR-0001 : arrêt sur SIGTERM en moins de 10 s).
- **Où dans le PRD.** NFR-12, FR-4, ADR-0001.
- **Correctif proposé (AD-15 et AD-21).**
  > Les lectures du cockpit ne lisent que la base. `POST /api/sync` lance la synchro en arrière-plan et répond immédiatement (202) ; l'état se lit dans l'état de lecture des sources. La synchro dans `serve` reçoit le contexte d'arrêt et l'abandonne sur SIGTERM sans corrompre la photo (H6).

  Optionnel : un test de performance sur le jeu de données de référence de FR-13.

### M6 — Le contexte perso n'a pas de modèle

- **Ce qui manque.** Le glossaire en fait « l'équivalent d'un client », traité comme un client partout sauf FR-13 (pas de plage garantie). L'ossature ne le traduit qu'en nom (`Personal`). Une story le modélisera comme un client ordinaire avec un nom réservé, une autre comme une entité à part, et la règle d'équilibre testera un nom en dur.
- **Où dans le PRD.** Glossaire, FR-2, FR-9, FR-13 règle 1, FR-19, §6 étape 1 (agenda perso en prod).
- **Correctif proposé (AD-17).**
  > Le contexte perso est une ligne de la table des clients avec `kind = personal`, unique, créée par migration, ni retirable ni effaçable. Le moteur de plan ne connaît que ce `kind`, jamais un nom.

### M7 — Où vit la configuration du moteur de plan ?

- **Ce qui manque.** FR-12 (heures de début et de fin), FR-13 (règles « configurables »), FR-15 et Q3 (durée par défaut) demandent une configuration propre au cockpit. AD-4 range « la configuration » dans le noyau et AD-17 n'énumère que clients, sources, jetons, flags et interrupteur. Une story la mettra dans le noyau (le cockpit deviendrait dépendant d'un schéma générique), une autre en variables d'environnement (ce qui contredit ADR-0001 : pas de valeur par défaut).
- **Où dans le PRD.** FR-12, FR-13, FR-15, Q3.
- **Correctif proposé (AD-17).**
  > La configuration propre à une brique (heures de journée, ordre et paramètres des règles, durée par défaut) vit dans le schéma de cette brique (`cockpit.settings`), s'édite depuis l'écran d'administration et est passée en entrée au moteur de plan. Le noyau ne garde que la configuration commune.

### M8 — Pas de modèle commun pour priorité, échéance et estimation

- **Ce qui manque.** FR-13 règle 5 (« priorité de l'outil de tickets ») et FR-15 (estimation du ticket) supposent des valeurs comparables entre Jira et Linear, qu'un client peut utiliser en même temps (R3). Rien ne fixe l'échelle commune de priorité, la nature de l'échéance (date seule ou instant, dans quel fuseau pour « à échéance aujourd'hui »), ni l'unité de l'estimation. L'addendum rappelle que Linear ne fournit pas de durée (points d'effort). Deux stories de connecteurs produiront des valeurs incomparables et le test de référence de FR-13 ne le verra pas.
- **Où dans le PRD.** FR-7, FR-13, FR-15, R3, addendum « Options écartées ».
- **Correctif proposé (AD-10, avec H1).**
  > La photo d'un ticket porte une priorité normalisée sur une échelle commune (`urgent`, `high`, `medium`, `low`, `none`), une échéance en date `AAAA-MM-JJ` interprétée dans le fuseau d'AD-12, et une estimation en minutes, absente quand la source ne fournit pas de durée (les points d'effort ne sont pas convertis).

### M9 — FR-3 : une source jamais lue n'est pas « en échec »

- **Ce qui manque.** FR-3 : « à 5 h, chaque source a été lue depuis moins d'une heure, **ou elle est marquée en échec** ». Si le conteneur `sync` ne part jamais, aucune source n'est marquée : AD-10 n'enregistre que des motifs d'échec d'une lecture qui a eu lieu. Le signal externe (AD-15) prévient l'exploitant, pas l'écran ; FR-5 exige un avertissement dans le cockpit.
- **Où dans le PRD.** FR-3, FR-5, NFR-7.
- **Correctif proposé (AD-10).**
  > « En échec » se calcule aussi à la lecture : une source active dont la dernière lecture réussie est antérieure à 4 h du jour travaillé courant (AD-12) est affichée en échec avec le motif `not_synced`. Ce motif s'ajoute à la liste fermée (accès refusé, jeton expiré, source injoignable).

### M10 — Le signal de surveillance amende NFR-4 : à tracer dans le PRD

- **Ce qui manque.** AD-19 crée une exception à NFR-4 (« Zoltar n'envoie rien automatiquement vers l'extérieur »). Elle est raisonnable et bornée, mais le PRD n'est pas modifié, et l'ossature ne la renvoie pas vers une ADR, alors que l'amendement d'ADR-0001 l'est (AD-18). Une revue ultérieure jugera le code non conforme au PRD.
- **Où dans le PRD.** NFR-4, NFR-5 (lethal trifecta).
- **Correctif proposé.** Ajouter à AD-19 : « Cette exception amende NFR-4 ; elle est actée par l'ADR qui amende ADR-0001 (AD-18), et NFR-4 est mise à jour dans le PRD. » Préciser aussi qui envoie le signal de fin de synchro : la sous-commande `sync` (variable de l'URL dans AD-18) ou l'infra ; le texte d'AD-15 et le diagramme de déploiement disent l'un et l'autre.

---

## Constats de gravité basse

- **B1 — Raison structurée (FR-14).** AD-20 dit que le moteur produit les plages « avec leur raison ». Préciser que la raison est un code de règle et des paramètres (`{"rule": "overdue", "days": 2}`), et que la phrase française est rendue à un seul endroit. Sinon le test de référence de FR-13 fige des chaînes et deux écrans formulent différemment.
- **B2 — Client d'un élément du journal figé à la clôture (FR-23).** Si une source est rattachée à un autre client après coup (FR-2), le journal passé change de client, ce qui fausse la facturation. Écrire dans AD-6 que `topic_refs` fige le client au premier enregistrement.
- **B3 — Écriture de `cockpit.topic_refs`.** AD-7 dit que les projections ne sont écrites que par les projecteurs ; `topic_refs` n'est pas une projection. Préciser qu'elle est écrite dans la même transaction que l'événement qui référence le sujet pour la première fois (planification, marquage, imprévu).
- **B4 — ADR du pari (SM-5).** SM-5 exige une ADR qui conclut le pari (gardé, rejeté, pourquoi). Le memlog le prévoit (« décisions actées ensuite par ADR »), mais le tableau Différé ne le dit pas. Ajouter une ligne :

  | ADR de conclusion du pari event sourcing (SM-5) | Elle conclut un usage réel, pas une intention. | Après un mois d'usage du cycle plan et bilan (étape 2). |

- **B5 — SM-4 est couvert.** Mesurable par l'instant de `day_closed` comparé à la date de la Journée dans le fuseau d'AD-12 ; aucun ajout nécessaire. À citer dans les `Binds` d'AD-8 pour la traçabilité.

---

## Ce qui a bien atterri

Les éléments suivants sont couverts et n'appellent pas de correction : lecture seule par construction (NFR-2, AD-10) ; aucune IA ni sortie (NFR-4/5, AD-19, sauf M10) ; contenu non fiable à l'affichage (R4, AD-11) ; plan validé jamais modifié par la synchro et signalements calculés à la lecture (FR-16, AD-20) ; journée clôturée figée (FR-20, AD-5) ; « reporté » déduit plutôt qu'enregistré (FR-17, AD-5) ; jeton chiffré (NFR-6, AD-18) ; accès à un seul utilisateur (NFR-1, AD-16) ; fuseau unique (NFR-11, AD-12) ; staging sur comptes de test (NFR-9, AD-17) ; sauvegarde avant migration (NFR-8, AD-14 et Différé) ; interrupteur qui coupe les lectures (FR-25, AD-10, sauf H3) ; synchro un jour non travaillé (FR-22, AD-15, sauf H2) ; Q1 à Q4 renvoyées au PRD dans le Différé.

## Récapitulatif

| N° | Gravité | Sujet | PRD | Correctif |
| --- | --- | --- | --- | --- |
| C1 | critique | Historique « en attente » perdu, SM-3 incalculable | SM-3, FR-13 | `proposal_opened` porte les sujets en attente par client |
| C2 | critique | Sujets Slack effacés par l'écrasement de la photo | FR-8, FR-10, FR-11, FR-17 | Fenêtre de lecture ou `topic_discovered` |
| H1 | haute | « Stocké tel quel » contre extrait court et minimisation | FR-8, NFR-6 | Liste fermée de champs par photo, troncature au connecteur |
| H2 | haute | Le noyau lit le flux `calendar` du cockpit | FR-22, NFR-10 | Calendrier dans le noyau, ou interface inversée |
| H3 | haute | Interrupteur qui verrouille l'admin | FR-25 | Admin dans le noyau, jamais coupée |
| H4 | haute | Retrait contre effacement d'un client | FR-1, Q4 | État `retired` réversible, effacement distinct |
| H5 | haute | Journées à clôturer mal définies | FR-21, FR-22 | Date de mise en service, projection `open_days` |
| H6 | haute | Pas de dérivation unique de l'état ; photo vidée sur échec | FR-7, FR-16, FR-17, FR-5 | Fonction `TopicState` unique ; échec sans remplacement de la photo |
| M1 | moyenne | Ouverture non définie | FR-16, SM-C1, SM-1 | `POST …/open` idempotent |
| M2 | moyenne | Découvert en retard bloqué par « planifié seulement » | FR-18, SM-2 | Règle limitée à `topic_handled` |
| M3 | moyenne | Textes saisis non effaçables | FR-19, Q4 | Textes en table effaçable |
| M4 | moyenne | Flags non testables de bout en bout | FR-26 | Registre, fermé par défaut, serveur, smoke test |
| M5 | moyenne | NFR-12 sans règle ; synchro dans `serve` | NFR-12, FR-4 | Lectures en base seulement, synchro en arrière-plan |
| M6 | moyenne | Contexte perso sans modèle | FR-13, glossaire | `kind = personal` |
| M7 | moyenne | Configuration du plan sans emplacement | FR-12, FR-15, Q3 | `cockpit.settings` |
| M8 | moyenne | Priorité, échéance, estimation non normalisées | FR-13, FR-15, R3 | Échelle commune dans la photo |
| M9 | moyenne | Source jamais lue pas en échec | FR-3, FR-5 | Motif `not_synced` calculé |
| M10 | moyenne | Exception à NFR-4 non tracée | NFR-4 | ADR et mise à jour du PRD |
| B1–B5 | basse | Raison structurée, client figé, `topic_refs`, ADR SM-5, SM-4 | FR-14, FR-23, SM-5, SM-4 | Voir ci-dessus |
