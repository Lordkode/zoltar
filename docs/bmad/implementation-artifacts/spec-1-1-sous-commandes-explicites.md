---
title: 'Story 1.1 — Sous-commandes explicites et contrat d''exécution étendu'
type: 'feature'
created: '2026-12-05'
status: 'done'
baseline_commit: 'bdd6a662f9c397ff83f618076ab49daa6a1fc7cb'
route: 'dispatch'
review_loop_iteration: 0
context:
  - '{project-root}/docs/bmad/implementation-artifacts/epic-1-context.md'
  - '{project-root}/CLAUDE.md'
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** `zoltar-api` démarre le serveur pour tout argument autre que `healthcheck`. Une ancienne image lancée par l'infra avec `migrate` ou `sync` démarrerait donc un serveur au lieu d'échouer (AD-13). Le contrat d'exécution étendu (sous-commandes, variables par sous-commande, migrations, plage de schémas, signal de surveillance) n'est acté par aucune ADR, et NFR-4 contredit encore AD-19.

**Approach:** Rendre les sous-commandes explicites dans `cmd/zoltar-api` : `serve` (par défaut), `healthcheck`, et le rejet de tout le reste avec le code 2. Écrire l'ADR-0006 qui amende ADR-0001. Mettre à jour NFR-4 dans le PRD. Ajouter la vérification du code 2 au smoke test.

## Boundaries & Constraints

**Always:**
- Le rejet a lieu avant toute lecture de configuration, toute connexion ou tout log JSON. L'usage est écrit sur stderr.
- `healthcheck` garde son comportement actuel : seule `ZOLTAR_API_PORT` est requise.
- Le comportement sans argument (ENTRYPOINT du Dockerfile, sans CMD) reste « démarrer le serveur ».
- Bibliothèque standard seulement. Docs, commentaires et messages en français.

**Never:**
- Implémenter `migrate`, `sync` ou `rebuild-projections` : ils restent inconnus (code 2) jusqu'à leurs stories.
- Ajouter dans le code une variable requise que rien n'utilise encore. L'ADR décrit le contrat cible, et chaque variable entre dans le code avec la story qui s'en sert.
- Utiliser un framework de CLI, ou modifier le Dockerfile ou le Jenkinsfile.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----------|--------------|---------------------------|----------------|
| Défaut | aucun argument | serveur démarré (comportement actuel) | N/A |
| Serve explicite | `serve` | idem | N/A |
| Healthcheck | `healthcheck` | interroge `/healthz`, code 0 ou 1 | N/A |
| Aide | `help`, `-h`, `--help` | usage sur stdout, code 0 | N/A |
| Inconnu | `foo`, `migrate`, `sync`, `rebuild-projections` | usage sur stderr, code 2, aucune variable lue | N/A |
| Argument en trop | `serve x`, `healthcheck x` | usage sur stderr, code 2 | N/A |

</frozen-after-approval>

## Code Map

- `cmd/zoltar-api/main.go` -- `main()` : aiguillage actuel `os.Args[1] == "healthcheck"`. Le remplacer par une fonction pure qui renvoie la sous-commande ou une erreur d'usage. `run()` et `healthcheck()` restent inchangés.
- `cmd/zoltar-api/main_test.go` -- à créer : tests de table sur l'aiguillage (aucun test dans ce paquet aujourd'hui).
- `scripts/smoke.sh` -- ajouter l'étape « argument inconnu → code 2 » après le build, avant le démarrage de Postgres (le conteneur n'a besoin d'aucune variable). Garder `set -euo pipefail`, et capturer le code avec `|| code=$?`.
- `docs/adr/0006-contrat-execution-etendu.md` -- nouvelle ADR, au format d'ADR-0005 (statut, date, source, contexte, options, décision, conséquences).
- `docs/adr/0001-go-api-minimale-et-contrat-image.md` -- ligne Statut : « amendé par l'ADR-0002 et l'ADR-0006 ». Le corps ne change pas.
- `docs/bmad/planning-artifacts/prds/prd-zoltar-2026-12-05/prd.md` -- NFR-4 (§5) : ajouter l'exception du signal sans contenu, avec un renvoi à l'ADR-0006.
- `CLAUDE.md` -- ligne `cmd/zoltar-api/` : citer `serve` et le rejet des sous-commandes inconnues.

## Tasks & Acceptance

