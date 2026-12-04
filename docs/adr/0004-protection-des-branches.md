# ADR-0004 — Protection des branches `develop` et `main`

- Statut : accepté
- Date : 2026-12-05
- Complète : ADR-0002 (conséquence « un push direct sur `develop` n'est pas testé »)

## Contexte
Avec la CI Jenkins (ADR-0002), les tests, le lint et le smoke test ne tournent que sur les PR. Un push direct sur `develop` ou `main` échappait donc à toute vérification.

Par ailleurs, la branche `main` a disparu de GitHub, sans doute à la suite d'une suppression manuelle. Elle a été recréée le 2026-12-04 à partir de la copie locale (`27f565e`). Sans `main`, il n'y a plus de promotion vers la prod.

Le dépôt n'a qu'un contributeur : GitHub ne permet pas d'approuver sa propre PR.

## Décision
Les branches `develop` et `main` sont protégées sur GitHub, avec les mêmes règles :
- **PR obligatoire**, sans approbation exigée (zéro approbation, puisqu'il n'y a qu'un contributeur) ;
- **statut Jenkins exigé** : `continuous-integration/jenkins/pr-head`, publié par le job multibranche sur la tête de la PR ;
- **branche à jour** avec sa cible avant le merge (*strict*), pour que le statut porte sur le code qui sera réellement mergé ;
- **discussions résolues** avant le merge ;
- **force-push et suppression interdits** ;
- **règles appliquées aux administrateurs**.

Le statut de branche (`continuous-integration/jenkins/branch`) n'est pas exigé. Il est publié après le merge et ne peut donc pas le conditionner.

La configuration se fait par l'API GitHub, avec `gh api -X PUT repos/Lordkode/zoltar/branches/<branche>/protection`. Le corps de la requête reprend les règles ci-dessus.

## Conséquences
- (+) Tout changement de `develop` et de `main` passe par une PR validée par Jenkins, y compris les PR de release et les back-merges de hotfix.
- (+) `main` et `develop` ne peuvent plus être supprimées ni réécrites.
- (−) Si Jenkins est indisponible, aucun merge n'est possible. Pour dépanner : désactiver temporairement l'application aux administrateurs dans *Settings → Branches*, merger, puis la réactiver. Chaque usage est une exception, à noter dans la PR.
- (−) Une PR en retard sur sa cible doit être mise à jour (*Update branch*), ce qui relance un build Jenkins (0 à 2 minutes d'attente, plus la durée du build).
- (−) La configuration vit sur GitHub et non dans le repo. Cette ADR en est la référence. Une dérive se vérifie avec `gh api repos/Lordkode/zoltar/branches/<branche>/protection`.
