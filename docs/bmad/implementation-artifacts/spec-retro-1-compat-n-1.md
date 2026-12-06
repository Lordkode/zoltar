---
title: 'Correctif de la rétrospective de l''epic 1 : compatibilité N-1 vérifiée en CI'
type: 'chore'
created: '2026-12-06'
status: 'done'
route: 'oneshot'
review_loop_iteration: 0
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** La rétrospective de l'epic 1 (`epic-1-retro-2026-12-05.md`, F2, action 2) relève que la compatibilité N-1 n'est jamais testée. Le rollback d'image et le déploiement (migrate, puis l'ancienne api sert encore jusqu'à `up`, ADR-0008 de zoltar-infra) reposent sur des migrations *expand*. Pourtant, aucun test ne fait tourner l'image en prod sur le schéma migré par l'arbre courant. L'epic 2 ajoute les premières migrations sur une prod en service.

**Approach:** Une étape `compat` de `scripts/ci.sh`, lancée sur chaque PR et par `make check` :
- `migrate` de l'arbre courant sur un Postgres jetable ;
- puis `serve` de l'image `tree-<hash>` de `main` (l'image en prod) sur ce schéma ;
- rejeu de `/readyz` et de routes `/api` en lecture et en écriture, avec une session posée par `psql`.

Elle échoue si l'image de `main` ne sert plus.

</frozen-after-approval>

## Implementation Notes

- **`cmd_compat`** (`scripts/ci.sh`) :
  - réseau et Postgres jetables, sur le modèle de `cmd_db_tests` (mêmes `POSTGRES_IMAGE`, nettoyage par `trap`) ;
  - `migrate` de l'arbre courant par `go run ./cmd/zoltar-api migrate` dans l'image `golang` (`in_container`, PG* seules), sans construire d'image ;
  - image précédente : `$IMAGE:tree-<arbre de ci/main>` (`fetch_main`). Elle est publique, donc aucune connexion à GHCR n'est requise. Absente : échec explicite.
  - Appels HTTP : `curl` épinglé, même image que `smoke.sh`.
- **Variables de `serve`** : on passe l'ensemble des variables requises *par l'arbre courant*, avec des valeurs factices. Une variable n'est jamais retirée sans migration de contrat, donc cet ensemble couvre l'image précédente. Toute nouvelle variable requise s'ajoute ici et dans `smoke.sh` (commentaire au même endroit).
- **Rejeu**, après `/readyz` 200 (après revue) : `GET /auth/login` 302 ; en lecture, `GET /api/me`, `/api/flags`, `/api/admin/clients`, `/api/admin/modules` et `/api/admin/flags` ; en écriture, `POST /api/admin/clients` 201 (puis relecture), bascule du module `cockpit` et du flag `cockpit_preview`, et `POST /api/logout` 204 en dernier. Chaque table du noyau est lue et écrite par le code de l'image de `main`. Ces routes existent depuis v0.1.0 ; les retirer serait une rupture d'API. Hors champ : des lignes écrites par la nouvelle version relues par l'ancienne (reporté).
- **Branchements** : stage `Compatibilité N-1` sur `changeRequest()` dans le `Jenkinsfile` ; cible `compat` du `Makefile`, ajoutée à `check`.
- **Docs** : `README.md` (`make compat`, besoin réseau, ligne de `make check`, exemple de la section CI). `CLAUDE.md` est réservé à l'humain : modification proposée, pas faite. Texte proposé :
  - arborescence : `- \`scripts/ci.sh\` : étapes de CI (go, lint, db-tests, compat, promotion, image, require, release), rejouables en local ; \`compat\` : migrate de l'arbre courant, puis l'image de \`main\` doit encore servir (compatibilité N-1)` ;
  - validation : `make check     # gofmt, vet, golangci-lint (Docker), tests -race, db-tests (Postgres jetable), shellcheck (Docker), smoke test, compat (N-1, réseau)`. L'entrée F2 de `deferred-work.md` est réglée par cette spec ; sa clôture relève de l'action 6 (Lordkode).
- **Fait** :
  - `start_db` factorise le Postgres jetable de `cmd_db_tests`, réutilisé par `cmd_compat` ;
  - `CURL_IMAGE` ajouté à `ci.sh`, même épinglage que `smoke.sh`, dont le commentaire des variables de `serve` renvoie à `compat`.
- **Vérifié** :
  - en local contre `tree-0aa26ac0…` (v0.1.0) : les 14 appels répondent comme attendu ;
  - par mutation : une migration `0005` qui ajoute à `noyau.clients` une colonne `NOT NULL` sans défaut fait échouer l'étape (`POST /api/admin/clients` 503 au lieu de 201, code 1).
- **Coût** : l'image de `main` est téléchargée sans connexion (paquet public), et `migrate` est compilé par `go run` avec les caches de `CI_CACHE`.

## Review Triage Log

Revue : Blind Hunter seul (voie courte). 11 remarques.

| # | Remarque | Verdict | Preuve | Route |
|---|---|---|---|---|
| 1 | « Toutes les tables du noyau » faux : `oauth_transactions` jamais touchée, session posée par `psql` | low | Aucun appel à `/auth/login` | patch (`/auth/login` 302, commentaire exact) |
| 2 | Une seule écriture testée | medium | Une colonne `NOT NULL` sans défaut sur `modules`, `flags` ou `sessions` passait | patch (bascules, relecture, `logout`) |
| 3 | Données écrites par la nouvelle version jamais relues par l'ancienne | medium | Seules les lignes semées par les migrations sont lues | defer (hors intention : demande une ligne « nouvelle forme » par migration) |
| 4 | N-1 de staging = image de `develop`, pas de `main` ; `main` peut devancer la prod | medium | Deux migrations successives sur `develop` | patch (formulation) ; defer (contrôle contre `develop`) |
| 5 | `make check` demande le réseau ; `fetch_main` écrit `ci/main` | low | `smoke` et `db-tests` tirent déjà des images | patch (README) ; réf locale sans effet : rejet |
| 6 | Message d'échec trompeur si l'image est illisible | low | `digest_of` masque la cause | patch |
| 7 | Attente de 60 s même si le conteneur est mort | low | Boucle sans `.State.Running` | patch |
| 8 | Variables de `serve` recopiées dans trois endroits | medium | Synchronisées par commentaire seulement | defer (échec bruyant si oubli : l'image de `main` refuse de démarrer) |
| 9 | Texte proposé pour `CLAUDE.md` absent | low | Spec | patch (texte dans les notes) |
| 10 | Section CI du README muette ; garde non gardée | low | README | patch (exemple) ; garde : rejet (mutation faite, comme F3 et F11) |
| 11 | `call` global, message `psql` | low | Style | rejet |
