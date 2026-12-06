---
title: "Revue prose de l'addendum au PRD de la brique 1"
created: 2026-12-05
---

# Revue prose : addendum au PRD de la brique 1

**Lecture :** ce document existe pour donner à l'architecte (moi, puis l'étape architecture de BMAD) la matière écartée du PRD : options rejetées, pistes techniques et outils comparables.

**Voix à préserver :** première personne (« mon agenda perso »), phrases courtes, fragments nominaux assumés dans les listes et les « Le choix retenu », jargon technique (scopes OAuth, tenant, ICS). Lecteur : humain (réglage par défaut) ; guide de style : Microsoft Writing Style Guide, appliqué aux règles du français (typographie, accords). Le passage structure a déjà été fait : aucune réorganisation proposée.

**15 constats.** Classés par impact sur la compréhension.

| Pass | Texte d'origine | Texte révisé | Changements |
| --- | --- | --- | --- |
| prose | §Livrer toutes les sources… (l. 37) : « Si l'accès est refusé, le cycle matin et soir, qui est le cœur de la valeur, n'aurait jamais été éprouvé. » | « Si l'accès était refusé, le cycle plan et bilan, cœur de la valeur, ne serait jamais éprouvé. » | Concordance des temps (« si » + présent ne se combine pas avec le conditionnel passé). Terme aligné sur le PRD (« cycle plan et bilan », §1, §6, R2) et sur la ligne suivante de l'addendum. |
| prose | §Ordonner les sujets avec une IA (l. 27) : « alors que la règle en autorise un seul par brique » | « alors que le garde-fou de R2 n'en autorise qu'un par brique » | « la règle » n'est définie nulle part dans l'addendum ; le PRD la nomme comme garde-fou de R2. |
| prose | §Ordonner les sujets avec une IA (l. 24) : « ce qui touche le risque contractuel R1 » | Envisager : « ce qui touche au risque R1 » ? | « toucher à » au sens de « concerner ». Le PRD intitule R1 « droit d'accès aux sources des clients », pas « risque contractuel » : l'épithète peut faire croire à un autre risque. |
| prose | §Options écartées, Morgen (l. 18) : « un bilan du soir qui valide ce qui est fait et reporte le reste » | « un bilan du soir qui marque les sujets traités et reporte les autres » | Vocabulaire du glossaire (§3 : « Bilan », états « traité » et « reporté ») ; « valider » est réservé au plan et à la clôture dans le PRD. |
| prose | §Replis si l'accès est refusé (l. 57) : « Agenda publié en ICS par le client (dans la brique 1), ou client réduit à des sujets manuels. » | « Deux replis : l'agenda ICS publié par le client (dans la brique 1), ou un client réduit à des sujets manuels. » | Le fragment sans verbe ni déterminant se lit mal comme premier contenu de la section ; terme « agenda ICS » du glossaire ; formulation alignée sur R1 dans le PRD. |
| prose | §Options écartées, Morgen (l. 14) : « et suit le temps réel » | « et suit le temps réellement passé » | « temps réel » se lit comme « real time » ; le sens visé est le temps effectivement consacré. |
| prose | §Droits minimaux par source (l. 53) : « Les outils comparables demandent tous davantage (voir le tableau plus bas). » | « Les outils comparables demandent tous des droits plus larges (voir « Outils comparables »). » | « davantage » sans complément est flou ; renvoi nommé comme à la l. 80 (« voir « Replis si l'accès est refusé » »). |
| prose | §Droits minimaux par source (l. 44) : « En lecture seule : » | « Tous les droits visés sont en lecture seule : » | Le fragment isolé ne dit pas ce qui est en lecture seule (la source, le droit, l'usage). |
| prose | §Droits minimaux par source, tableau (l. 49) : « Microsoft Graph » ; §Outils comparables, ligne Motion (l. 85) : « administrateur M365 » | « Microsoft 365 (Graph) » ; « administrateur Microsoft 365 » | La colonne « Source » mélange un produit (Google Agenda) et une API (Graph) ; le PRD dit « Microsoft 365 » partout (FR-2, §6). Textes de liens (l. 92) laissés tels quels. |
| prose | §Options écartées, Morgen (l. 17) : « les tâches en retard y écrasent les tâches importantes » ; tableau, ligne Morgen (l. 88) : « passent avant » | « les tâches en retard y passent avant les tâches importantes » | Même constat formulé de deux façons ; « écrasent » peut se lire comme « suppriment ». Une seule formulation, celle du tableau. |
| prose | §Outils comparables, ligne Reclaim.ai (l. 86) : « Remplaçant désigné de Clockwise, fermé en mars 2026. » | « Remplaçant désigné de Clockwise (fermé en mars 2026). » | La virgule laisse croire que c'est Reclaim.ai qui a fermé. |
| prose | §Outils comparables, ligne Akiflow (l. 87) : « et synchro Linear instable » | « et synchronisation Linear instable » | Abréviation familière ; le glossaire emploie « Synchronisation ». Le texte du lien l. 94 (« synchro Linear ») est laissé tel quel. |
| prose | §Outils comparables (l. 69) : « Recherche web du 2026-12-05. Plusieurs sources sont des blogs de concurrents ; à revérifier. » | « Recherche web du 5 décembre 2026. Plusieurs sources sont des blogs de concurrents : leurs affirmations sont à revérifier. » | Date au format français dans la prose (l'ISO reste dans le frontmatter) ; « à revérifier » sans sujet ne dit pas ce qui doit l'être. |
| prose | §Ordonner les sujets avec une IA (l. 28) : « L'IA pourra être réévaluée plus tard, quand on fera le point sur sa place. » | Envisager : « Je pourrai réévaluer la place de l'IA plus tard. » ? | Redondance (« réévaluée » / « faire le point ») ; « on » détonne avec la première personne du reste du document. |
| prose | §Synchronisation (l. 61) : « Une tâche planifiée vers 4 h (heure de Cotonou) laisse une marge avant l'échéance de 5 h. » | Envisager : « Une tâche planifiée lancée vers 4 h (heure de Cotonou) laisse une marge avant l'échéance de 5 h fixée par FR-3. » ? | Dans l'addendum, « tâche » désigne aussi les tâches de l'utilisateur (Morgen, Sunsama) ; « lancée » ancre le sens de tâche du noyau (glossaire, « Noyau »). Le renvoi à FR-3 rattache l'échéance à sa source. |

Corrections mineures non retenues : virgule avant « pour empêcher » (l. 65), « Complète » sans sujet (l. 9), « jeton en lecture » au lieu de « jeton en lecture seule » (l. 51).
