---
title: "PRD : Zoltar, brique 1 — le cockpit de la journée"
status: final
created: 2026-12-05
updated: 2026-12-05
---

# PRD : Zoltar, brique 1 — le cockpit de la journée

## 0. Objet du document

Ce PRD décrit ce que doit faire la brique 1 de Zoltar, le cockpit de la journée. Il s'adresse à moi, seul utilisateur, et aux étapes suivantes de la méthode BMAD (UX, architecture, epics et stories). Il part du [brief Zoltar](../../briefs/brief-zoltar-2026-12-05/brief.md) et ne le répète pas.

Le vocabulaire du glossaire (§3) est utilisé tel quel partout. Les points non confirmés portent la marque `[ASSUMPTION]` et sont listés au §11. Les choix techniques, les options écartées et les outils comparables sont dans l'[addendum](addendum.md).

## 1. Vision

Je suis consultant pour plusieurs clients, et chacun a ses outils : agenda, tickets, Slack. Le matin, j'ouvre ceux du client le plus visible et je m'y consacre toute la journée. Les sujets des autres attendent sans que je les voie. Le problème n'est pas le temps perdu, c'est **l'attention mal répartie**.

Le cockpit règle ce problème en deux moments.
- **Le matin**, il me montre au même endroit tous mes calls et tous les sujets qui m'attendent chez chaque client. Il me propose un plan horodaté, et chaque sujet y affiche la raison de sa place. Je l'ajuste, puis je le valide.
- **Le soir**, je fais le bilan : ce qui est fait, ce qui passe au jour suivant, ce que j'ai fait sans l'avoir prévu.

Je n'ai plus rien à retenir : ce qui n'est pas fait aujourd'hui revient le jour suivant sans effort de ma part. Et je garde la trace de ce que j'ai fait pour chaque client, en vue de la facturation.

**Zoltar éclaire, je décide.** Il propose et signale ; il ne change jamais rien sans ma validation.

Ce cycle est la base de tout le reste. Les bilans conservés jour après jour alimenteront le rapport d'activité mensuel (brique 3). Les connecteurs construits ici rejoindront le noyau commun dont se serviront les briques suivantes.

Zoltar a deux raisons d'être, à parité :
- **un outil que j'utilise chaque jour** ;
- **mon laboratoire**, où je cherche à comprendre les technologies en profondeur, au-delà de ce que je sais déjà faire, pour me préparer à des rôles de tech lead ou de CTO.

La brique 1 introduit **un seul pari technologique**, choisi à l'architecture. Tout le reste repose sur des technologies éprouvées.

## 2. Parcours

Un seul utilisateur : moi, consultant à Cotonou, sur mon PC.

**UJ-1. Je prépare ma journée à 6 h.**
- **Situation** : il est 6 h à Cotonou, je me suis levé à 5 h. La veille est clôturée.
- **Déroulé** :
  1. J'ouvre Zoltar sur mon PC. Les données ont été synchronisées avant 5 h.
  2. Je vois mes calls du jour, tous agendas confondus, avec l'heure, les participants et le lien de connexion.
  3. Je vois la proposition de plan. Exemple :
     - 6 h 30 – 9 h 30 : un bug remonté dans le canal `tech-support` ;
     - 9 h 45 – 10 h : un call ;
     - 10 h 15 – 12 h : le ticket SC-589 ;
     - 12 h : un call.
  4. Chaque sujet affiche la raison de sa place : « en retard de 2 jours », « à échéance aujourd'hui »…
  5. J'allonge la plage d'un sujet, j'en retire un autre, et je valide.
- **Résultat** : je sais quoi faire et à quelle heure. Les heures sont indicatives : si je termine un sujet en avance, je passe au suivant.

**UJ-2. Un call fait naître un sujet.** `[ASSUMPTION : saisie manuelle ; la déduction automatique depuis les notes ou la transcription du call est exclue de la brique 1]`
- **Situation** : pendant le call de 12 h, je m'engage à corriger quelque chose et à envoyer un rapport.
- **Déroulé** : j'ajoute dans Zoltar un sujet manuel rattaché au client, avec demain comme date cible.
- **Résultat** : le sujet figure dans la proposition de plan du lendemain.

