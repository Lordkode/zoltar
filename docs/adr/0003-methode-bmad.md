# ADR-0003 — Méthode BMAD v6 pour concevoir le cœur de Zoltar

- Statut : accepté
- Date : 2026-12-04

## Contexte
L'api actuelle est un socle technique : santé, version, base de données. Le périmètre fonctionnel de Zoltar n'est pas encore défini. Il reste à décider quelles sources le tableau de bord agrège, quelles actions il pilote et dans quel ordre arrivent les paliers.

Pour le cadrer, on adopte une méthode structurée avec des agents IA : la BMAD Method (*Breakthrough Method for Agile AI-Driven Development*). Elle se déroule en quatre phases :
1. analyse : brief produit ;
2. planification : PRD et epics ;
3. conception : architecture et stories ;
4. implémentation : une story à la fois.

Au moment du choix, deux lignées existent :
- la v6 (6.12.4, 14 octobre), stable et documentée ;
- la v7 (7.2.0), sortie quelques jours plus tôt, déjà corrigée quatre fois, qui demande en plus `uv` et Python.

## Décision
- **BMAD v6.12.4**, version épinglée, installée par :
  ```bash
  npx bmad-method@6.12.4 install -y --modules bmm --tools claude-code --no-shims \
    --user-name Lordkode --communication-language French --document-output-language French \
    --output-folder docs/bmad --set core.project_name=zoltar --set bmm.user_skill_level=intermediate
  ```
- **Fichiers commités** : `_bmad/` (configuration, manifestes, scripts) et `.claude/skills/bmad-*` (les skills des agents). Le repo est public : ces fichiers ne contiennent que le pseudo public. Les surcharges personnelles `_bmad/custom/*.user.toml` sont ignorées par git.
- **Livrables** dans `docs/bmad/` :
  - `planning-artifacts/` : brief, PRD, architecture, epics ;
  - `implementation-artifacts/` : stories, sprints.
- **Les ADR restent le registre des décisions structurantes.** Un document BMAD propose. Une décision structurante qui en sort est actée par une ADR, qui fait référence.
- **Les règles du repo priment** sur les suggestions des agents BMAD :
  - le `CLAUDE.md` ;
  - le git flow ;
  - `make check` ;
  - la promotion par hash d'arbre.
- **Le premier palier fonctionnel** inclut un feature flag testé de bout en bout : désactivé en prod, activable en staging.
- **Image Docker** : `_bmad` et `.claude` sont exclus du contexte de build par `.dockerignore`. L'image ne change pas.

## Conséquences
- (+) La conception suit un cheminement explicite et relisible, de l'analyse à la story, versionné avec le code.
- (+) La version est épinglée : une mise à jour de BMAD est un changement volontaire.
- (−) Environ 235 fichiers tiers dans le repo. Ils sont régénérés par l'installeur : on ne les modifie pas à la main, on les personnalise par `_bmad/custom/`.
- (−) Le tag d'image est le hash de l'arbre complet. Un commit qui ne touche que la doc ou BMAD produit donc une nouvelle image `tree-<hash>` sur `develop`, avec le même binaire. C'est accepté pour l'instant. Restreindre le hash au seul code applicatif amenderait l'ADR-0001 : ce serait une décision à part.
- (−) La v6 est désormais « legacy ». Le passage en v7 se fera quand elle sera stabilisée, par sa commande de migration et une nouvelle ADR.