**Execution:**
- [x] `cmd/zoltar-api/main.go` -- extraire `parseCommand(args []string) (string, error)` et la constante d'usage. `main` aiguille : aide → stdout, code 0 ; erreur → stderr, code 2 ; `healthcheck` ; `serve` → `run`. Mettre à jour le commentaire du paquet. -- AD-13.
- [x] `cmd/zoltar-api/main_test.go` -- un test de table qui couvre chaque ligne de la matrice I/O. -- Prouver le contrat sans Docker.
- [x] `scripts/smoke.sh` -- `docker run --rm "$IMAGE" foo` doit sortir avec le code 2 et ne rien afficher sur stdout. Ligne « ok  argument inconnu : code 2 ». -- Le contrat vérifié sur l'image réelle.
- [x] `docs/adr/0006-contrat-execution-etendu.md` -- l'ADR (voir Design Notes). -- Acte AD-13, AD-14, AD-15, AD-18 et AD-19.
- [x] `docs/adr/0001-…md`, `prd.md`, `CLAUDE.md` -- les mises à jour de la Code Map. -- Cohérence des documents.

**Acceptance Criteria:**
- Given l'image construite, when `make check` tourne, then le smoke test affiche le code 2 sur un argument inconnu et tout passe.
- Given l'ADR-0006, when on la lit, then elle compare au moins deux options et décrit les sous-commandes, les variables par sous-commande, `migrate` au déploiement, la plage de schémas et l'exception à NFR-4.

## Design Notes

Contenu de l'ADR-0006 (contrat cible, mis en œuvre story par story) :
- **Sous-commandes** : `serve` (par défaut), `healthcheck`, `migrate`, `sync`, `rebuild-projections`. Toute autre est rejetée avec le code 2, et ce rejet doit être livré avant toute image qui contient `migrate` ou `sync`.
- **Variables par sous-commande** (`ZOLTAR_*`, requises, sans défaut, fail-fast) :
  - `healthcheck` : `ZOLTAR_API_PORT` ;
  - `migrate` et `rebuild-projections` : `PG*` ;
  - `serve` : socle actuel, plus `ZOLTAR_PUBLIC_URL`, `ZOLTAR_ALLOWED_EMAIL`, `ZOLTAR_LOGIN_OAUTH_CLIENT_ID` et `ZOLTAR_LOGIN_OAUTH_CLIENT_SECRET`, `ZOLTAR_TOKEN_KEY`, ainsi que `ZOLTAR_<FOURNISSEUR>_OAUTH_CLIENT_ID` et `…_SECRET` à partir de la release du connecteur ;
  - `sync` : `ZOLTAR_ENV`, `PG*`, la clé et les clients des sources, `ZOLTAR_MONITOR_URL`.

  Les secrets vont dans `secrets.sops.env` côté infra.
- **Migrations** : `migrate` est lancé par le déploiement après la sauvegarde. La version minimale embarquée donne une base trop ancienne → `/readyz` et `/api` en 503, `/healthz` à 200. Les migrations suivent le schéma expand/contract.
- **Signal** : `sync` envoie une requête sans corps ni donnée, seulement si toutes les sources ont été lues depuis moins d'une heure. C'est l'unique exception à NFR-4.
- **Options écartées** : une image par usage (deuxième artefact à promouvoir), une migration au démarrage (sauvegarde préalable non garantie), un seul jeu de variables pour toutes les sous-commandes (`healthcheck` et `migrate` exigeraient des secrets inutiles).

## Verification

**Commands:**
- `export PATH=/usr/local/go/bin:$PATH && go test -race ./cmd/...` -- expected: tests verts.
- `make check` -- expected: succès, avec la ligne « ok  argument inconnu : code 2 ».

## Implementation Notes
- Implémentation par un sous-agent sans contexte, depuis la spec seule. Le message de rejet est `zoltar-api : appel invalide : … ` suivi de l'usage. Ce libellé n'était pas fixé par la spec.
- Fichiers : `cmd/zoltar-api/main.go`, `cmd/zoltar-api/main_test.go` (15 cas), `scripts/smoke.sh`, `docs/adr/0006-contrat-execution-etendu.md`, ADR-0001 (statut), PRD (NFR-4), `CLAUDE.md`.
- Audit de la matrice : la ligne « Aide » n'était vérifiée qu'au niveau de `parseCommand`. J'ai ajouté au smoke test le contrôle `--help`, qui attend le code 0 et l'usage sur la sortie standard.
- Vérification : `go test -race ./cmd/...` (16 PASS) et `make check` vert.

## Review Triage Log

Passe 1 : trois relecteurs (Blind Hunter, Edge Case Hunter, Verification Gap), 17 remarques.