**UJ-3. Je fais le bilan de ma journée.**
- **Situation** : c'est la fin de la journée.
- **Déroulé** :
  1. J'ouvre le bilan. Je vois le plan du jour validé le matin.
  2. Je marque chaque sujet comme traité. Tout sujet non marqué est reporté. Je signale, le cas échéant, un sujet découvert en retard.
  3. J'ajoute ce que j'ai fait sans l'avoir prévu, sous forme d'imprévus.
  4. Je clôture la journée.
- **Résultat** : le bilan est conservé dans le journal. La proposition de plan du jour travaillé suivant reprendra les sujets reportés.
- **Cas limite** : si j'oublie de clôturer, Zoltar me le signale à l'ouverture suivante et bloque la proposition de plan jusqu'à la clôture.

## 3. Glossaire

- **Client** : une entreprise pour laquelle je travaille. Il possède des sources. Le nombre de clients n'est pas limité.
- **Contexte perso** : l'équivalent d'un client pour ma vie personnelle, avec un agenda et des sujets manuels. Il est traité comme un client partout, sauf exception notée (FR-13).
- **Source** : un outil externe rattaché à un client ou au contexte perso. Quatre sortes : agenda, agenda ICS (publié par un client sous forme de lien, en repli quand l'accès direct est refusé), outil de tickets, canal Slack. Les produits pris en charge sont listés dans FR-2.
- **Synchronisation** : la lecture périodique des sources par Zoltar.
- **Call** : un événement d'agenda de la journée, avec une heure, des participants et éventuellement un lien de connexion.
- **Sujet** : une chose à traiter. Un sujet vient d'un ticket, d'un message Slack ou d'une saisie manuelle (sujet manuel). Il appartient à un client ou au contexte perso.
- **États d'un sujet** :
  - **en attente** : candidat à la proposition de plan ;
  - **planifié** : placé dans le plan du jour ;
  - **traité** : marqué au bilan comme « j'y ai travaillé aujourd'hui » ; ce qu'il devient ensuite est dans FR-17 ;
  - **reporté** : non marqué au bilan ; il redevient en attente (FR-17) ;
  - **écarté** : retiré par moi, il ne revient plus (FR-11) ;
  - **clos à la source** : son ticket est fermé ou ne m'est plus assigné (FR-7).
- **Raison** : la phrase qui explique pourquoi un sujet est proposé à cette place, par exemple « en retard de 2 jours ».
- **Plage** : un créneau horaire du plan, occupé par un call ou par un sujet.
- **Proposition de plan** : le plan de la journée calculé par Zoltar, avant ma validation.
- **Plan du jour** : la proposition de plan après mes ajustements et ma validation.
- **Jour travaillé** : un jour du lundi au vendredi, sauf les jours que je déclare non travaillés (jours fériés, congés).
- **Bilan** : l'examen du plan du jour en fin de journée, où chaque sujet planifié devient traité ou reporté.
- **Imprévu** : un travail fait dans la journée sans figurer au plan du jour, ajouté au bilan.
- **Clôture** : la validation du bilan. Une journée est clôturée ou non clôturée.
- **Journal** : l'ensemble des bilans conservés, jour par jour et client par client.
- **Noyau** : les services communs à toutes les briques (connecteurs vers les sources, stockage, tâches planifiées, notifications).
- **Flag de livraison** : un interrupteur temporaire qui cache une fonctionnalité inachevée.
- **Interrupteur de module** : un interrupteur permanent qui éteint toute la brique.

## 4. Fonctionnalités

### F1. Clients et sources

Je déclare chaque client et ses sources par configuration. Ajouter un client avec ses propres outils ne doit demander aucun nouveau développement.

#### FR-1 : Déclarer un client

Je peux déclarer un client avec son nom, et le retirer.
- Un client ajouté par configuration apparaît dans le cockpit sans modification du code.
- Retirer un client arrête sa synchronisation. `[ASSUMPTION : ses entrées du journal sont conservées, voir Q4]`

#### FR-2 : Rattacher des sources

Je peux rattacher à un client ou au contexte perso un ou plusieurs agendas (Google, Microsoft 365 ou ICS), un ou plusieurs outils de tickets (Jira, Linear) et un ou plusieurs canaux Slack.
- Un client peut avoir plusieurs sources d'une même sorte. Exemple : Jira et Linear pendant la migration du client 2.
- Chaque source indique son client. Tout ce qui en est lu est rattaché à ce client.
- Un client dont aucune source n'est accessible peut fonctionner avec des sujets manuels seulement.

### F2. Synchronisation

#### FR-3 : Synchroniser avant 5 h

Zoltar lit toutes les sources actives chaque jour travaillé avant 5 h, heure de Cotonou.
- À 5 h, chaque source a été lue depuis moins d'une heure, ou elle est marquée en échec.

#### FR-4 : Synchroniser à la demande

Je peux lancer une synchronisation à tout moment. `[ASSUMPTION]`
- Après une synchronisation à la demande, les calls et les sujets en attente reflètent l'état des sources. Le plan du jour, lui, n'est pas modifié (FR-16).

#### FR-5 : Voir l'état de chaque source

Pour chaque source, le cockpit affiche l'heure de la dernière lecture réussie. Une source en échec est signalée visiblement.
- Une source en échec ne peut pas passer inaperçue : le cockpit affiche un avertissement en haut de l'écran.
- Le motif est indiqué (accès refusé, jeton expiré, source injoignable).

Une source en échec non signalée recréerait exactement le problème que le cockpit doit régler : un client dont je ne vois plus les sujets.

### F3. Les calls du jour

#### FR-6 : Afficher les calls du jour

Le cockpit affiche les calls du jour, toutes sources d'agenda confondues, dans l'ordre chronologique et à l'heure de Cotonou (NFR-11). Réalise UJ-1.
- Chaque call indique son heure de début et de fin, son titre, ses participants, son lien de connexion s'il en a un, et son client.
- Les événements que j'ai refusés ne sont pas affichés. `[ASSUMPTION]`
- Deux calls qui se chevauchent sont affichés tous les deux et signalés comme étant en conflit.

### F4. Les sujets qui m'attendent

Un sujet suit les états définis au glossaire. Seuls les sujets en attente sont candidats à la proposition de plan.

#### FR-7 : Collecter les sujets des outils de tickets

Zoltar collecte les tickets ouverts qui me sont assignés dans chaque outil de tickets, et en fait des sujets. Réalise UJ-1.
- Chaque sujet indique sa référence (ex. SC-589), son titre, son client, son statut, son échéance et sa priorité si elles existent, et un lien vers le ticket.
- Un sujet est qualifié « en retard » (échéance dépassée), « à échéance » (échéance aujourd'hui) ou « assigné » (les autres).
- Le sujet d'un ticket fermé ou qui ne m'est plus assigné passe à l'état clos à la source.

#### FR-8 : Collecter les sujets Slack

Zoltar collecte les messages du canal Slack déclaré pour un client (à ce jour, `tech-support`) et en fait des sujets. Réalise UJ-1.
- Chaque message racine nouveau depuis la dernière synchronisation devient un sujet. `[ASSUMPTION]`
- Le sujet indique l'auteur, l'heure, un extrait court et un lien vers le message. `[ASSUMPTION : extrait court plutôt que texte complet, par minimisation]`

#### FR-9 : Créer un sujet manuel

Je peux créer un sujet à la main, rattaché à un client ou au contexte perso, avec une date cible. Réalise UJ-2.
- Un sujet manuel dont la date cible est demain figure parmi les candidats de la proposition de plan de demain.

#### FR-10 : Voir tous les sujets par client

Le cockpit affiche, pour chaque client, le nombre de sujets en attente et leur liste, y compris ceux que la proposition de plan n'a pas retenus.
- Un client qui a des sujets en attente est toujours visible, même si aucun de ses sujets n'est dans la proposition de plan.

#### FR-11 : Écarter un sujet

Je peux écarter un sujet Slack ou manuel qui ne me concerne pas.
- Un sujet écarté ne revient plus dans les propositions de plan.

### F5. Proposition de plan

#### FR-12 : Proposer un plan horodaté

Chaque jour travaillé, Zoltar calcule une proposition de plan. Les calls occupent leurs heures. Les sujets en attente sont placés dans les créneaux laissés libres par les calls. Réalise UJ-1.
- La proposition s'étend d'une heure de début à une heure de fin de journée, toutes deux configurables. `[ASSUMPTION]`
- Les sujets qui ne tiennent plus dans les créneaux libres restants restent en attente et visibles (FR-10).
- Un sujet plus long que le plus grand créneau libre est placé dans ce créneau, avec une durée réduite et la mention « durée réduite ».

#### FR-13 : Ordonner les sujets par règles fixes

Zoltar ordonne les sujets selon des règles fixes, lisibles et configurables. Aucune IA n'intervient.
- Mêmes données en entrée, même proposition de plan en sortie.
- Les règles par défaut :
  1. **Équilibre entre clients** : chaque client qui a des sujets en attente obtient au moins une plage. Cette plage va à son sujet le mieux classé selon les règles 2 à 6. Le contexte perso n'a pas de plage garantie. `[ASSUMPTION]`
  2. **En retard**, du plus ancien au plus récent.
  3. **À échéance aujourd'hui.**
  4. **Sujets Slack de moins de 24 h.**
  5. **Priorité de l'outil de tickets.**
  6. **Ancienneté** du sujet.
- Les règles 2 à 6 s'appliquent dans cet ordre : une règle ne départage que les sujets à égalité sur les précédentes.
- L'équilibre prime sur l'urgence : un sujet en retard peut rester hors de la proposition de plan pour laisser une plage à un autre client. C'est le cœur de la thèse du cockpit.
- Aucun client n'a la priorité sur un autre par défaut.
- Un jeu de données d'exemple, avec plusieurs clients et une journée chargée, produit une proposition de plan attendue et documentée. Il sert de test de référence.

#### FR-14 : Afficher la raison de chaque sujet

Chaque sujet de la proposition de plan affiche sa raison.
- La raison cite la règle appliquée et la donnée qui l'a déclenchée, par exemple « en retard de 2 jours » ou « seul sujet du client 2 ».

#### FR-15 : Proposer une durée

Zoltar propose une durée pour chaque sujet : l'estimation du ticket si l'outil en fournit une, sinon une durée par défaut configurable (Q3).

#### FR-16 : Ajuster puis valider

Je peux modifier la durée et l'heure d'un sujet, retirer un sujet, en ajouter un parmi ceux en attente, puis valider. La proposition validée devient le plan du jour. Réalise UJ-1.
- Les calls ne sont pas modifiables : ils reflètent l'agenda.
- Un sujet retiré reste en attente et pourra être proposé un autre jour.
- Zoltar horodate l'ouverture de la proposition de plan et sa validation (mesure de SM-C1).
- Après validation, une synchronisation ne modifie jamais le plan du jour. Les changements qui le touchent sont signalés sur le plan du jour : un nouveau call qui chevauche une plage, un sujet planifié clos à la source. Je peux alors rouvrir l'ajustement et valider à nouveau.

### F6. Bilan du soir

#### FR-17 : Marquer les sujets

Dans le bilan, je marque chaque sujet planifié comme traité. Tout sujet non marqué est reporté. Réalise UJ-3.
- Un sujet reporté est candidat dans la proposition de plan du prochain jour travaillé à venir, même si je clôture une journée passée.
- Un sujet traité issu d'un ticket redevient candidat dès le prochain jour travaillé à venir, tant que le ticket est ouvert et m'est assigné. Il ne sort des propositions de plan qu'une fois clos à la source.
- Un sujet traité issu de Slack ou d'une saisie manuelle n'est plus proposé.

#### FR-18 : Signaler un sujet découvert en retard

Dans le bilan, je peux signaler un sujet que j'ai découvert alors qu'il était déjà en retard faute de l'avoir vu. Réalise UJ-3.
- Le signalement est conservé dans le journal et compté par mois (SM-2).

#### FR-19 : Ajouter des imprévus

Je peux ajouter au bilan un imprévu, rattaché à un client ou au contexte perso, avec un libellé court. Réalise UJ-3.
- L'imprévu apparaît dans le journal de la journée, avec son client.

#### FR-20 : Clôturer la journée

Je clôture la journée en validant le bilan. Réalise UJ-3.
- Une journée clôturée n'est plus modifiable. `[ASSUMPTION]`
- La clôture rend disponible la proposition de plan du jour travaillé suivant.

#### FR-21 : Imposer la clôture des journées oubliées

À l'ouverture, si un jour travaillé précédent n'est pas clôturé, Zoltar le signale et m'oblige à le clôturer avant d'afficher la proposition de plan. Réalise UJ-3.
- Si plusieurs journées ne sont pas clôturées, elles sont présentées de la plus ancienne à la plus récente.

#### FR-22 : Déclarer un jour non travaillé

Je peux déclarer à l'avance un jour non travaillé (jour férié, congé).
- Ce jour-là, Zoltar ne fait pas la synchronisation de 5 h (FR-3), ne propose pas de plan et ne demande pas de clôture.

### F7. Journal des bilans

#### FR-23 : Conserver chaque bilan

Chaque journée clôturée est conservée dans le journal : date, sujets traités, sujets reportés, sujets découverts en retard et imprévus, chacun avec son client.
- Pour chaque élément, le journal ne garde que la référence, le titre et le client. Aucun contenu de ticket ni de message.

#### FR-24 : Consulter le journal

Je peux consulter le journal sur un intervalle de dates, filtré par client.
- Pour chaque jour de l'intervalle, le journal affiche les éléments de FR-23, groupés par client.

### F9. Pilotage de la brique

(F8 : hors brique 1, voir §6.)

#### FR-25 : Interrupteur de module

Je peux éteindre toute la brique sans redéploiement.
- Brique éteinte : le cockpit est inaccessible, et aucune lecture de source n'est faite pour le compte de la brique 1.
- Les connecteurs appartiennent au noyau. Leur usage par d'autres briques se décidera avec ces briques.
- La rallumer ne demande que de basculer l'interrupteur.

#### FR-26 : Flags de livraison

Une fonctionnalité inachevée peut être cachée en prod par un flag de livraison, puis rendue visible sans redéploiement.
- Je suis le seul à basculer un flag.
- Le flag est testé de bout en bout : désactivé en prod, activable en staging (ADR-0003).
- Le flag est retiré du code une fois la fonctionnalité stable.

## 5. Exigences transverses

- **NFR-1, accès** : moi seul peux accéder à Zoltar. Toute page et toute API demandent une authentification.
- **NFR-2, lecture seule** : Zoltar ne demande aux sources des clients que des droits de lecture. Il n'y écrit jamais.
- **NFR-3, aucune action sans validation** : hors des automatismes décidés dans ce PRD, la synchronisation (FR-3) et le report des sujets non marqués (FR-17), Zoltar n'agit jamais sans ma validation.
- **NFR-4, aucun envoi vers l'extérieur** : Zoltar n'envoie rien automatiquement vers l'extérieur (mail, message, appel d'API en écriture).
  - Seule exception : à la fin d'une synchro planifiée, `zoltar-api sync` envoie au service de surveillance un signal sans corps ni paramètre portant une donnée, et seulement si toutes les sources nécessaires ont été lues depuis moins d'une heure. Elle est actée par l'[ADR-0006](../../../../adr/0006-contrat-execution-etendu.md).
- **NFR-5, contenu non fiable** : tout texte venant d'une source (titre de ticket, message Slack, invitation d'agenda, lien de connexion) est traité comme non fiable.
  - Il est affiché sans être interprété.
  - Aucune règle de Zoltar ne s'exécute à partir de son contenu.
  - Le modèle de menace est la « lethal trifecta » : des données privées, du contenu non fiable et un canal de sortie réunis au même endroit. NFR-2, NFR-4 et l'absence d'IA dans la brique 1 en coupent deux branches.
