# Revue qualité du PRD — Zoltar, brique 1 (le cockpit de la journée)

## Verdict d'ensemble
Le PRD tient bien : une thèse nette (« l'attention mal répartie », §1), des décisions assumées (pas d'IA, lecture seule, clôture imposée, F8 sorti), une forme adaptée à un outil mono-utilisateur, et une rigueur mécanique rare : identifiants contigus, glossaire, index des hypothèses complet. Les fragilités sont au cœur du produit. Le moteur de plan (FR-11, FR-12, FR-15) ne dit pas ce qui se passe quand les sujets ne tiennent pas dans la journée, ni quand une synchronisation arrive après la validation. Le seul indicateur qui valide la thèse (SM-2) n'a aucun mécanisme de mesure dans les FR. Et les replis de R1, le risque n°1, ne sont pas rattachés au périmètre. Ce sont des correctifs courts, mais à faire avant les stories.

## Capacité à décider — strong
Les décisions sont formulées comme des décisions, pas comme des « considérations ». Quelques exemples : « Aucune IA n'intervient » (FR-12), « Zoltar ne fait que lire les sources des clients » (§3, NFR-2), « Zoltar m'impose de la clôturer avant de me montrer le plan » (UJ-1, FR-19), « Le report du plan dans mes outils (F8) est sorti de la brique 1 » (§4 F9, §11). L'addendum dit ce qu'on abandonne : l'option IA écartée perd « les nuances du texte (« urgent », « tout est bloqué ») », et le modèle Morgen est écarté pour deux raisons précises. Les questions ouvertes du §10 sont de vraies questions : Q3 et Q5 changent le comportement de FR-16 et FR-19, et Q7 est volontairement reportée à l'architecture. Le contre-indicateur SM-C2 nomme la tentation à éviter (« cocher trop vite »).

Une seule tension n'est pas affrontée : celle entre la règle 1 (équilibre entre clients) et la règle 2 (en retard), dans FR-12.

### Findings
- **medium** Arbitrage équilibre / urgence non assumé (§4 FR-12) — La règle 1 « chaque client qui a des sujets en attente obtient au moins une plage » passe avant « En retard ». Prenons une journée chargée en calls, avec 4 clients et peu de créneaux libres. Les sujets en retard d'un client peuvent alors être poussés hors du plan au profit d'un sujet non urgent d'un autre client. C'est peut-être exactement la thèse, mais le PRD ne le dit pas, et Q2 reste générique. *Fix:* ajouter une phrase qui assume le choix (« l'équilibre prime sur l'urgence, même si un retard sort du plan ») ou le borner (par ex. « sauf si un sujet est en retard de plus de N jours »). Rattacher ce point à Q2.

