# Travail reporté

- source_spec: `docs/bmad/implementation-artifacts/spec-1-1-sous-commandes-explicites.md`
  summary: Définir ce que fait `zoltar-api migrate` sur une base plus récente que le binaire (rien et code 0, ou échec), cas normal après un rollback d'image puisque le déploiement lance toujours `migrate`.
  evidence: L'ADR-0006 et AD-14 disent seulement que `serve` accepte une base plus récente ; à trancher dans la story 1.2 avec le choix de l'outil de migration.
- source_spec: `docs/bmad/implementation-artifacts/spec-1-1-sous-commandes-explicites.md`
  summary: Faire citer l'ADR-0006 par la règle non négociable « Contrat avec zoltar-infra » de `CLAUDE.md` (rejet des sous-commandes inconnues avec le code 2, `serve` ne migre jamais, variables par sous-commande).
  evidence: Seule la ligne de l'arborescence de `CLAUDE.md` mentionne le rejet ; un agent pourrait réintroduire un repli vers le serveur sans enfreindre aucune règle listée. Toute modification de `CLAUDE.md` est réservée à l'humain dans ce workflow.
- source_spec: `docs/bmad/implementation-artifacts/spec-1-2-migrations-hors-du-demarrage.md`
  summary: Permettre des migrations hors transaction (`CREATE INDEX CONCURRENTLY`, par exemple avec un marqueur `-- zoltar:no-transaction`) et rejeter BEGIN/COMMIT dans les fichiers.
  evidence: Chaque fichier tourne dans une transaction (`applyOne`) ; un *expand* d'index sur une table en service en aura besoin. Sévérité medium, non vérifiée tant qu'aucune migration ne le demande.
- source_spec: `docs/bmad/implementation-artifacts/spec-1-2-migrations-hors-du-demarrage.md`
  summary: Détecter la dérive des migrations déjà appliquées (nom et sha256 du SQL comparés à la table `schema_migrations`).
  evidence: `apply` saute toute version ≤ `from` sans contrôle ; un fichier modifié ou renuméroté après son application en staging ferait diverger staging et prod sans signal.
- source_spec: `docs/bmad/implementation-artifacts/spec-1-2-migrations-hors-du-demarrage.md`
  summary: Ajouter aux règles non négociables de `CLAUDE.md` que seule `migrate` modifie le schéma (`serve` ne migre jamais) et que les migrations suivent expand/contract.
  evidence: Seule l'arborescence de `CLAUDE.md` le mentionne ; c'est un fichier de contexte d'agent, réservé à l'humain.
- source_spec: `docs/bmad/implementation-artifacts/spec-1-3-modules-et-api-fermee.md`
  summary: Revoir le port de session avec la vraie session (1.4) : une panne de base doit donner 503 typée et non 500, et le port pourrait renvoyer la session (expiration glissante) plutôt qu'un booléen.
  evidence: `closedAPI` enveloppe l'erreur de `Authenticate` sans la typer, donc 500 `internal`, alors qu'une lecture du schéma en échec donne 503 `database_unavailable`. Sans effet tant que `ClosedSessions` ne lit rien (sévérité medium, non vérifiée).
- source_spec: `docs/bmad/implementation-artifacts/spec-1-3-modules-et-api-fermee.md`
  summary: Épingler `curlimages/curl` par digest dans `scripts/smoke.sh`.
  evidence: Image en `:latest`, antérieure à cette story, contraire à la règle « images de base et outils de CI épinglés » de `CLAUDE.md`.
- source_spec: `docs/bmad/implementation-artifacts/spec-1-4-se-connecter-avec-google.md`
  summary: Épingler `curlimages/curl` par digest dans `scripts/smoke.sh` (`http`, `body` et désormais `headers`).
  evidence: La story 1.4 ajoute un troisième appel à `curlimages/curl:latest`, contraire à la règle « outils épinglés » de `CLAUDE.md`.
- source_spec: `docs/bmad/implementation-artifacts/spec-1-5-declarer-et-retirer-des-clients.md`
  summary: Ajouter à `internal/archtest` une règle AD-3 : un paquet de domaine (`internal/<module>/internal/clients`, puis `domain/`) n'importe ni `net/http`, ni `pgx`, ni `internal/platform`.
  evidence: La story 1.5 crée le premier domaine pur ; sa pureté n'est garantie que par un commentaire, aucun test n'échouerait sur un import fautif.
- source_spec: `docs/bmad/implementation-artifacts/spec-1-5-declarer-et-retirer-des-clients.md`
  summary: Épingler `curlimages/curl` par digest dans `scripts/smoke.sh` (le helper `api()` s'y ajoute).
  evidence: Toujours en `:latest`, contraire à la règle « outils épinglés » de `CLAUDE.md` ; déjà reporté en 1.3 et 1.4.
- source_spec: `docs/bmad/implementation-artifacts/spec-1-6-interrupteur-de-module-et-flags.md`
  summary: Revoir le verrou du cache des interrupteurs et flags (`switches.read`) : verrou par table ou `singleflight`, attente qui respecte le contexte, amortissement en panne ; ajouter alors un test d'entrelacement lecture/basculement.
  evidence: Le verrou est tenu pendant la lecture en base et ignore le contexte ; sans effet à un utilisateur, à revoir avant toute charge réelle.
- source_spec: `docs/bmad/implementation-artifacts/spec-1-6-interrupteur-de-module-et-flags.md`
  summary: Décider avec la SPA (epic 6) comment le front apprend qu'une brique est éteinte (`GET /api/flags` n'expose que les flags).
  evidence: Sans cette information, la navigation proposerait des écrans qui répondent 503 `module_disabled`.