- **NFR-6, minimisation** : Zoltar ne stocke que les champs nécessaires aux fonctionnalités ci-dessus. Les jetons d'accès aux sources sont chiffrés au repos.
- **NFR-7, fraîcheur** : voir FR-3 et FR-5.
- **NFR-8, restauration** : les données sont sauvegardées chaque jour hors du VPS. Une sauvegarde est prise avant chaque migration de la base. Une restauration est testée au moins une fois par mois. `[ASSUMPTION : perte maximale d'un jour ; restauration en moins de deux heures]`
- **NFR-9, staging** : le staging ne se connecte qu'à des comptes de test (Google, Microsoft, Jira, Linear, Slack). Aucune donnée d'un client ne passe en staging.
- **NFR-10, plateforme et modules** : la brique 1 se branche sur le noyau par un contrat stable. Elle ne modifie pas les autres briques et n'en dépend pas.
- **NFR-11, fuseau horaire** : toutes les heures sont affichées dans le fuseau de Cotonou (UTC+1), quel que soit celui de la source.
- **NFR-12, temps d'affichage** : le cockpit s'affiche en moins de 2 secondes à partir des données synchronisées. `[ASSUMPTION]`

## 6. Périmètre et étapes de livraison

**Dans la brique 1** : F1 à F7 et F9, avec les exigences du §5.

