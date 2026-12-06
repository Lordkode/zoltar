---
title: "Addendum au brief Zoltar"
created: 2026-12-05
updated: 2026-12-05
---

# Addendum au brief Zoltar

Matière destinée aux documents en aval (PRD, architecture). Les sources viennent d'une recherche web du 2026-12-05, faite sur des extraits de pages. Elles sont à revérifier avant toute décision.

## Détail des principes de construction

- **Une plateforme et des modules.** Le noyau porte les services communs : connecteurs vers l'extérieur (agendas, mails, tickets), stockage, tâches planifiées, notifications. Chaque brique est un module qui s'y branche par un contrat stable.
- **Deux sortes de flags.** Il ne faut pas les confondre.
  - Les **flags de livraison** sont temporaires : ils cachent une fonctionnalité inachevée, et on les retire une fois qu'elle est stable (ADR-0003).
  - Les **interrupteurs de module** (*kill switch*) sont permanents : ils éteignent une brique entière sans redéploiement.
- **Une tranche fine d'abord.** Une seule source traverse toutes les couches jusqu'en prod, comme l'a fait `zoltar-api` pour la chaîne de livraison.
- **Je lis chez mes clients, j'écris chez moi.** Zoltar n'a que des accès en lecture sur les outils des clients. Il n'écrit que dans mes outils personnels (agenda perso, Linear perso).
- **Le staging tourne sur des comptes de test.** Ce sont un compte Google, un compte Microsoft et un Jira gratuit. Rien n'oblige à brancher les vrais comptes en staging.
- **Les données se restaurent.** Le staging protège la prod contre le code, pas contre la perte de données : base corrompue, VPS perdu, migration ratée. Une sauvegarde jamais restaurée n'en est pas une.

## Détail des risques

- **Droit d'accès aux outils des clients.**
  - Microsoft 365 et Google Workspace peuvent exiger le consentement d'un administrateur pour une application tierce. Chaque tenant est configuré différemment.
  - Mes contrats de consultant peuvent interdire de copier des données d'un client sur un serveur personnel.
  - Replis possibles : un agenda publié au format ICS par le client, ou la collecte des seules métadonnées (heure, lien, titre).
- **Captation de l'activité.** La brique 1 construit les connecteurs (agendas, tickets) dont la collecte du soir aura besoin. Le cockpit prépare donc le terrain du rapport d'activité.
- **Le labo qui dévore l'outil.** Avec deux ou trois soirées par semaine, multiplier les technologies nouvelles peut empêcher toute brique d'aboutir.

## Paysage : outils comparables

- **OpenClaw** (ex-Clawdbot, puis Moltbot) : agent personnel généraliste (shell, mail, messageries). Sa sécurité est très critiquée : un audit de janvier 2026 relève des vulnérabilités critiques. [Snyk](https://snyk.io/articles/clawdbot-ai-assistant/)
- **Khoj** : IA sur notes et documents, uniquement auto-hébergée depuis l'arrêt de son cloud en avril 2026, sous licence AGPL. Ne couvre ni les finances ni la facturation. [GitHub](https://github.com/khoj-ai/khoj)
- **Briques finances** (à vérifier) : Firefly III (comptabilité perso, API REST), Actual Budget (budget), Ghostfolio (portefeuille). On peut les intégrer par API plutôt que de les refaire.
- **n8n** : orchestration de workflows ; licence « Sustainable Use » (conditions à vérifier).
- **Constat** : aucun outil ne couvre le journal par client, le rapport mensuel et la veille sectorielle. Ce cœur est à construire.

## Contrainte de sécurité : agents branchés sur le mail et l'agenda

- **Modèle de menace** : la « lethal trifecta » ([Simon Willison](https://simonwillison.net/2025/Jun/16/the-lethal-trifecta/)), c'est-à-dire des données privées, du contenu non fiable et un canal de sortie réunis dans un même agent.
- **Attaques documentées** :
  - un mail piégé a fait fuiter une clé privée chez OpenClaw (source : article Snyk ci-dessus, à vérifier) ;
  - une invitation d'agenda piégée a permis à un chercheur de détourner le connecteur Gmail de ChatGPT ([Tom's Hardware](https://www.tomshardware.com/tech-industry/cyber-security/researcher-shows-how-comprimised-calendar-invite-can-hijack-chatgpt)).
- **Pistes de conception** :
  - lecture seule ;
  - aucun envoi automatique ;
  - LLM de synthèse sans outil d'écriture ni sortie réseau ;
  - contenu des mails et des invitations traité comme non fiable ;
  - politique déterministe plutôt que consignes dans le prompt.
- **Brique existante** : Google propose un [serveur MCP Gmail](https://developers.google.com/workspace/gmail/api/guides/configure-mcp-server).

## Veille sur la filière arachide : sources candidates

- **Banque mondiale, prix alimentaires mensuels (RTFP)** : 51 marchés au Bénin, de 2007 à 2026 ; présence de l'arachide (à confirmer). [Microdata](https://microdata.worldbank.org/catalog/8636)
- **FEWS NET Data Explorer** : une API et un « Benin Data Book ». [Aide FEWS NET](https://help.fews.net/fde/v3/benin-data-book)
- **FAO** : FAOSTAT pour la production et le commerce ; [GIEWS](https://www.fao.org/giews/countrybrief/country.jsp?code=BEN&lang=en) pour la fiche pays.
- **Contexte** : [fiche du Trésor sur l'agriculture béninoise](https://www.tresor.economie.gouv.fr/Articles/618ccf4c-40a3-42e5-9ed2-16e956497e45/files/79bde58b-551c-4ba1-80e6-d78e90d42e1c) (nov. 2025).
- **Pistes non explorées** : flux RSS de presse, prix mondiaux (Pink Sheet de la Banque mondiale, USDA FAS).
- **Inconnue** : aucune série récente de prix de l'arachide au Bénin n'est confirmée. Il faut tester les API avant de s'engager.
