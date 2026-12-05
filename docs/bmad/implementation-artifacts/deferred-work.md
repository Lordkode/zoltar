# Travail reporté

- source_spec: `docs/bmad/implementation-artifacts/spec-1-1-sous-commandes-explicites.md`
  summary: Définir ce que fait `zoltar-api migrate` sur une base plus récente que le binaire (rien et code 0, ou échec), cas normal après un rollback d'image puisque le déploiement lance toujours `migrate`.
  evidence: L'ADR-0006 et AD-14 disent seulement que `serve` accepte une base plus récente ; à trancher dans la story 1.2 avec le choix de l'outil de migration.
- source_spec: `docs/bmad/implementation-artifacts/spec-1-1-sous-commandes-explicites.md`
  summary: Faire citer l'ADR-0006 par la règle non négociable « Contrat avec zoltar-infra » de `CLAUDE.md` (rejet des sous-commandes inconnues avec le code 2, `serve` ne migre jamais, variables par sous-commande).
  evidence: Seule la ligne de l'arborescence de `CLAUDE.md` mentionne le rejet ; un agent pourrait réintroduire un repli vers le serveur sans enfreindre aucune règle listée. Toute modification de `CLAUDE.md` est réservée à l'humain dans ce workflow.