**Étapes** :
1. **La tranche fine** :
   - un seul agenda Google affiché (FR-6), connecté à un compte de test en staging ;
   - en prod, mon agenda Google perso, derrière un flag de livraison `[ASSUMPTION]` ;
   - l'interrupteur de module et la sauvegarde restaurable dès cette étape.

   Comme il s'agit de mon agenda perso, le risque R1 ne bloque pas cette étape.
2. **Le cycle plan et bilan** (F5, F6, F7) sur cet agenda et sur des sujets manuels (FR-9). Le cockpit est utile dès cette étape, sans dépendre de l'accès aux outils des clients.
3. **Les sources des clients**, une par une : agendas Microsoft 365, Google et ICS, Jira, Linear, Slack. Chacune n'est branchée en prod qu'une fois son droit d'accès vérifié (R1).

**Hors périmètre** : rien de ce qui suit ne fait partie de la brique 1. Chaque point pourra devenir une brique après une étude de faisabilité.
- Les mails.
- La recopie du plan du jour dans l'agenda perso ou le Linear perso (F8).
- Une IA, que ce soit pour ordonner les sujets ou pour déduire des tâches d'un call.
- L'écriture dans les outils des clients.
- L'export manuel de métadonnées comme repli d'accès. Seul le repli ICS fait partie de la brique 1.
- Les finances personnelles (brique 2), la génération du rapport mensuel (brique 3) et la veille sur les filières (brique 4).
- L'aide à la décision d'investissement.
- Le mobile, la tablette et la voix, y compris la dictée vocale pour capter l'activité.
- La mesure du temps passé et la replanification automatique en cours de journée.