## Substance plutôt que décor — strong
La Vision est propre à ce produit : on ne pourrait pas la transplanter dans un autre PRD (consultant multi-clients, Cotonou, « l'attention mal répartie »). Il y a une seule « persona », l'auteur, et §2.1 alimente directement F4, F5, F6 et F7. Les NFR ont des seuils propres au produit : « À 5 h, chaque source a été lue depuis moins d'une heure » (FR-3), « moins de 2 secondes » (NFR-9), restauration testée « au moins une fois par mois » (NFR-6), staging sur comptes de test uniquement (NFR-7). La justification de FR-5 (« Une source muette en silence recréerait exactement le problème du cockpit ») est le genre de phrase qui guide le développeur.

Il reste un seul morceau de décor, dans l'addendum.

### Findings
- **medium** Différenciation contredite par R1 (addendum, « Ce qu'aucun ne fait bien ») — Le dernier argument, « l'accès aux outils d'un client qui n'a pas donné l'accord de son administrateur », contredit le PRD lui-même. R1 dit que « Microsoft 365, Google Workspace et Slack peuvent exiger l'accord d'un administrateur du client », et l'addendum ajoute que « même un droit en lecture peut exiger l'accord d'un administrateur ». Zoltar ne fait donc pas mieux que les autres sur ce point, sauf via les replis (ICS, export manuel). *Fix:* reformuler en « des replis sans accord administrateur (ICS, métadonnées) », ou retirer l'argument.

## Cohérence stratégique — adequate
La thèse est explicite et les fonctionnalités la servent. F4 FR-10 (« Un client qui a des sujets en attente est toujours visible ») et FR-12 règle 1 en découlent directement, et SM-C2 rappelle que « le but est l'équilibre entre clients, pas le volume ». Le MVP est de type résolution de problème, et le périmètre suit cette logique.

Deux choses affaiblissent l'arc. D'abord, les indicateurs ne mesurent pas vraiment la thèse : SM-1 mesure de l'activité (ouvrir le cockpit), et SM-2, le seul qui valide la thèse, n'est pas mesurable avec les FR actuels. Ensuite, l'ordre de livraison repousse à la fin la partie qui teste la thèse.

### Findings
- **high** SM-2 sans mécanisme de mesure (§8 SM-2, §4 F6) — « Je le déclare au bilan » suppose que le bilan permet de déclarer un « sujet découvert en retard faute de l'avoir vu ». Or FR-16, FR-17 et FR-18 ne prévoient que terminé, reporté et imprévu. En l'état, le seul indicateur lié à la thèse ne peut pas être relevé. *Fix:* ajouter à F6 un FR « signaler un sujet découvert en retard », ou un champ du bilan, conservé dans le journal (FR-20). On peut aussi compléter SM-2 par une mesure objective tirée du journal (voir finding suivant).
- **medium** Aucune mesure de l'équilibre entre clients (§8) — La thèse porte sur la répartition de l'attention, mais aucun SM ne la mesure, alors que le journal (FR-20) contient déjà les données nécessaires. *Fix:* ajouter un SM du type « sur un mois, chaque client ayant des sujets en attente a eu au moins un sujet terminé chaque semaine », calculé depuis le journal.
- **medium** La tranche fine ne teste pas la thèse (§7) — L'étape 1 se limite à « un seul agenda Google affiché ». L'ordre suivant, « les autres sources, puis le plan et le bilan », repousse le cycle matin/soir (le cœur de la valeur) après tous les connecteurs, qui sont aussi la zone de R1. Si R1 bloque des sources, la thèse n'aura jamais été éprouvée. *Fix:* envisager une étape 2 « plan + bilan sur sujets manuels (FR-9) + agenda Google ». Elle valide le cycle avant les connecteurs à risque. À trancher aux epics, mais à signaler ici puisque l'ordre est déjà une `[ASSUMPTION]`.

## Clarté du « fini » — adequate
La plupart des FR ont une conséquence vérifiable, et certaines sont exemplaires : FR-3 (seuil à 5 h), FR-5 (motifs d'échec listés), FR-6 (fuseau, événements refusés), FR-7 (trois qualifications définies par l'échéance), FR-12 (« Mêmes données en entrée, même proposition en sortie »), FR-13 (la raison cite la règle et la donnée).

Les lacunes se concentrent sur le moteur de plan et la fin du cycle, c'est-à-dire là où les stories vont le plus s'appuyer.

### Findings
- **high** Débordement du plan non spécifié (§4 FR-11, FR-12, FR-14) — Rien ne dit ce que fait Zoltar quand les sujets candidats dépassent les créneaux libres, ce qui est le cas normal avec plusieurs clients. Rien non plus sur les calls qui se chevauchent, sur une journée sans créneau libre, ou sur un sujet plus long que tous les créneaux. On ne sait pas non plus comment les six règles se combinent : tri lexicographique strict ? Quel sujet d'un client reçoit la plage garantie par la règle 1 ? *Fix:* ajouter à FR-11 et FR-12 : « les sujets qui ne tiennent pas restent en attente et sont visibles (FR-10) », « les règles 2 à 6 forment un tri lexicographique », « la plage garantie par la règle 1 va au sujet le mieux classé du client par les règles 2 à 6 », et un critère de test sur un jeu de données d'exemple.
- **high** Plan du jour et synchronisation après validation (§4 FR-4, FR-15) — FR-4 donne l'exemple d'« un call ajouté à 9 h » vu après rafraîchissement, mais on ne sait pas ce que devient le plan du jour déjà validé. Le call est-il inséré au risque de chevaucher une plage ? Le plan est-il signalé comme obsolète ? Peut-on revalider ? La même question se pose pour un ticket fermé dans sa source pendant la journée. §6 exclut la « replanification automatique en cours de journée », mais le comportement à la place n'est pas décrit. *Fix:* un critère dans FR-15 : « après validation, une synchronisation ne modifie pas le plan du jour ; un nouveau call qui chevauche une plage est signalé, et je peux rouvrir l'ajustement ».
- **medium** Cycle de vie du sujet implicite (§3, §4 F4–F6) — Les états d'un sujet sont dispersés : « en attente » (FR-10, FR-12, FR-15), « écarté » (FR-8), « retiré » (FR-15), « reporté » et « terminé » (FR-16). On ne sait pas ce que devient un sujet dont le ticket est fermé ou réassigné dans sa source. Q6 ne traite que la conservation des données. *Fix:* une courte liste des états et des transitions, dans le glossaire ou en tête de F4, avec la transition « fermé ou désassigné dans la source → plus en attente ».
- **medium** FR sans conséquence vérifiable (§4 FR-17, FR-18, FR-21, FR-23) — Les « - » de critères manquent. FR-18 est circulaire avec le glossaire (« Clôture : la validation du bilan ») : peut-on modifier un bilan clôturé ? FR-21 ne dit ni la granularité de la « période », ni ce qui est affiché. FR-23 ne dit pas qui bascule le flag, ni comment. *Fix:* ajouter un critère à chacun, par ex. FR-18 « une journée clôturée n'est plus modifiable » (ou l'inverse), FR-21 « période = intervalle de dates ; affiche, par jour, les éléments de FR-20 ».
- **medium** Report d'une journée oubliée (§4 FR-16, FR-19) — FR-16 dit « reporté au lendemain ». Si je clôture lundi le vendredi oublié, ou plusieurs jours d'affilée (FR-19), le « lendemain » est un jour passé ou un week-end (Q5). *Fix:* « reporté au prochain jour travaillé à venir » et rattacher à Q5.
- **low** Ajustement des calls (UJ-1 étape 5, FR-15) — « J'allonge une plage, j'en retire une » laisse entendre qu'on peut retirer une plage de call, alors que FR-15 ne parle que des sujets. *Fix:* préciser dans FR-15 si les calls sont fixes.
- **low** SM-C1 sans moyen de mesure (§8) — On ne sait pas comment les « 15 minutes » d'ajustement sont mesurées. *Fix:* horodater l'ouverture et la validation de la proposition (léger), ou assumer une mesure déclarative comme pour SM-2.

## Honnêteté du périmètre — adequate
C'est un point fort sur la forme : §6 « Pas maintenant » fait un vrai travail (mails, IA, écriture, mobile, mesure du temps), F8 est sorti explicitement et tracé jusqu'au §11, et les 15 `[ASSUMPTION]` sont toutes indexées au §12. La densité de points ouverts (7 questions, 15 hypothèses) est raisonnable pour un projet perso à faibles enjeux.

Le trou est au niveau du risque n°1 : les replis existent dans le texte mais pas dans le périmètre.

### Findings
- **high** Replis de R1 hors périmètre déclaré (§9 R1, §3 « Source », §7) — R1 propose « agenda publié en ICS, ou collecte des seules métadonnées », mais la définition de « Source » ne connaît que Google, Microsoft 365, Jira, Linear et Slack, et aucun FR ne couvre l'ICS ni un import manuel. Si un client refuse l'accès, on ne sait pas si le repli fait partie de la brique 1 ou si ce client se réduit à des sujets manuels (FR-9). *Fix:* décider et écrire, soit « la source ICS fait partie de la brique 1 » (l'ajouter à FR-2 et au glossaire), soit `[NON-GOAL brique 1]` avec « un client sans source lisible n'a que des sujets manuels ».
- **low** Conservation du journal et contrats (§4 FR-1, FR-20, Q6, R1) — Le journal garde indéfiniment les titres de tickets des clients, y compris des clients retirés (hypothèse FR-1). Or R1 note que les contrats « peuvent interdire de copier des données d'un client ». Q6 ne couvre que les données synchronisées, pas le journal. *Fix:* étendre Q6 au journal, ou préciser une durée de conservation.

## Utilisabilité en aval — adequate
Le PRD alimente l'UX, l'architecture et les stories, et il est bien outillé pour ça : glossaire, FR-1 à FR-23 contigus, UJ-1 à UJ-3 avec protagoniste et contexte, liens « Réalise UJ-n » et « Valide FR-n », et addendum séparé pour les pistes techniques. Le saut F7 → F9 est expliqué. Les sections se lisent seules.

Il reste quelques flottements de vocabulaire.

### Findings
- **medium** « Contexte perso » et la règle d'équilibre (§3, §4 FR-12, FR-20) — Le glossaire en fait « l'équilibre d'un client », mais on ne sait pas si la règle 1 lui garantit une plage, ni s'il apparaît dans FR-10 et dans le journal, qui sert « en vue de la facturation » (§2.1). *Fix:* une phrase dans le glossaire, par ex. « traité comme un client partout, sauf ... ».
- **low** « Sujet en attente » absent du glossaire (§3) — Le terme est utilisé dans FR-10, FR-12 et FR-15 et sert de pivot au plan. *Fix:* l'ajouter (il sera couvert si l'on ajoute le cycle de vie demandé plus haut).

## Adéquation de la forme — strong
C'est un outil interne mono-utilisateur, et le PRD le traite comme tel : trois parcours courts qui pilotent réellement les FR (UJ-2 justifie FR-9, UJ-3 justifie FR-19), pas de personas inventées, des indicateurs opérationnels, environ 3 400 mots (dans la cible de 5 à 8 pages). La dimension « labo » est cadrée sans envahir le document (§1, SM-4, R2). Rien de sur-formalisé.

## Notes mécaniques
- **Identifiants** : FR-1 à FR-23, UJ-1 à UJ-3, NFR-1 à NFR-9, SM-1 à SM-4, SM-C1 et SM-C2, Q1 à Q7, R1 à R4 : contigus et uniques. F8 absent, mais c'est expliqué (§4 F9, §6, §11).
- **Index des hypothèses** : aller-retour complet. Les 15 marques inline (UJ-2, FR-1, FR-4, FR-6, FR-8 ×2, FR-11, FR-12, FR-16, FR-19, NFR-6, NFR-9, §7, SM-2, SM-C1) sont toutes au §12, et inversement. Trois marques sont nues (`[ASSUMPTION]` sans texte : FR-4, FR-6, FR-19) ; le §12 les explicite, c'est acceptable.
- **Liens** : le brief et l'addendum existent aux chemins relatifs indiqués.
- **NFR-5** n'ajoute rien à FR-3 et FR-5 (« voir FR-3 »). On peut le garder comme renvoi, sans plus.
- **NFR-1** : « seul moi peux accéder » → « moi seul peux accéder ».
- **§11** : le titre « Ce qui reste à confirmer » ne correspond pas au contenu (« Le reste du brief est couvert »). Mieux vaut « Écarts avec le brief ».
- **Addendum** : `channels:history` ne couvre que les canaux publics. Si `tech-support` est privé (lié à Q1), il faut `groups:history`. À vérifier à l'architecture.
