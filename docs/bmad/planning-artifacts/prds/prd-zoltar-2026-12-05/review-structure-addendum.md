---
title: "Revue de structure : addendum au PRD de la brique 1"
created: 2026-12-05
---

# Revue de structure : addendum au PRD de la brique 1

**Lecture du document** : ce document sert à l'architecte (et accessoirement à l'UX) de la brique 1, pour retrouver les options écartées, les pistes techniques à vérifier et l'état du marché, sans relire le PRD.

**Modèle de structure retenu** : Référence (accès direct). Le lecteur y vient chercher un point précis (« pourquoi pas d'IA ? », « quel scope OAuth ? »). Le modèle exige un schéma identique d'un élément à l'autre et des renvois explicites. La section « Outils comparables » relève, elle, du modèle Pyramide : la conclusion vient avant les preuves.

**Paramètres** : lecteur humain (valeur par défaut), guide de style Microsoft Writing Style Guide, aucune longueur cible. Total : 835 mots (comptage `word_metrics.py`).

| Pass | Texte d'origine | Texte révisé | Changements |
|---|---|---|---|
| structure | §Outils comparables, L66-75 : blocs « Ce que ces outils font tous » et « Ce qu'aucun ne fait bien, et qui justifie Zoltar » (~45 mots), placés après le tableau | MOVE juste sous la ligne « Recherche web du 2026-12-05… », avant le tableau | C'est la conclusion de la section, et elle arrive après 5 lignes de tableau. En Pyramide, le constat vient d'abord et le tableau le prouve ensuite. Le lecteur pressé obtient la réponse sans lire le tableau. 0 mot. |
| structure | §Options écartées > Report du plan dans l'agenda perso (F8), L30-31 (11 mots + titre) | QUESTION : aligner sur le schéma des trois autres options (**L'option** / **Pourquoi elle est écartée** / **Le choix retenu**), ou CUT, puisque le PRD le dit déjà trois fois (L295, L333, L402) | C'est le seul élément de la section qui sort du schéma commun, et il n'apporte rien de plus que le PRD. Si l'entrée reste, la raison « le cockpit suffit pour commencer » va sous **Pourquoi**. Si elle part, environ -19 mots. |
| structure | §Ordonner les sujets avec une IA (option B), L21-22 : « **L'avantage** » et « **Pourquoi elle est écartée de la brique 1** » | Ajouter en tête « **L'option** : ordonner les sujets avec une IA. », garder **L'avantage** en 2e puce, puis harmoniser le libellé en « **Pourquoi elle est écartée** » (la portée « brique 1 » est déjà dans le titre du document) | Un schéma identique permet de survoler les options. Ici, c'est la seule option sans puce **L'option**. Environ +8 mots. |
| structure | §Pistes techniques, L49, 2e phrase : « Les outils comparables demandent tous davantage, par exemple `Calendars.ReadWrite` chez Motion ou `Group.ReadWrite.All` chez Morgen. » (~17 mots) | MERGE avec le tableau des outils comparables (L61, L64), qui contient déjà ces deux scopes. À la place, renvoyer en une ligne : « (comparaison : voir [Outils comparables](#outils-comparables)) » | La même donnée apparaît dans deux sections. Les pistes techniques doivent dire ce que Zoltar demande, et le tableau ce que demandent les autres. Environ -10 mots. |
| structure | §Outils comparables, L75 : « des replis quand l'administrateur d'un client refuse l'accès (agenda ICS, sujets manuels). Zoltar n'échappe pas lui-même à l'accord de l'administrateur. » | CONDENSE : « des replis quand l'administrateur d'un client refuse l'accès (voir [Pistes techniques](#pistes-techniques-à-vérifier-à-larchitecture)). » | La liste des replis et la limite liée à l'accord de l'administrateur figurent déjà en L49-50. Une seule source de vérité suffit. Environ -8 mots. |
| structure | En-tête, L9, et codes répartis dans le document : R1, R4, FR-5, NFR-3, Q1, F8, « option A/B » | Ajouter une phrase à l'introduction : « Les codes (R1, FR-5, NFR-3, Q1, F8, options A et B) renvoient au [PRD](prd.md). » Si possible, transformer chaque code en lien vers sa section du PRD | Dans un document en accès direct, le lecteur arrive au milieu du texte. Sans ce renvoi, il ne sait pas où trouver les définitions. Environ +15 mots. |
| structure | En-tête, L9 : « Matière utile à l'UX et à l'architecture » | QUESTION : aucune section ne s'adresse clairement à l'UX. Ajouter une ligne de plan (« Options écartées : pour l'UX et l'architecture. Pistes techniques : pour l'architecture. Outils comparables : pour le contexte. ») ou retirer « l'UX » | Le public annoncé ne correspond pas aux sections. Une ligne de plan oriente chaque lecteur vers sa partie. Environ +15 mots. |
| structure | §Pistes techniques, L40-50 : liste à puces dont la 1re puce contient un tableau et un paragraphe | MOVE : remplacer les 4 puces en gras par 4 sous-titres H3, comme dans §Options écartées, et sortir le tableau de la puce | Un tableau imbriqué dans une puce se lit mal et s'affiche mal selon le moteur Markdown. Des H3 donnent aussi des ancres pour les renvois de l'architecture. 0 mot. |
| structure | §Planifier à partir de la durée des tâches, L17, et tableau L64 (Morgen : les tâches en retard passent avant les tâches importantes) | PRESERVE, en ajoutant un lien vers la source « [ses limites](https://www.morgen.so/guides/troubleshooting-the-ai-planner) » à la fin de L17 | La répétition est voulue : la première occurrence argumente, la seconde décrit le marché. Il ne manque que la preuve à l'endroit de l'argument. Environ +2 mots. |
| structure | §Outils comparables, L77-82 : liste « Sources » séparée du tableau | PRESERVE | Mettre des liens dans les cellules alourdirait le tableau. La liste suit l'ordre du tableau, et l'on retrouve facilement la source de chaque ligne. |

## Synthèse

- **10 recommandations** : 1 MOVE de conclusion, 1 MOVE de mise en forme, 1 MERGE, 1 CONDENSE, 2 QUESTION, 2 ajouts de repères, 2 PRESERVE.
- **Effet sur la longueur** : environ -37 mots retirés (dont -19 si F8 est supprimé) et environ +40 mots ajoutés en repères. Bilan quasi nul, autour de 835 mots (±1 %). Le document est déjà dense : le gain porte sur la navigation et la cohérence du schéma, pas sur la longueur.
- **Longueur cible** : aucune n'a été fixée.
- **Compromis de compréhension** : aucun. Aucune recommandation ne supprime d'exemple, d'aide visuelle ou de résumé. La suppression de F8, si elle est retenue, n'enlève qu'un doublon du PRD.