Seule limite durable : Zoltar n'a qu'un utilisateur, moi.

## 7. Critères de succès

Mesurés sur un mois d'usage.

**Principaux**
- **SM-1** : j'ouvre le cockpit au moins 4 matins sur 5. Valide FR-6, FR-12.
- **SM-2** : aucun sujet découvert en retard faute de l'avoir vu, compté à partir des signalements du bilan (FR-18). Valide FR-5, FR-10, FR-13.
- **SM-3, équilibre** : chaque client qui a eu des sujets en attente dans la semaine a au moins un sujet traité cette semaine-là, d'après le journal. Valide FR-13, FR-23.

**Secondaires**
- **SM-4** : au moins 4 journées sur 5 clôturées le soir même. Valide FR-17 à FR-22.
- **SM-5, labo** :
  - chaque choix de conception compare au moins deux options ;
  - le pari technologique de la brique est conclu par une ADR qui dit ce que nous avons gardé, ce que nous avons rejeté et pourquoi ;
  - cette ADR est assez claire pour que j'explique la technologie sans support.

**Contre-indicateurs, à ne pas optimiser**
- **SM-C1** : ajuster la proposition de plan doit prendre moins de 15 minutes, mesurées entre l'ouverture et la validation (FR-16). Au-delà, la proposition ne sert pas, même si SM-1 est atteint. `[ASSUMPTION : seuil]`
- **SM-C2** : le nombre de sujets traités par jour. Le faire monter pousserait à cocher trop vite ; le but est l'équilibre entre clients (SM-3), pas le volume.

