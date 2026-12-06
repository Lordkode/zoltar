---
title: "Product Brief : Zoltar"
status: final
created: 2026-12-05
updated: 2026-12-05
---

# Product Brief : Zoltar

## En bref

Zoltar est mon centre nerveux personnel. Il rassemble en un seul endroit ce qui est aujourd'hui dispersé :
- les agendas, boîtes mail et outils de tickets de mes clients ;
- mes finances et mes investissements ;
- la veille sur les filières où je compte investir.

Il n'est pas destiné au grand public. Il a deux raisons d'être, et j'assume les deux :
- **un outil que j'utilise chaque jour** ;
- **mon laboratoire**, où nous expérimentons des méthodes (BMAD), des pratiques (feature flags, promotion sans rebuild) et des architectures. Je veux y comprendre les technologies en profondeur, au-delà de ce que je sais déjà faire, pour me préparer à des rôles de tech lead ou de CTO.

Zoltar se construit brique par brique, et chaque brique est menée à son terme avant d'ouvrir la suivante :
1. **le cockpit de la journée** : tous mes agendas, les tickets de chaque client, et une journée découpée selon les priorités ;
2. les finances personnelles ;
3. le rapport d'activité mensuel, joint aux factures ;
4. la veille sur les filières, l'arachide d'abord.

## Le problème

Je suis consultant et je travaille aujourd'hui pour deux entreprises, peut-être davantage demain. Chacune a ses outils :

| Client | Agenda et mail | Tickets |
|---|---|---|
| Client 1 | Outlook (Microsoft 365) | Jira |
| Client 2 | Google Workspace | Jira, bientôt Linear |

Le problème n'est pas tant le temps perdu que **l'attention mal répartie**. Le matin, j'ouvre les outils du premier client, je vois ce qui est en retard, et je m'y consacre toute la journée. Pendant ce temps, les sujets de l'autre client attendent sans que je les voie. Aucun outil ne me montre l'ensemble, donc je ne peux pas arbitrer.

Le même éparpillement revient à d'autres échelles :
- **en fin de mois**, je dois reconstituer ce que j'ai fait pour chaque client afin de joindre un rapport d'activité à ma facture ;
- **mes finances** ne sont suivies nulle part de façon consolidée ;
- **le projet d'usine de transformation de l'arachide**, prévu d'ici cinq ans, demande une connaissance de la filière (Bénin et monde) qui ne s'accumule pas toute seule.

Aucun outil existant ne couvre l'ensemble. Les assistants personnels généralistes posent de vrais problèmes de sécurité dès qu'ils lisent les mails (voir l'[addendum](addendum.md)). Les outils de finances perso ne savent rien de mon travail.

## Brique 1 : le cockpit de la journée

Quand je me connecte le matin, Zoltar me montre :
- **tous mes calls du jour**, tous agendas confondus, avec l'heure, les participants et le lien de connexion ;
- **les tickets qui m'attendent chez chaque client** : en retard, à échéance, assignés ;
- **une proposition de journée**, découpée en plages par client selon les priorités. Je la modifie, puis je la valide.

Le plan validé pourra être reporté dans mon agenda perso ou dans mon Linear perso. Nous choisirons à la conception.

Le client est une notion de premier rang : en ajouter un nouveau, avec ses propres outils, ne doit demander que de la configuration, sans nouveau développement de fond.

Tranche fine (voir les principes) : un seul agenda Google, branché sur un compte de test en staging et affiché en prod derrière un flag de livraison.

## Pas maintenant

Je ne ferme aucune porte définitivement : tout ce qui suit pourra devenir une brique, après une étude de faisabilité. Mais rien de cela ne fait partie de la brique 1 :
- une app mobile ou vocale, même partielle, au service d'une brique ;
- les briques 2 à 4 ;
- l'aide à la décision d'investissement : Zoltar éclaire, je décide ;
- l'écriture dans les outils des clients.

Seule limite durable : Zoltar n'a qu'un utilisateur, moi.

## Principes de construction

- **Une plateforme et des modules.** Un noyau commun, et des briques qui s'y branchent sans se modifier entre elles.
- **Deux sortes de flags.** Des flags de livraison, temporaires, et des interrupteurs de module, permanents, qui éteignent une brique entière.
- **Une tranche fine d'abord.** Une seule source va jusqu'en prod, puis nous élargissons.
- **Je lis chez mes clients, j'écris chez moi.** Zoltar n'agit jamais sans ma validation.
- **Le staging tourne sur des comptes de test, la prod sur les vrais.** Aucune donnée d'un client ne passe en staging.
- **Les données se restaurent.** Les sauvegardes sont stockées hors du VPS, et la restauration est testée régulièrement.

Le détail de ces principes est dans l'[addendum](addendum.md).

## Critères de succès

**Zoltar m'est utile.** Pour la brique 1 :
- je l'ouvre au moins quatre matins sur cinq pendant un mois ;
- je ne découvre plus en retard le sujet d'un client que je n'avais pas vu.

Chaque brique suivante fixera ses propres critères avant de commencer.

**Zoltar m'apprend quelque chose.**
- **Plusieurs approches avant chaque choix.** À chaque étape de conception, nous comparons au moins deux options et leurs compromis avant de trancher.
- **Un pari par brique.** Chaque brique introduit au plus une technologie ou une approche nouvelle, choisie délibérément. Le reste repose sur des technologies éprouvées.
- **Chaque expérience se conclut par une ADR.** Elle dit ce que nous avons gardé, ce que nous avons rejeté et pourquoi. Elle doit être assez claire pour que je puisse expliquer le fonctionnement de la technologie sans support.

## Risques et inconnues

- **Le droit d'accès aux outils des clients n'est pas vérifié.** C'est le risque numéro un de la brique 1, à lever avant de brancher la prod. C'est une question de contrat autant que de technique.
- **La captation de mon activité n'est pas tranchée.** Elle nourrira le rapport mensuel. Deux expériences sont possibles : une collecte chaque soir ou la dictée vocale.
- **Le labo peut dévorer l'outil.** Le garde-fou est la règle « un pari par brique ».
- **La place de l'IA n'est pas tranchée.** Nous la déciderons brique par brique, en tenant compte du risque d'injection de prompt.

## Vision

Dans trois ans, Zoltar est le centre nerveux auquel se branchent toutes mes interfaces : le web, le mobile, la tablette, la voix.
- Le 1er du mois, mon rapport d'activité pour chaque client est prêt avant même que je l'ouvre.
- Quand je lancerai l'usine de transformation de l'arachide, j'aurai déjà plusieurs années de données et de veille sur la filière.
- Chaque brique a laissé derrière elle une ADR, une technologie que je maîtrise vraiment et une décision que je sais défendre.
