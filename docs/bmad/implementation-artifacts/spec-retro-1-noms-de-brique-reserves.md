---
title: 'Correctif de la rétrospective de l''epic 1 : noms de brique réservés reliés aux routes du noyau'
type: 'bugfix'
created: '2026-12-05'
status: 'done'
route: 'oneshot'
review_loop_iteration: 0
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** La rétrospective de l'epic 1 (`epic-1-retro-2026-12-05.md`, F3, action 3) relève que la liste des noms de brique réservés (`reserved`, `internal/noyau/internal/switches/switches.go`) est écrite à la main. Aucun test ne la relie aux routes `/api/<x>` que `httpapi.NewHandler` monte pour le noyau. Une route ajoutée au noyau à l'epic 2 pourrait être masquée par une brique du même nom sans qu'aucun test n'échoue.

**Approach:** Les routes du noyau sous `/api` sont décrites dans une seule table de `httpapi`. Cette table sert à les monter et à en déduire les premiers segments (`me`, `logout`, `admin`, `flags`). Le noyau expose sa liste de noms réservés. Un test dans `cmd/zoltar-api` vérifie que chaque premier segment d'une route du noyau est un nom réservé. Il échoue si une route arrive sans réservation. Les réservations sans route (`sync`, `noyau`) restent permises : elles anticipent des routes à venir.

</frozen-after-approval>

## Implementation Notes

- `httpapi.coreRoutes` est la table unique des routes du noyau sous `/api` (méthode, chemin, sélecteur de handler `func(Access, Admin) http.HandlerFunc`), lisible sans instance. `NewHandler` la monte ; `httpapi.CoreAPIPrefixes()` en tire les premiers segments, triés et uniques.
- `switches.Reserved()` et `noyau.ReservedBrickNames()` exposent la liste `reserved`, triée ; la liste elle-même ne change pas.
- `TestCoreRoutesReserved` (`cmd/zoltar-api/main_test.go`) : chaque préfixe du noyau est réservé, et aucune brique montée par `cmd` (`mountedBricks`) ne prend un préfixe du noyau. Vérifié par mutation : sans `flags` dans `reserved`, le test échoue sur `/api/flags`.
- Hors table : `/auth/*`, `/healthz`, `/readyz`, `/version` ne sont pas sous `/api` et ne concernent pas les briques.
- Après revue : le test vérifie aussi que chaque premier segment a la forme d'un nom de brique (un chemin hors `/api/`, un segment vide ou un joker `{x}` échapperait sinon à la comparaison). Les commentaires de `reserved` et `ReservedBrickNames` disent pourquoi `sync` et `noyau` sont gardés sans route. La doc de `NewHandler` renvoie à `coreRoutes` au lieu de recopier les routes. Le montage par la table sert les mêmes routes, couvertes par les tests de `internal/httpapi` (39 appels aux routes d'administration).

## Review Triage Log

Revue : Blind Hunter seul (voie courte). 11 remarques.

| # | Remarque | Verdict | Preuve | Route |
|---|---|---|---|---|
| 1 | Le test parcourt `declaredBricks` (déjà filtrée par `NewSwitches`) au lieu de `mountedBricks`, la liste montée par `NewHandler` | low | `cmd/zoltar-api/main.go` : deux listes distinctes | patch |
| 2 | `CoreAPIPrefixes` accepte un chemin hors `/api/`, un segment vide ou un joker | low | `strings.TrimPrefix` sans contrôle | patch (forme de nom vérifiée dans le test) |
| 3 | La doc de `NewHandler` recopie les routes du noyau | low | Liste à la main dans le commentaire | patch |
| 4 | Commentaires de `reserved` muets sur `sync` et `noyau` sans route | low | Risque de suppression des réservations anticipées | patch |
| 5 | Pas de contrôle dans l'autre sens (réservation sans route) | false | Permis par l'intention (réservations anticipées) | rejet |
| 6 | « Masquer la route » inexact : le mux Go 1.22 donne la priorité au motif avec méthode, la brique prendrait les autres méthodes et sous-chemins | low | Règle de précédence des motifs de `net/http` | patch (commentaire du test) |
| 7 | `CLAUDE.md` ne cite pas `ReservedBrickNames`, `CoreAPIPrefixes`, `coreRoutes` | low | Édition de `CLAUDE.md` réservée | defer |
| 8 | Pas de test unitaire de `CoreAPIPrefixes` ni de `switches.Reserved` | low | Couverts par `TestCoreRoutesReserved` ; un test de valeur exacte figerait la table | rejet |
| 9 | Mutation non conservée, équivalence du montage non prouvée | false | Les tests de `internal/httpapi` passent sur chaque route d'administration | rejet |
| 10 | Spec non finalisée | false | Finalisée à cette étape | rejet |
| 11 | Sélecteurs de handlers répétitifs | low | Style ; une table `{method, path}` + `switch` dupliquerait les chemins | rejet |