## 8. Risques

- **R1, droit d'accès aux sources des clients.** C'est le risque n° 1.
  - Microsoft 365, Google Workspace et Slack peuvent exiger l'accord d'un administrateur du client, même pour un droit en lecture.
  - Mes contrats peuvent interdire de copier des données d'un client sur mon serveur.
  - À lever source par source avant la prod (§6, étape 3).
  - Replis : l'agenda ICS (dans la brique 1), ou un client réduit à des sujets manuels (FR-2).
- **R2, le labo dévore l'outil.** Avec deux ou trois soirées par semaine, chaque technologie nouvelle retarde la brique. Garde-fou : un seul pari par brique, et le cycle plan et bilan livré tôt (§6, étape 2).
- **R3, migration du client 2 de Jira vers Linear.** Le client 2 aura deux outils de tickets pendant un temps. FR-2 le permet.
- **R4, contenu piégé.** Du code ou un lien malveillant dans une source ; couvert par NFR-5.

## 9. Questions ouvertes

1. **Q1** : le canal `tech-support` est-il dans l'espace Slack d'un client ? Lequel ? Est-il public ou privé ?
2. **Q2** : la règle d'équilibre doit-elle céder devant un retard important, par exemple un sujet en retard de plus de N jours ?
3. **Q3** : quelle durée par défaut pour un sujet sans estimation (FR-15) ?
4. **Q4** : combien de temps garder les données synchronisées qui ont disparu des sources, et le journal d'un client retiré ? À croiser avec mes contrats (R1).
5. **Q5** : quel est le pari technologique de la brique 1 ? À choisir à l'architecture.

