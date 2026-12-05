---
title: "Addendum au PRD de la brique 1"
created: 2026-12-05
updated: 2026-12-05
---

# Addendum au PRD de la brique 1

Matière utile à l'architecture, qui n'a pas sa place dans le [PRD](prd.md). Complète l'[addendum du brief](../../briefs/brief-zoltar-2026-12-05/addendum.md). Les codes cités (F, FR, NFR, R, Q) renvoient au PRD.

## Options écartées et pourquoi

### Planifier à partir de la durée des tâches (modèle Morgen)
- **L'option** : un planificateur place les tâches selon leur durée estimée et suit le temps réellement passé.
- **Pourquoi elle est écartée** :
  - Linear ne fournit pas d'estimation de durée ;
  - les utilisateurs de Morgen signalent que les tâches en retard y passent avant les tâches importantes ([source](https://www.morgen.so/guides/troubleshooting-the-ai-planner)).
- **Le choix retenu** : un plan horodaté mais indicatif, et un bilan du soir qui marque les sujets traités et reporte les autres. C'est la validation humaine, matin et soir, qui fait avancer les choses, pas le chronomètre.

### Ordonner les sujets avec une IA (option B)
- **L'option** : une IA lit les sujets et propose l'ordre. Elle comprend les nuances du texte (« urgent », « tout est bloqué »).
- **Pourquoi elle est écartée** :
  - les tickets et les messages Slack sont du contenu non fiable, exposé à l'injection de prompt ;
  - le contenu partirait chez un fournisseur d'IA, ce qui touche au risque R1 ;
  - ses résultats ne sont pas reproductibles, donc difficiles à tester ;
  - elle a un coût à chaque appel ;
  - elle serait un deuxième pari technologique, alors que le garde-fou de R2 n'en autorise qu'un par brique.
- **Le choix retenu** : des règles fixes et explicables (option A, FR-13). Je pourrai réévaluer la place de l'IA plus tard.

### Reporter le plan dans l'agenda perso (F8)
- **L'option** : copier le plan validé dans mon agenda perso ou mon Linear perso.
- **Pourquoi elle est écartée** : le cockpit suffit pour commencer.
- **Le choix retenu** : hors brique 1, à reprendre plus tard.

### Livrer toutes les sources avant le plan et le bilan
- **L'option** : brancher toutes les sources, puis construire le plan et le bilan.
- **Pourquoi elle est écartée** : les sources des clients portent le risque R1. Si l'accès était refusé, le cycle plan et bilan, cœur de la valeur, ne serait jamais éprouvé.
- **Le choix retenu** : le cycle plan et bilan sur l'agenda perso et des sujets manuels, avant les sources des clients.

## Pistes techniques (à vérifier à l'architecture)

### Droits minimaux par source

Tous les droits visés sont en lecture seule :

| Source | Droit visé |
|---|---|
| Google Agenda | `calendar.readonly` |
| Microsoft 365 (Graph) | `Calendars.Read` (délégué) |
| Slack | `channels:history` sur le seul canal déclaré ; `groups:history` si le canal est privé (Q1) |
| Jira, Linear | jeton en lecture |

Selon la configuration du tenant, même un droit en lecture peut exiger l'accord d'un administrateur. Les outils comparables demandent tous des droits plus larges (voir « Outils comparables »).

### Replis si l'accès est refusé

Deux replis : l'agenda ICS publié par le client (dans la brique 1), ou un client réduit à des sujets manuels. L'export manuel des métadonnées est hors brique 1.

### Synchronisation

Une tâche planifiée lancée vers 4 h (heure de Cotonou) laisse une marge avant l'échéance de 5 h fixée par FR-3. Les échecs par source sont journalisés et affichés (FR-5).

### Affichage

Tout texte venant d'une source est échappé à l'affichage, pour empêcher l'exécution de code (NFR-5, R4).

## Outils comparables

Recherche web du 5 décembre 2026. Plusieurs sources sont des blogs de concurrents : leurs affirmations sont à revérifier.

**Ce que ces outils font tous** :
- réunir les agendas et les outils de tickets ;
- découper la journée en plages de travail ;
- reporter les tâches non faites.

**Ce qu'aucun ne fait bien, et qui justifie Zoltar** :
- la lecture seule ;
- le cloisonnement par client ;
- l'auto-hébergement ;
- des replis quand l'administrateur d'un client refuse l'accès (voir « Replis si l'accès est refusé »).

| Outil | Comment le plan est construit | Point notable |
|---|---|---|
| Sunsama | Rituel manuel guidé, avec glisser-déposer | Reporte automatiquement les tâches non faites à minuit. Écrit dans Jira quand on coche une tâche. |
| Motion | Planification automatique par IA, replanification continue | Preneur de notes qui crée des tâches à partir des réunions. Demande `Calendars.ReadWrite` et l'accord d'un administrateur Microsoft 365. |
| Reclaim.ai | Algorithme qui place les tâches selon la priorité et le temps libre | Lit et écrit dans l'agenda. Remplaçant désigné de Clockwise (fermé en mars 2026). |
| Akiflow | Boîte de réception unifiée (y compris Slack), puis découpage manuel de la journée | Synchronisations souvent à sens unique, et synchronisation Linear instable. |
| Morgen | Une IA propose, l'utilisateur valide | Les tâches en retard passent avant les tâches importantes. Demande `Group.ReadWrite.All`. |

Sources :
- Sunsama : [report des tâches](https://help.sunsama.com/docs/task-rollover-and-recurring-tasks-the-basics), [Jira](https://www.sunsama.com/integrations/jira)
- Motion : [preneur de notes](https://www.usemotion.com/ai-notetaker), [accord administrateur M365](https://www.usemotion.com/help/time-management/all-things-calendars/reference-all-things-calendars/all-things-microsoft/addressing-need-admin-approval-error-microsoft-365-calendar-sync)
- Reclaim.ai : [Google Agenda](https://reclaim.ai/integrations/google-calendar), [fermeture de Clockwise](https://reclaim.ai/blog/clockwise-shutdown-news)
- Akiflow : [avis Capterra](https://www.capterra.com/p/232035/Akiflow/reviews/Capterra___6406219/), [synchro Linear](https://akiflow.canny.io/features-and-improvements-request/p/akiflow-not-always-synching-with-linear)
- Morgen : [planificateur IA](https://www.morgen.so/guides/plan-your-day-using-the-ai-planner), [ses limites](https://www.morgen.so/guides/troubleshooting-the-ai-planner), [accord administrateur Outlook](https://www.morgen.so/guides/outlook-morgen-admin-consent-guide)
