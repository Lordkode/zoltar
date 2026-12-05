# ADR-0001 — Api en Go, image minimale et contrat avec zoltar-infra

- Statut : accepté, amendé par l'ADR-0002 (CI sur Jenkins) et l'ADR-0006 (contrat d'exécution étendu)
- Date : 2026-12-04

## Contexte
`zoltar-infra` (ADR-0004 et 0005) attend une image unique par arbre Git, promue telle quelle de staging en prod, avec des limites mémoire serrées (256 Mo en staging) et un `HEALTHCHECK`. Les couches suivantes du labo (NATS, OpenTelemetry, Temporal, k3s) ont un écosystème Go de premier plan. L'auteur connaît Python et un peu de Go.

## Décision
- **Go**, bibliothèque standard pour le HTTP (`net/http`, routes par méthode) et les logs (`log/slog`, JSON) ; `pgx` pour Postgres. Pas de framework.
- **Image distroless `static`, non root**, binaire statique (`CGO_ENABLED=0`). Images de base épinglées par digest, actions GitHub épinglées par SHA, mises à jour proposées par Dependabot vers `develop`.
- **Contrat avec zoltar-infra** :
  - variables : `ZOLTAR_ENV` (`local|staging|prod`), `ZOLTAR_API_PORT`, `PGHOST`, `PGPORT`, `PGDATABASE`, `PGUSER`, `PGPASSWORD`, toutes requises (fail-fast) ;
  - `GET /healthz` : le processus vit (ne touche pas la base), utilisé par le `HEALTHCHECK` via `zoltar-api healthcheck` (pas de shell ni de curl dans l'image) ;
  - `GET /readyz` : la base répond (smoke tests) ; `GET /version` : env, hash d'arbre, commit ;
  - arrêt propre sur `SIGTERM` en moins de 10 s (`docker stop`).
- **Git flow et promotion** (ADR-0004 de zoltar-infra) :
  - `ci.yml` (PR) : lint, tests, smoke test de l'image. Vers `main`, seules `develop` et `hotfix/*` sont admises, `main` doit être ancêtre de la branche. La release exige que l'image existe ; un hotfix la construit ;
  - `image.yml` (push) : `develop` construit `tree-<hash>` si absente ; `main` la retrouve ou échoue ;
  - `release.yml` : un tag `vX.Y.Z` posé **à la main** sur `main` ajoute le tag de version au même digest (`skopeo copy --preserve-digests`, vérifié).
- Le déploiement reste fait depuis le poste de contrôle : la CI publie le digest à recopier dans `zoltar-infra`.

## Conséquences
- (+) Image d'environ 12 Mo, sans shell, démarrage immédiat, empreinte mémoire minime.
- (+) Le même smoke test tourne en local (`make smoke`) et en CI.
- (−) Repo privé en offre gratuite : ni environnements avec approbateurs, ni (selon le forfait) protection de branches. L'approbation manuelle de la prod, c'est le tag posé à la main ; la discipline de branche n'est pas imposée par GitHub tant que le forfait ne le permet pas.
- (−) Paquet GHCR privé : le VPS doit s'authentifier (`docker login ghcr.io`, jeton `read:packages`) avant le premier déploiement de l'app. À automatiser dans zoltar-infra.
- (−) Pas d'attestations (provenance, SBOM) ni de signature d'image pour l'instant (`provenance: false`) : un futur palier « chaîne d'approvisionnement ».
- (−) Les smoke tests du staging déployé (dans le tailnet) ne sont pas encore automatisés.