## 10. Écarts avec le brief

- **Slack** entre dans la brique 1 (FR-8).
- **Le bilan du soir, la clôture imposée et le journal** sont ajoutés (F6, F7). Ils tranchent la question de la captation de l'activité.
- **Les mails** et la **recopie du plan du jour dans mes outils perso** (F8) sortent de la brique 1 (§6).
- **Le repli ICS** entre dans la brique 1 (FR-2, R1).
- **L'ordre des étapes** change : le cycle plan et bilan passe avant les sources des clients (§6).

## 11. Index des hypothèses

- UJ-2 : le sujet né d'un call est saisi à la main.
- FR-1 : les entrées du journal d'un client retiré sont conservées.
- FR-4 : la synchronisation à la demande.
- FR-6 : les événements refusés ne sont pas affichés.
- FR-8 : chaque message racine devient un sujet ; on ne stocke qu'un extrait court.
- FR-12 : heures de début et de fin de journée configurables.
- FR-13 : le contexte perso n'a pas de plage garantie par la règle d'équilibre.
- FR-20 : une journée clôturée n'est plus modifiable.
- NFR-8 : perte maximale d'un jour, restauration en moins de deux heures.
- NFR-12 : affichage en moins de 2 secondes.
- §6 : en prod, la tranche fine utilise mon agenda Google perso.
- SM-C1 : seuil de 15 minutes.
