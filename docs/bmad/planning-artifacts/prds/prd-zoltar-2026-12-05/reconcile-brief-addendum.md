---
title: "Réconciliation : addendum du brief → PRD brique 1"
created: 2026-12-05
source: ../../briefs/brief-zoltar-2026-12-05/addendum.md
---

# Réconciliation : addendum du brief → PRD brique 1

Source : [addendum du brief](../../briefs/brief-zoltar-2026-12-05/addendum.md). Comparé au [PRD](prd.md), à son [addendum](addendum.md) et au `.memlog.md` (qui prime).

Hors périmètre, donc ignorés : paysage des outils comparables (OpenClaw, Khoj, finances, n8n), veille arachide.

Légende : ✅ couvert · ⚠️ partiel · ❌ absent · 🚫 écarté par le memlog

## 1. Détail des principes de construction

| Élément de l'addendum du brief | Statut | Où dans le PRD / memlog | Remarque |
|---|---|---|---|
| Plateforme (noyau : connecteurs, stockage, tâches planifiées, notifications) et modules branchés par un **contrat stable** | ❌ | — (seulement §1 : « Les connecteurs construits ici serviront aux briques suivantes ») | Aucune exigence ni contrainte sur un noyau partagé ou sur un contrat de module. Rien non plus dans l'addendum du PRD. Conséquence : on ne sait pas si les connecteurs (F2) appartiennent au noyau ou à la brique 1. |
| Flags de livraison temporaires, **retirés une fois stables** (ADR-0003) | ⚠️ | Glossaire §3, FR-23, §7 étape 1 | Le caractère temporaire est dans le glossaire, mais FR-23 ne prévoit pas le retrait du flag et ne cite pas ADR-0003 (`zoltar/docs/adr/0003-methode-bmad.md` : le premier palier inclut un flag testé de bout en bout, désactivé en prod et activable en staging ; voir aussi ADR-0004 de zoltar-infra). |
| Interrupteurs de module (*kill switch*) permanents, sans redéploiement | ✅ | Glossaire §3, FR-22 | Tension possible avec le principe plateforme : FR-22 dit qu'une brique éteinte ne lit plus aucune source. Si les connecteurs relèvent du noyau et servent d'autres briques, éteindre la brique 1 ne devrait pas couper la synchronisation des autres. À trancher à l'architecture. |
| Tranche fine : une seule source à travers toutes les couches jusqu'en prod | ✅ | §7 étape 1 ; memlog l. 7 | Ambiguïté : quel agenda Google en prod ? Si c'est celui d'un client, la condition R1 du §7 s'applique avant l'étape 1. Si c'est l'agenda perso, il faut le dire. |
| Je lis chez mes clients… | ✅ | NFR-2, glossaire « Source », §6 | — |
| … j'écris chez moi (agenda perso, Linear perso) | 🚫 | Memlog l. 33 (F8 sorti) ; PRD §6, §11 | Écart assumé et documenté. |
| Staging sur comptes de test (compte Google, compte Microsoft, Jira gratuit) | ⚠️ | NFR-7, §7 | Le principe est repris. Mais la liste du brief ne couvre ni **Slack** (entré dans la brique 1, memlog l. 24) ni **Linear** (FR-2, R3). Il faut un espace Slack de test et un Linear de test. |
| Restauration : base corrompue, VPS perdu, migration ratée ; une sauvegarde jamais restaurée n'en est pas une | ⚠️ | NFR-6, §7 étape 1 | Sauvegarde quotidienne hors VPS et test mensuel couverts. Le cas **migration ratée** (sauvegarde avant chaque migration de schéma) n'est pas mentionné. |

## 2. Détail des risques

| Élément | Statut | Où | Remarque |
|---|---|---|---|
| Consentement admin M365 / Google Workspace, tenants différents | ✅ | R1 ; addendum PRD « Droits minimaux » | Étendu à Slack (memlog l. 31). |
| Contrats interdisant de copier les données d'un client sur un serveur perso | ✅ | R1 ; NFR-4, FR-20 (minimisation) | — |
| Replis : ICS publié, seules métadonnées | ✅ | R1 ; addendum PRD « Replis » | — |
| Captation de l'activité : la brique 1 construit les connecteurs nécessaires à la collecte du soir, prépare le rapport d'activité | ✅ | §1 Vision, F6, F7 (FR-20, FR-21) ; memlog l. 22 | Couvert sur le plan des données (journal). La réutilisabilité des connecteurs n'est pas exigée (voir le principe plateforme). |
| Le labo dévore l'outil | ✅ | R2, SM-4, Q7, §1 | — |

## 3. Contrainte de sécurité

| Élément | Statut | Où | Remarque |
|---|---|---|---|
| Modèle de menace « lethal trifecta » (données privées + contenu non fiable + canal de sortie) | ⚠️ | Addendum PRD (option B : injection de prompt) ; memlog l. 28 | Pas d'IA dans la brique 1, donc la trifecta est évitée par construction. Mais le modèle de menace n'est nommé nulle part dans le PRD. R4 ne parle que de code exécuté à l'affichage. |
| Attaque par invitation d'agenda piégée | ⚠️ | NFR-3 (cite « invitation ») | Rien ne couvre un **lien de connexion piégé** dans une invitation reçue d'un inconnu. FR-6 affiche ce lien et le rend cliquable. R4 ne cite que tickets et Slack, pas les invitations. |
| Attaque par mail piégé (OpenClaw) | 🚫 | Memlog l. 26 (mails hors brique 1) ; §6 | — |
| Piste : lecture seule | ✅ | NFR-2 | — |
| Piste : aucun envoi automatique | ⚠️ | Implicite (F8 et mails sortis, §6) | Aucune exigence explicite du type « Zoltar n'émet rien vers l'extérieur, hormis la lecture des sources ». Le noyau du brief prévoit des notifications : leur canal n'est pas cadré. |
| Piste : LLM de synthèse sans outil d'écriture ni sortie réseau | 🚫 | Memlog l. 28 ; FR-12 ; §6 | Pas de LLM dans la brique 1. |
| Piste : contenu des mails et des invitations non fiable | ✅ | NFR-3 | — |
| Piste : politique déterministe plutôt que consignes dans le prompt | ✅ | FR-12 (règles fixes, reproductibles) | — |
| Serveur MCP Gmail | 🚫 | Memlog l. 26 | Mails hors brique 1. |

## 4. Manques et contradictions à traiter

1. **Plateforme et modules à contrat stable absents** (§1, §4 F9, §7). Ajouter une contrainte (par exemple une NFR) : la brique 1 se branche sur un noyau par un contrat stable, et les connecteurs sont réutilisables. Préciser ensuite comment FR-22 (interrupteur) s'articule avec des connecteurs du noyau.
2. **Sécurité incomplète** (§5 NFR-3, §9 R4). Nommer le modèle de menace (lethal trifecta), étendre R4 aux invitations d'agenda (liens de connexion piégés, FR-6) et poser une exigence « aucun envoi sortant automatique ».
3. **Comptes de test incomplets** (NFR-7, §7). Le brief ne liste que Google, Microsoft et Jira. Ajouter Slack et Linear, entrés dans la brique 1.
4. **Flags de livraison** (FR-23). Ajouter l'obligation de retirer le flag une fois la fonctionnalité stable, et le critère d'ADR-0003 : flag testé de bout en bout, désactivé en prod, activable en staging.
5. **Points mineurs** : NFR-6 sans le cas « migration ratée » ; §7 étape 1 ne dit pas si l'agenda Google en prod est perso ou client (lien avec la condition R1).