| # | Source | Remarque | Verdict | Preuve | Route |
|---|---|---|---|---|---|
| 1 | Edge | `serve` n'atteint `run()` que parce que le `switch` de `main` n'a ni `case cmdServe` ni `default` : une sous-commande future acceptée par `parseCommand` mais oubliée dans `main` démarrerait le serveur | medium | `main.go` (lignes 82-89) : `switch` sans `case cmdServe` ni `default`, puis appel de `run` | patch (groupe A) |
| 2 | Edge | Smoke : stderr jeté, l'usage sur stderr n'est jamais vérifié | low | `smoke.sh` : `2>/dev/null` sur la ligne `foo` | patch (groupe B) |
| 3 | Edge | Argument en trop jamais exercé sur l'image | low | Couvert par le test de `realMain` du groupe A | patch (groupe A) |
| 4 | Edge | Le test ne couvre que `parseCommand`, ni les flux ni les codes | medium | `main_test.go` : seules les valeurs de retour de `parseCommand` sont vérifiées | patch (groupe A) |
| 5 | Verif | Personne n'exécute `serve` explicite | medium | Même cause que la n° 1 ; le smoke démarre sans argument | patch (groupe A) |
| 6 | Verif | L'usage sur stderr n'est pas vérifié | low | Même cause que la n° 2 | patch (groupe B) |
| 7 | Blind | Rollback vers une image antérieure à la 1.1 non protégé | medium | Les images `tree-*` déjà construites démarrent un serveur sur `migrate` ; l'ADR n'en dit rien | patch (groupe C) |
| 8 | Blind | Le HEALTHCHECK de l'image tourne aussi dans les conteneurs de tâches | low | Dockerfile ligne 27 ; l'ossature prévoit « `healthcheck` désactivé », mais pas l'ADR | patch (groupe C) |
| 9 | Blind | L'arrêt sur SIGTERM n'est pas étendu aux nouvelles sous-commandes | low | L'ADR-0006 ne le dit pas ; seul AD-15 le dit pour `sync` | patch (groupe C) |
| 10 | Blind | « Base plus récente : acceptée » sans borne, et comportement de `migrate` sur une base plus récente non défini | medium | Expand/contract ne garantit le rollback que vers N-1 (patch) ; le comportement de `migrate` sur une base plus récente est une décision de la story 1.2 | patch (C) + defer |
| 11 | Blind | NFR-4 : formulation du PRD (« toutes les sources ») différente de l'ADR (« nécessaires ») ; URL du signal absente de la liste des secrets | medium | Diff PRD contre ADR ; story 2.5 : « traitée comme un secret » | patch (groupe C) |
| 11b | Blind | Méthode HTTP et exigence HTTPS du signal non précisées | low | Rejetée : peu probable au quotidien, et à fixer dans la story 2.5 | rejet |
| 12 | Blind | `rebuild-projections` aurait besoin de la clé si les événements étaient chiffrés | false | AD-6 et ADR-0005 : les événements ne contiennent que des identifiants, rien n'est chiffré ; la clé ne sert qu'aux jetons (AD-18) | rejet |
| 12b | Blind | `migrate` sans `ZOLTAR_ENV`, donc logs sans champ `env` | low | Cosmétique, et la correction ajouterait une variable requise | rejet |
| 13 | Blind | Smoke : stderr masqué ; ni argument en trop, ni `help`, ni `serve` explicite | low | Mêmes causes que les n° 2 et 3 | patch (A, B) |
| 14 | Blind | Codes de sortie testés seulement par Docker | medium | Même cause que la n° 4 | patch (groupe A) |
| 15 | Blind | La règle non négociable de `CLAUDE.md` ne cite pas l'ADR-0006 | low | Seule la ligne de l'arborescence change | defer (fichier de contexte d'agent) |
| 16 | Blind | `-h` et `--help` absents de l'usage et du commentaire du paquet | low | Texte `usage` de `main.go` | patch (groupe D) |
| 17 | Blind | Renvois sans lien (ADR-0004 d'infra), prérequis infra non suivi | low | Partiellement faux : la section « Prérequis zoltar-infra » d'`epics.md` suit déjà ce prérequis ; l'ADR-0001 cite aussi l'infra sans lien | rejet |

Correctifs de la passe 1 appliqués par le même sous-agent : groupe A (`realMain` avec aiguillage explicite et `default` → code 2, `TestRealMain` sur toute la matrice), groupe B (stderr vérifié dans le smoke test), groupe C (cinq précisions dans l'ADR-0006 et la formulation de NFR-4), groupe D (`-h` et `--help` dans l'usage). Ensuite, errcheck a signalé trois `fmt.Fprint` vers un `io.Writer` ; ils sont corrigés par `_, _ =`. `make check` est vert.
