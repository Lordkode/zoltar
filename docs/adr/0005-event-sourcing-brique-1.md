# ADR-0005 — Event sourcing pour les décisions du cockpit (brique 1)

- Statut : accepté
- Date : 2026-12-05
- Source : [ossature d'architecture de la brique 1](../bmad/planning-artifacts/architecture/architecture-zoltar-2026-12-05/ARCHITECTURE-SPINE.md) (AD-4 à AD-9, AD-20, AD-23, AD-24), qui propose ; cette ADR acte (ADR-0003)

## Contexte

La brique 1 de Zoltar est le cockpit de la journée ([PRD](../bmad/planning-artifacts/prds/prd-zoltar-2026-12-05/prd.md)). Le cycle est le suivant :
- le matin, Zoltar propose un plan horodaté, que j'ajuste puis valide ;
- le soir, je fais le bilan : sujets traités, sujets reportés, imprévus, sujets découverts en retard. Puis je clôture la journée ;
- les bilans forment un journal par client, qui servira au rapport mensuel (brique 3).

Le PRD impose un **seul pari technologique par brique** (R2) et laisse son choix à l'architecture (Q5). Zoltar est aussi un laboratoire : le pari doit apprendre quelque chose de durable, sans retarder l'outil.

Plusieurs exigences portent sur l'historique plutôt que sur l'état courant :
- une journée clôturée n'est plus modifiable (FR-20) ;
- la synchronisation ne modifie jamais un plan validé (FR-16) ;
- le journal (FR-23) et les mesures SM-2, SM-3 et SM-C1 se calculent sur le passé.

Deux contraintes pèsent en sens inverse :
- un contrat peut m'obliger à effacer les données d'un client (R1, Q4) ;
- le VPS est petit : 256 Mo pour l'api en staging.

## Options étudiées

### A. Event sourcing sur Postgres, avec CQRS léger (retenue)
Les décisions sont enregistrées comme une suite d'événements, qu'on ne modifie jamais. Les écrans lisent des projections calculées à partir de ces événements.
- Il épouse le domaine : états d'un sujet, journée figée, journal et mesures sont des projections de l'historique.
- Il n'ajoute aucune infrastructure : tout vit dans le Postgres existant.
- Le risque est la complexité accidentelle : modélisation des événements, évolution de leur format, reconstruction des projections.

### B. NATS JetStream entre le noyau et les briques
- Il rend concret le contrat entre le noyau et les briques (NFR-10).
- Mais il ajoute un serveur, et il paie la distribution alors qu'il n'y a qu'un processus et qu'une brique.
- C'est un meilleur pari pour une brique où plusieurs modules consommeront les mêmes données.

### C. Temporal pour la synchronisation
- Il apporte l'exécution durable, avec reprise sur panne.
- Mais il demande plusieurs centaines de Mo, ce qui est incompatible avec les limites du VPS, et il est disproportionné pour une synchronisation par nuit.

### D. Hypermedia (htmx) ou OpenTelemetry
- Ces paris touchent l'interface ou l'observabilité, pas le modèle du domaine.
- Le front sera une SPA React, et l'observabilité relève d'un chantier d'exploitation.

## Décision

**Option A.** Le périmètre est volontairement limité.

### Ce qui est en événements, et seulement cela
Les **décisions de l'utilisateur** dans le module `cockpit` :

| Flux | Clé | Événements |
| --- | --- | --- |
| `day` | date civile (Africa/Porto-Novo) | `proposal_opened`, `plan_validated`, `plan_reopened`, `topic_handled`, `topic_found_late`, `unplanned_added`, `day_closed` |
| `topic` | identifiant du sujet | `manual_topic_created`, `topic_discovered` (sujet Slack), `topic_dismissed` |
| `calendar` | unique | `day_off_declared`, `day_off_withdrawn` |

L'état synchronisé des sources (calls, tickets, messages) reste en **photos** : des tables classiques du module `noyau`, remplacées à chaque lecture réussie. La vérité de ces données est chez le client. Les mettre en événements produirait des milliers d'événements sans valeur, et conserverait de façon immuable des données qu'on peut devoir effacer.

Les états dérivés, comme « reporté », « clos à la source » ou « en retard », ne sont **jamais enregistrés**. Ils sont calculés à la lecture par une seule fonction du domaine (`TopicState`).

### Agrégats et concurrence
- Chaque flux garantit ses propres règles :
  - le flux `day` suit un automate unique : ouverte, validée, rouverte, close. Une journée close est figée ;
  - le flux `topic` garantit qu'un sujet écarté ne revient plus.
- Chaque ajout vérifie la version attendue du flux (concurrence optimiste) : en cas de conflit, rien n'est écrit.
- Les règles entre journées (J doit être close avant de valider J+1) sont vérifiées par la commande, sous un verrou consultatif.

### Un seul chemin d'écriture, des projections synchrones
- Une commande charge le flux, décide dans le domaine (Go pur), puis écrit les événements **et** les projections dans la même transaction.
- Une projection n'est écrite que par son projecteur, à partir des seuls événements.
- `zoltar-api rebuild-projections` reconstruit toutes les projections de zéro, et un test le vérifie.

### Aucun texte effaçable dans un événement
- Un événement ne contient que des identifiants, des dates, des durées, des codes et des nombres.
- Les références et titres venant des sources vont dans `cockpit.topic_refs`, et les textes que je saisis (sujets manuels, imprévus) dans `cockpit.labels`. Ce sont deux tables classiques, effaçables par client.
- Effacer un client supprime ces lignes : les événements restent, mais ne disent plus rien de lui.

### Format
- Un magasin d'événements générique, dans `internal/platform/eventstore`, sans notion métier.
- Les tables d'événements d'un module vivent dans son schéma.
- Les types s'écrivent en `snake_case` anglais, au participe passé.
- Un type publié ne change jamais : pour le faire évoluer, on crée une nouvelle version de schéma, convertie à la lecture.
- Pas d'instantanés d'agrégats : les flux restent courts (un par jour, un par sujet).

## Conséquences

- (+) Le journal, la clôture figée et les mesures (SM-2, SM-3, SM-C1) découlent de l'historique, sans code dédié à l'audit. Une nouvelle mesure peut se calculer sur tout le passé.
- (+) Aucun nouveau service sur le VPS ; la sauvegarde de Postgres couvre tout.
- (+) Le domaine est pur et rejouable : une commande se teste par « étant donné ces événements, quand je fais ceci, alors ces événements ».
- (−) Plus de code qu'un CRUD : magasin d'événements, projecteurs, reconstruction, automate.
- (−) Une erreur de modélisation d'un événement coûte cher, parce qu'il est conservé pour toujours. Il faudra ajouter de nouvelles versions plutôt que corriger.
- (−) Deux modèles coexistent : les événements dans le cockpit, les photos et la configuration en tables classiques. La règle de répartition (AD-4 de l'ossature) doit être respectée dans chaque story.
- (−) Les projections synchrones ne m'apprennent pas la cohérence éventuelle. Les projections asynchrones restent une piste de labo, une fois le cycle plan et bilan utilisé au quotidien.
- (−) La traçabilité des textes est partielle : effacer un client laisse dans les flux des identifiants sans libellé. C'est le comportement voulu.

## Suivi

Ce pari sera conclu par une ADR après un mois d'usage du cycle plan et bilan (SM-5) : ce que nous avons gardé, ce que nous avons rejeté, et pourquoi. Elle devra être assez claire pour expliquer l'event sourcing sans support.
