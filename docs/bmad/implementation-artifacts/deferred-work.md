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
- source_spec: none
  summary: Relier par un test les noms de brique réservés (`switches.go`, `reserved`) aux routes `/api/<x>` réellement montées par le noyau (rétrospective de l'epic 1, F3, action 3).
  evidence: Découpé des correctifs de la rétrospective : livrable indépendant (cmd, httpapi, switches), à faire avant l'epic 2.
- source_spec: none
  summary: Catalogue des erreurs transverses dans `httpx` (`database_unavailable`, `not_found`, `unauthenticated`) et délai de 2 s commun, test des codes contre le README, plus le message de `module_disabled` (`{module}` littéral) et le commentaire de `MinSchemaVersion` (rétrospective de l'epic 1, F11, F7, F8, action 5).
  evidence: Découpé des correctifs de la rétrospective : refonte transverse sur 6 paquets, à relire seule.
- source_spec: none
  summary: Étape de compatibilité N-1 en CI : `migrate` de l'arbre courant, puis `serve` de l'image `tree-<hash>` de `main` et rejeu de `/readyz` et `/api` (rétrospective de l'epic 1, F2, action 2).
  evidence: Découpé des correctifs de la rétrospective ; sans objet tant que `main` (27f565e) précède l'epic 1 : à faire juste après la première PR de release.
- source_spec: `docs/bmad/implementation-artifacts/spec-retro-1-robustesse-connexion-session.md`
  summary: Rendre le budget du retour de connexion injectable (champ de configuration) pour tester, avec un faux fournisseur bloquant et un budget de quelques dizaines de ms, qu'il couvre bien tout le parcours.
  evidence: `TestTimeBudgets` ne compare que des constantes : un `context.Background()` réintroduit dans `callback` passerait inaperçu.
- source_spec: `docs/bmad/implementation-artifacts/spec-retro-1-robustesse-connexion-session.md`
  summary: Mentionner la constante publique `noyau.LoginBudget` dans la description du paquet `internal/noyau/` de `CLAUDE.md`.
  evidence: `CLAUDE.md` liste ce qu'expose le paquet public du noyau ; modification réservée à l'humain (règle de revue : pas d'édition de CLAUDE.md par un correctif).
- source_spec: `docs/bmad/implementation-artifacts/spec-retro-1-noms-de-brique-reserves.md`
  summary: Citer `noyau.ReservedBrickNames()`, `httpapi.CoreAPIPrefixes()` et la table `coreRoutes` dans `CLAUDE.md` (avec `noyau.LoginBudget`, déjà reporté).
  evidence: `CLAUDE.md` liste les exports du noyau et le rôle de `httpapi` ; modification réservée à l'humain.
- source_spec: `docs/bmad/implementation-artifacts/spec-retro-1-catalogue-erreurs.md`
  summary: Décrire dans `CLAUDE.md` (entrée `internal/platform/`) le catalogue de `httpx` (`ErrDatabaseUnavailable`, `ErrNotFound`, `ErrUnauthenticated`, `DBTimeout`) et la règle « tout code d'erreur figure dans le README » tenue par `TestCodesDocumentedInREADME`.
  evidence: `CLAUDE.md` décrit `httpx` comme seul traducteur ; modification réservée à l'humain.
- source_spec: `docs/bmad/implementation-artifacts/spec-retro-1-compat-n-1.md`
  summary: Dans `ci.sh compat`, faire relire par l'image de `main` des lignes écrites dans la forme de l'arbre courant (nouvelles valeurs, colonnes renseignées), et pas seulement celles semées par les migrations.
  evidence: Un rollback relit les données écrites par la nouvelle version ; l'étape actuelle ne relit que ses propres écritures et les lignes des migrations.
- source_spec: `docs/bmad/implementation-artifacts/spec-retro-1-compat-n-1.md`
  summary: Vérifier aussi la compatibilité N-1 contre l'image de `develop` (N-1 du staging), par exemple selon `CHANGE_TARGET`.
  evidence: Deux migrations successives mergées dans `develop` peuvent casser le staging tout en restant compatibles avec `main`.
- source_spec: `docs/bmad/implementation-artifacts/spec-retro-1-compat-n-1.md`
  summary: Source unique pour les variables requises par `serve` (fichier partagé par `smoke.sh` et `ci.sh compat`, ou test qui les compare à `internal/config`).
  evidence: Trois listes synchronisées par commentaire ; un oubli échoue bruyamment, mais seulement une fois l'image de `main` concernée.
- source_spec: `docs/bmad/implementation-artifacts/spec-2-1-connecter-mon-agenda-google.md`
  summary: Retirer le flag de démonstration `cockpit_preview` et sa route `/api/cockpit/preview` (story 1.6), puis sa ligne par une migration contract ; adapter `ci.sh compat`, qui bascule ce flag.
  evidence: `source_google_calendar` (2.1) est le premier vrai flag ; décision de Lordkode (2026-12-06) : PR séparée après la 2.1.
- source_spec: `docs/bmad/implementation-artifacts/spec-2-1-connecter-mon-agenda-google.md`
  summary: Citer dans `CLAUDE.md` les nouveautés de la 2.1 : `internal/platform/crypto` (chiffreur des jetons, AD-18), `internal/noyau/internal/sources`, `sourcesdb` et `sourceauth`, les routes `/api/admin/sources...`, `noyau.SourceGoogleCalendar`, `NewSources`, `SourceCallbackBudget`, et les trois variables requises par `serve` (`ZOLTAR_TOKEN_KEY`, `ZOLTAR_GOOGLE_SOURCE_OAUTH_CLIENT_ID`, `ZOLTAR_GOOGLE_SOURCE_OAUTH_CLIENT_SECRET`).
  evidence: `CLAUDE.md` décrit l'arborescence et la configuration de `serve` ; modification réservée à l'humain.
- source_spec: `docs/bmad/implementation-artifacts/spec-2-1-connecter-mon-agenda-google.md`
  summary: Révoquer chez Google l'ancien jeton de rafraîchissement quand une source est reconnectée (endpoint de révocation), au plus tard avec la gestion des jetons de la story 2.2.
  evidence: Avec prompt=consent, chaque connexion émet un nouveau jeton ; l'UPSERT écrase l'ancien localement mais il reste valide chez Google, qui plafonne le nombre de jetons par client et par compte (minimisation).
- source_spec: `docs/bmad/implementation-artifacts/spec-2-1-connecter-mon-agenda-google.md`
  summary: Vérifier le câblage du secret du client OAuth des sources dans `cmd` (faux point de jeton dans le smoke, ou test de câblage de `run`).
  evidence: Le smoke vérifie client_id et redirect_uri du 302, jamais l'échange ; un `ClientSecret: cfg.LoginClientSecret` passerait `make check` et ne se verrait qu'en staging (502).
- source_spec: `docs/bmad/implementation-artifacts/spec-2-1-connecter-mon-agenda-google.md`
  summary: Préfixer le texte chiffré d'un octet de version de clé pour permettre une rotation de `ZOLTAR_TOKEN_KEY` sans reconnecter chaque source.
  evidence: Format actuel nonce||ct||tag sans identifiant de clé ; perdre ou changer la clé impose de reconnecter toutes les sources (README).
