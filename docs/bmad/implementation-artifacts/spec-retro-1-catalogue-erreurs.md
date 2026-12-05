---
title: 'Correctif de la rétrospective de l''epic 1 : catalogue des erreurs transverses'
type: 'refactor'
created: '2026-12-05'
status: 'done'
route: 'oneshot'
review_loop_iteration: 0
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** La rétrospective de l'epic 1 (`epic-1-retro-2026-12-05.md`, action 5) relève trois défauts :
- **F11 :** les erreurs transverses sont recréées story par story. `database_unavailable` est construite 4 fois, `not_found` et `unauthenticated` 2 fois chacune, et le délai de 2 s des requêtes en base est écrit à plusieurs endroits. Les messages peuvent diverger sans qu'aucun test ne le voie, et le front (epic 6) le découvrirait.
- **F7 :** le message de `module_disabled` contient le littéral `{module}`, qui n'est jamais remplacé.
- **F8 :** le commentaire de `MinSchemaVersion` dit « ne dépasse jamais `Latest()` », alors que le test exige l'égalité.

**Approach:**
- **F11 :** `httpx` porte le catalogue des erreurs transverses (`database_unavailable`, `not_found`, `unauthenticated`) et un délai commun pour les requêtes en base d'un appel HTTP. Les modules réutilisent ces valeurs au lieu de les reconstruire. Un test parcourt le code et vérifie que chaque code d'erreur construit avec `httpx` figure dans le README. Codes, statuts et messages restent les mêmes.
- **F7 :** le message de `module_disabled` nomme la brique concernée.
- **F8 :** le commentaire de `MinSchemaVersion` dit ce que le test vérifie.

</frozen-after-approval>

## Implementation Notes

- **F11** : `httpx.ErrDatabaseUnavailable`, `httpx.ErrNotFound`, `httpx.ErrUnauthenticated` et `httpx.DBTimeout` (2 s). Les variables locales (`errDatabase`, `errSwitchesDatabase`, `errNotFound`, `errUnauthenticated`) et les constantes (`dbTimeout`, `checkTimeout`, `SchemaCheckTimeout`) restent, mais pointent vers le catalogue : diff minimal, et `errors.Is(err, errDatabase)` (`access/handlers.go`) garde son sens. Les `2*time.Second` de `httpapi` (readyz, chaîne `/api`, interrupteur) passent à `httpx.DBTimeout`. Celui de `cmd/zoltar-api` (healthcheck) ne touche pas la base et reste.
- **Test des codes** : `TestCodesDocumentedInREADME` (`internal/platform/httpx/codes_test.go`) parcourt `internal/` et `cmd/` (hors tests et `testdata/`) et vérifie que chaque code construit avec un constructeur de `httpx` figure dans le README entre accents graves. Les 21 codes y étaient déjà. Vérifié par mutation : en renommant `client_name_taken` dans le README, le test échoue. Limite : un code passé autrement qu'en littéral échapperait au parcours.
- **F7** : `moduleDisabled(name)` construit le message une fois par brique, au montage. `TestModuleGate` vérifie que le message contient `POST /api/admin/modules/cockpit/enable`.
- **F8** : le commentaire de `MinSchemaVersion` reprend la règle du test (égalité avec `Latest()`, valeur plus basse : modifier le test).
- Après revue : `TestCatalogue` fige statut, code et message des trois erreurs du catalogue ; `TestModuleDisabledNamesBrick` vérifie le message pour deux noms de brique ; le README dit que le message de `module_disabled` donne la route qui rallume la brique.

## Review Triage Log

Revue : Blind Hunter seul (voie courte). 11 remarques.

| # | Remarque | Verdict | Preuve | Route |
|---|---|---|---|---|
| 1 | Commentaire de `TestEmbedded` toujours en « ≤ » | low | `migrations_test.go:8-9` | patch |
| 2 | `errors.Is(err, errDatabase)` dans `access.fail` élargi au pointeur partagé | false | `fail` ne reçoit que des erreurs produites par `access` ; même résultat qu'avant | rejet |
| 3 | Erreurs du catalogue exportées et modifiables | low | Seule garde : le commentaire | patch (`TestCatalogue` fige leurs valeurs) |
| 4 | Aucun test ne fige statut et message du catalogue | medium | `TestCodesDocumentedInREADME` ne voit que les codes | patch (`TestCatalogue`) |
| 5 | Expression du test sans limite de mot ; pas de sens inverse | low | `isNotFound("x"` serait pris pour un code | patch (`\b`) ; sens inverse rejeté (le README cite bien d'autres termes entre accents graves) |
| 6 | Parcours du dépôt depuis un test de `platform` | low | `archtest` est dédié à AD-1 (imports) ; le chemin relatif échoue bruyamment si `httpx` bouge | rejet |
| 7 | `DBTimeout` hors du rôle de `httpx` ; couplage avec `SchemaCheckTimeout` muet | low | Place fixée par l'intention ; couplage réel | patch (commentaire de `SchemaCheckTimeout`) |
| 8 | Alias locaux qui masquent le catalogue | low | Voulu : diff minimal, `errors.Is` local | rejet |
| 9 | `CLAUDE.md` et README non mis à jour | low | `CLAUDE.md` réservé ; ligne `module_disabled` du README imprécise | patch (README) ; defer (`CLAUDE.md`) |
| 10 | Spec non finalisée, seuil de 3 codes | false | Finalisée à cette étape ; un seuil exact casserait à chaque nouveau code | rejet |
| 11 | Test F7 avec une seule brique | low | Ne distingue pas un message figé sur `cockpit` | patch (`TestModuleDisabledNamesBrick`) |
