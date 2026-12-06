---
title: "Réconciliation brief → PRD, brique 1"
created: 2026-12-05
source: ../../briefs/brief-zoltar-2026-12-05/brief.md (et son addendum)
cible: prd.md, addendum.md
arbitre: .memlog.md (les décisions du memlog priment sur le brief)
---

# Réconciliation brief → PRD (brique 1)

Légende : **OK** présent dans le PRD ou son addendum ; **ÉCARTÉ** retiré par une décision du memlog ; **PARTIEL** présent mais affaibli ; **MANQUE** absent sans décision ; **CONTRADICTION** écart avec le brief sans justification dans le memlog.

## 1. Synthèse des points à traiter

| # | Point | Statut | Section du PRD |
|---|---|---|---|
| A | Intention du labo : comprendre les technologies en profondeur pour se préparer à un rôle de tech lead ou de CTO ; ADR qui dit ce qui est gardé, rejeté et pourquoi, assez claire pour expliquer la technologie sans support ; « le reste repose sur des technologies éprouvées » | PARTIEL | §1 Vision (dernier paragraphe), §8 SM-4 |
| B | Principe « une plateforme et des modules » : noyau commun (connecteurs, stockage, tâches planifiées, notifications) et briques branchées par un contrat stable, sans se modifier entre elles | MANQUE | §5 Exigences transverses, §1 Vision |
| C | Posture « Zoltar éclaire, je décide » et « Zoltar n'agit jamais sans ma validation » : jamais formulées comme principe ; seule la lecture seule chez les clients (NFR-2) subsiste | PARTIEL | §1 Vision, §5 (NFR-2), §6 |
| D | « Pas maintenant » incomplet : les briques 2 et 4 et l'aide à la décision d'investissement ne sont pas listées ; seule limite durable « un seul utilisateur » non rappelée comme limite permanente | PARTIEL | §6 Pas maintenant |
| E | Le §11 affirme « le reste du brief est couvert », ce qui est inexact (A à D, et la captation de l'activité ci-dessous) | CONTRADICTION | §11 |

## 2. Brique 1 : le cockpit de la journée

| Élément du brief | Statut | Où / justification |
|---|---|---|
| Tous les calls du jour, tous agendas confondus, avec heure, participants, lien | OK | FR-6, UJ-1 |
| Tickets qui m'attendent chez chaque client : en retard, à échéance, assignés | OK | FR-7 (trois qualificatifs repris tels quels) |
| Proposition de journée découpée en plages par client selon les priorités | OK (affiné) | FR-11 à FR-14 ; ordre par règles fixes (memlog l. 28, 37). Nota : le brief parle de « plages par client », le PRD place des sujets un par un ; l'équilibre entre clients (FR-12 règle 1) en garde l'esprit |
| « Je la modifie, puis je la valide » | OK | FR-15, UJ-1 |
| Report du plan validé dans l'agenda perso ou le Linear perso | ÉCARTÉ | memlog l. 33 ; PRD §6, §9 F9, §11 ; addendum |
| Le client est une notion de premier rang ; un nouveau client = configuration, sans développement de fond | OK | F1, FR-1, FR-2 |
| Tranche fine : un seul agenda Google, compte de test en staging, en prod derrière un flag de livraison | OK | §7 Étape 1 ; memlog l. 7 |
| Mails (cités dans « En bref ») | ÉCARTÉ | memlog l. 26 ; §6 |
| Slack (absent du brief) | Ajout justifié | memlog l. 24 ; FR-8 |
| Bilan du soir, journal, clôture imposée (absents du brief) | Ajouts justifiés | memlog l. 16-22 ; F6, F7 |

Point de cohérence interne : le glossaire (§3) et FR-2 conservent un « contexte perso » (agenda perso, Linear perso) qui servait au report F8. F8 étant sorti, le rôle de ce contexte en brique 1 (lecture des calls perso ? sujets perso ?) n'est décidé ni dans le brief ni dans le memlog.

## 3. Principes de construction

| Principe du brief | Statut | Où / commentaire |
|---|---|---|
| Une plateforme et des modules (noyau commun, briques sans se modifier entre elles ; addendum : contrat stable) | MANQUE | Seule trace : « les connecteurs construits ici serviront aux briques suivantes » (§1). Aucune exigence ne dit que la brique 1 se branche sur un noyau, ni que les connecteurs appartiennent au noyau. C'est pourtant ce qui rend FR-22 (éteindre la brique seule) cohérent |
| Deux sortes de flags : livraison (temporaires, retirés une fois stables) et interrupteurs de module (permanents) | OK | Glossaire, FR-22, FR-23. Nota : le retrait du flag de livraison une fois stable (addendum du brief, ADR-0003) n'est pas repris dans FR-23 |
| Une tranche fine d'abord ; une seule source jusqu'en prod, puis on élargit | OK | §7 |
| Je lis chez mes clients | OK | NFR-2, glossaire « Source » |
| … j'écris chez moi | ÉCARTÉ de fait | F8 sorti (memlog l. 33) |
| Zoltar n'agit jamais sans ma validation | PARTIEL | Implicite (plan validé FR-15, clôture FR-18), jamais énoncé comme invariant. Le report automatique des sujets non marqués (FR-16) est une action automatique, mais décidée explicitement (memlog l. 18) : pas de contradiction, à condition que la règle soit écrite |
| Staging sur comptes de test, prod sur les vrais ; aucune donnée client en staging | OK | NFR-7, §7 |
| Les données se restaurent : sauvegarde hors VPS, restauration testée régulièrement | OK (précisé) | NFR-6 (quotidienne, test mensuel) ; §7 dès l'étape 1 |
| Pratique « promotion sans rebuild » citée comme objet du labo | Hors PRD (acceptable) | Règle déjà en vigueur dans le code (CLAUDE.md) ; relève de l'architecture |

## 4. Double nature, ton et intention

| Idée qualitative | Statut | Commentaire |
|---|---|---|
| Deux raisons d'être assumées : outil quotidien **et** laboratoire | PARTIEL | §1 : « Le cockpit est aussi un terrain d'apprentissage » ; la parité des deux raisons (« j'assume les deux ») est réduite à une phrase secondaire |
| But du labo : comprendre les technologies en profondeur, au-delà de l'acquis, pour se préparer à tech lead / CTO | MANQUE | Rien dans le PRD ; c'est pourtant ce qui justifie SM-4 et R2 |
| Expérimenter des méthodes (BMAD) et des pratiques (flags, promotion sans rebuild) | PARTIEL | §0 cite BMAD ; les flags sont des exigences, pas présentés comme objets d'apprentissage |
| Problème = attention mal répartie, pas temps perdu | OK | §1, mot pour mot ; renforcé par FR-5 (source muette), FR-10, SM-C2 |
| « Zoltar éclaire, je décide » | PARTIEL | Esprit présent (raison affichée FR-13, validation FR-15, pas d'IA), formule absente ; dans le brief elle porte sur l'investissement (hors brique 1) mais exprime une posture générale |
| Chaque brique menée à son terme avant d'ouvrir la suivante | MANQUE | Non rappelé ; utile pour cadrer la fin de la brique 1 (quand est-elle « terminée » ? SM-1 à SM-4 sur un mois) |
| Usage personnel, non destiné au grand public | OK | §2, NFR-1 |

## 5. Critères de succès

| Critère du brief | Statut | Où |
|---|---|---|
| Ouvert au moins 4 matins sur 5 pendant un mois | OK | SM-1, §8 « mesurés sur un mois » |
| Je ne découvre plus en retard le sujet d'un client que je n'avais pas vu | OK | SM-2 (mesure déclarative en hypothèse) |
| Plusieurs approches (au moins deux) avant chaque choix de conception | OK | SM-4 ; addendum (options A/B, Morgen) |
| Un pari par brique, au plus une technologie nouvelle, choisie délibérément | OK | §1, SM-4, R2, Q7 |
| … le reste repose sur des technologies éprouvées | MANQUE | Non repris |
| Chaque expérience se conclut par une ADR : gardé, rejeté, pourquoi ; assez claire pour expliquer la technologie sans support | PARTIEL | SM-4 dit seulement « conclu par une ADR » ; le contenu attendu et le critère « expliquer sans support » sont perdus |
| Chaque brique suivante fixera ses propres critères | Hors périmètre | — |

## 6. Risques et inconnues

| Risque du brief | Statut | Où |
|---|---|---|
| Droit d'accès aux outils des clients, risque n°1, contrat autant que technique, à lever avant la prod | OK | R1, §7 condition ; étendu à Slack (memlog l. 31) |
| Captation de l'activité non tranchée (collecte du soir ou dictée vocale) | PARTIEL | Tranchée de fait par le bilan du soir (memlog l. 18, 22 ; F6, F7), mais le PRD ne dit pas qu'il lève ce risque du brief ni que la dictée vocale est écartée pour la brique 1 (seuls « la voix » §6 et le mobile le couvrent indirectement). Le brief la présentait comme une **expérience** à mener ; le PRD n'en fait pas une |
| Le labo peut dévorer l'outil ; garde-fou « un pari par brique » | OK | R2 |
| Place de l'IA non tranchée, décidée brique par brique, risque d'injection de prompt | OK | memlog l. 28 ; FR-12, §6, NFR-3, addendum option B |

## 7. « Pas maintenant »

| Élément du brief | Statut | Où |
|---|---|---|
| App mobile ou vocale, même partielle | OK | §6 « le mobile, la tablette et la voix » ; memlog l. 9 |
| Briques 2 à 4 | PARTIEL | §6 ne cite que la brique 3 ; finances (2) et veille arachide (4) absentes (implicites par le titre du PRD) |
| Aide à la décision d'investissement : « Zoltar éclaire, je décide » | MANQUE | Absent du §6 |
| Écriture dans les outils des clients | OK | §6, NFR-2 |
| Rien n'est fermé définitivement, étude de faisabilité préalable | OK | §6 phrase d'introduction |
| Seule limite durable : un seul utilisateur | PARTIEL | §2 et NFR-1 disent « un seul utilisateur », sans le qualifier de limite permanente (contrairement aux autres exclusions, révisables) |

## 8. Contradictions et affirmations non sourcées

1. **§11 « Le reste du brief est couvert »** : inexact (voir §1 de ce document). À corriger ou à compléter par la liste des écarts.
2. **Contexte perso (§3, FR-2)** maintenu alors que sa raison d'être (F8) est sortie ; aucune décision du memlog ne lui donne un autre rôle.
3. **R2 « deux ou trois soirées par semaine »** : vient de l'addendum du brief, pas du brief lui-même ; cohérent, simple traçabilité.
4. **Brief « plages par client » vs PRD plages par sujet** : affinement compatible (FR-12 règle 1), non contradictoire, mais non signalé.
5. Aucune autre contradiction : Slack, mails, F8, IA, bilan du soir et journal sont tous justifiés par le memlog.

## 9. Propositions de correction (non appliquées)

- §1 Vision : un paragraphe sur la double nature (outil et labo à parité, but tech lead / CTO) et la posture « Zoltar éclaire, je décide ; il n'agit jamais sans ma validation ».
- §5 : une NFR « plateforme et modules » (la brique 1 se branche sur un noyau commun par un contrat stable ; connecteurs, stockage et tâches planifiées appartiennent au noyau) et une NFR « aucune action sans validation, hors règles explicitement décidées (report FR-16) ».
- §6 : ajouter briques 2 et 4, l'aide à la décision d'investissement, et la dictée vocale comme mode de captation ; rappeler que « un seul utilisateur » est la seule limite durable.
- §8 SM-4 : reprendre le contenu de l'ADR (gardé, rejeté, pourquoi ; explicable sans support) et « le reste sur des technologies éprouvées ».
- §9 : noter que le bilan du soir tranche le risque « captation de l'activité » pour la brique 1.
- §11 : remplacer « le reste du brief est couvert » par la liste des écarts retenus.
- FR-23 : préciser que le flag de livraison est retiré une fois la fonctionnalité stable.
