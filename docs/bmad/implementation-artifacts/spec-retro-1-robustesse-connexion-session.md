---
title: 'Correctifs de la rétrospective de l''epic 1 : robustesse de la connexion et de la session'
type: 'bugfix'
created: '2026-12-05'
status: 'done'
route: 'oneshot'
review_loop_iteration: 0
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** La rétrospective de l'epic 1 (`epic-1-retro-2026-12-05.md`, actions 1 et 4) relève trois défauts aux coutures entre stories :
- **F1** : `/auth/callback` additionne des délais pris séparément (schéma 2 s, transaction 2 s, échange Google 10 s, session 2 s). Au pire, 16 s : plus que le `WriteTimeout` de 15 s, et plus que le budget d'arrêt de 8 s.
- **F5** : une session refusée parce que `ZOLTAR_ALLOWED_EMAIL` a changé est prolongée à chaque requête, et jamais supprimée.
- **F6** : le smoke ne vérifie pas que `/api` répond 503 quand la base est arrêtée.

**Approach:**
- **F1** : un seul budget de 5 s couvre tout le retour de connexion après le contrôle du schéma (transaction, échange, vérification, création de session). Avec les 2 s du contrôle de schéma, une connexion dure au plus 7 s : moins que le budget d'arrêt (8 s), qui reste sous les 10 s de `docker stop` et sous le `WriteTimeout`. Un test vérifie ces inégalités sur les vraies constantes.
- **F5** : une session dont l'adresse n'est plus celle de `ZOLTAR_ALLOWED_EMAIL` est supprimée à la lecture.
- **F6** : base arrêtée, le smoke vérifie que `/api/me` avec session, `/api/cockpit/preview` et `/auth/login` répondent 503 `database_unavailable`.

</frozen-after-approval>

## Implementation Notes

- **F1** : `access.CallbackBudget` (5 s) remplace `exchangeTimeout` (10 s). `Callback` pose ce délai sur le contexte de la requête avant toute étape ; la transaction et la session gardent en plus leur `dbTimeout` (2 s), tiré de ce contexte. Le client HTTP du fournisseur est borné au même budget. Constantes exposées pour le test : `noyau.LoginBudget`, `httpapi.SchemaCheckTimeout` ; `cmd` nomme `writeTimeout`, `shutdownBudget` et `dockerStopGrace`. `TestTimeBudgets` (`cmd/zoltar-api/main_test.go`) vérifie schéma + connexion < arrêt, < WriteTimeout, et arrêt < `docker stop`.
- **F5** : `Authenticate` supprime la session dont l'adresse n'est plus l'adresse autorisée. `TestSessionRefusedAfterAllowedEmailChange` vérifie la suppression et qu'un retour à l'ancienne adresse ne la ressuscite pas.
- **F6** : étape « base arrêtée » du smoke : `/api/me` et `/api/cockpit/preview` avec session, et `/auth/login`, répondent 503 `database_unavailable`.
- Constat de départ : la session est prolongée (`touchSession`) avant le contrôle de l'adresse ; la prolongation reste, mais la ligne disparaît aussitôt.
- Non couvert par un test : qu'un fournisseur lent soit bien coupé à 5 s (il faudrait un faux fournisseur volontairement lent, au prix de 5 s de test).
- Après revue : `http.Client{Timeout: CallbackBudget}` borne chaque appel au fournisseur séparément ; c'est le contexte de `Callback` qui borne le total.

## Review Triage Log

Revue : Blind Hunter (couches Edge Case et Verification Gap non prévues par la voie courte). 10 remarques.

| # | Remarque | Verdict | Preuve | Route |
|---|---|---|---|---|
| 1 | Bloc de constantes inséré entre le commentaire de `parseCommand` et sa fonction | low | Le commentaire était rattaché au bloc `const` | patch |
| 2 | Budget épuisé par un fournisseur lent signalé comme panne de base (503 `database_unavailable`) | medium | `dbCtx` dérive du budget de 5 s : `insertSession` échoue en `context deadline exceeded`, enveloppé dans `errDatabase` | patch (502 `login_provider_unavailable` si le budget est épuisé avant la session) |
| 3 | Smoke base arrêtée sans `/auth/callback`, et en-tête qui dit « cockpit » sans chemin | low | Correction d'une ligne | patch |
| 4 | Aucun test ne prouve que le budget couvre tout le parcours | medium | `TestTimeBudgets` additionne des constantes | defer (budget injectable) |
| 5 | `noyau.LoginBudget` absent de `CLAUDE.md` | low | Édition de `CLAUDE.md` réservée | defer |
| 6 | Le smoke base arrêtée n'atteint pas la lecture de session (le schéma échoue d'abord) | low | Exact, mais l'intention (pas d'ouverture ni de 500 sur `/api`) est tenue ; la panne de lecture de session est couverte par `TestClosedAPISessionError` | rejet |
| 7 | `SchemaCheckTimeout` utilisé à un seul endroit | low | Les autres 2 s ne bornent pas la connexion ; renommage sans effet | rejet |
| 8 | `dockerStopGrace` non relié à la configuration de zoltar-infra | low | Valeur par défaut de `docker stop`, contrat de l'ADR-0001 | rejet |
| 9 | Deux écritures (prolongation puis suppression) avant de refuser une session | low | Cas rare (changement de `ZOLTAR_ALLOWED_EMAIL`) ; la suppression tourne sous le délai de 2 s de `closedAPI` | rejet |
| 10 | Entrées de `deferred-work.md` en `source_spec: none` | false | Format prescrit pour les objectifs découpés à l'étape 1 | rejet |
