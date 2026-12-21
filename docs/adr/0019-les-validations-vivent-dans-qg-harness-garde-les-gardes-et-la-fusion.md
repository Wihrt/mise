# 19. Les validations vivent dans qg, harness garde les gardes et la fusion

Date : 2026-12-21

## Statut

Proposé

## Contexte

- Le binaire `harness` porte trois choses de nature différente (`harness/cmd/harness/main.go`, texte d'usage) :
  - des validations qui rendent un verdict sur un dépôt : `gate`, `check summary`, `criteria`, `diagram`, `lint`, `local` ;
  - des gardes câblés sur les appels d'outil de Claude Code : `hook <nom>` (`claude/settings.harness.json`) ;
  - de l'enchaînement : `merge-stack`, `cleanup`, `check run` et `check verify`.
- Le nom « harness » ne dit rien des validations, qui sont pourtant ce que les tâches mise, la CI et les dépôts consommateurs appellent.
- Le POC Fabro (`docs/superpowers/specs/2026-12-21-poc-fabro-design.md`) confie l'enchaînement à un graphe et n'attend du binaire que des validations. Un essai du 2026-12-21 montre que les agents de Fabro tournent hors de Claude Code : les gardes `harness hook` ne s'y déclenchent pas, les validations s'y appellent telles quelles comme commandes.
- Le numéro 19 est pris parce que 16, 17 et 18 sont portés par des branches non fusionnées (`feat/agent-env`, `feat/garde-de-preuve`, `feat/barriere-run`).
- Options :
  1. Renommer tout le binaire en `qg` : un seul geste, mais `qg hook never-merge` et `qg merge-stack` ne sont pas des portes de qualité, et tous les hooks changent de chemin.
  2. Deux binaires du même module, `qg` pour les validations et `harness` pour le reste : la frontière devient visible, les hooks ne bougent pas ; une archive de release à faire évoluer et les appelants à renommer.
  3. Ne rien changer avant la fin du POC : aucun coût maintenant, mais la nouvelle validation du POC naît sous le mauvais nom et le rapport du POC mesure un binaire mélangé.

## Décision

Nous construisons deux binaires depuis le module `harness/`. `qg` porte les validations : `gate`, `check summary`, `criteria`, `diagram`, `lint`, `local`, et toute validation nouvelle. `harness` garde `hook`, `merge-stack`, `cleanup`, `check run` et `check verify`. Une sous-commande n'existe que dans un seul des deux, sans alias. Les deux partagent les mêmes paquets internes et la même version, et sortent dans la même release. `harness k8s pss` reste en place jusqu'à sa propre décision (sortie de PSS).

## Conséquences

- Un orchestrateur autre que Claude Code (Fabro, la CI) ne dépend que de `qg`.
- Ce qui reste dans `harness` est la liste de ce qu'un orchestrateur externe pourrait rendre inutile : le rapport du POC la juge ligne par ligne.
- Les appelants des validations changent de nom dans ce dépôt (tâches mise, `CHECK_HARNESS`, skills, gabarits) dans la même merge request.
- Un dépôt consommateur épingle sa version (`"github:Wihrt/mise" = "X.Y.Z"`, ADR 0009) : rien ne casse chez lui tant qu'il ne monte pas de version, et la merge request de montée renomme ses appels.
- La release publie une archive par binaire. Un consommateur déclare chaque binaire qu'il utilise par un alias mise et son `asset_pattern`, comme ce dépôt le fait pour `rtk` et `rtk-proxy` (`config.toml`, `[tool_alias]`) : un dépôt qui n'a besoin que des validations ne reçoit que `qg`.
- À revoir aussi si le POC conclut que les gardes doivent suivre les agents hors de Claude Code (ADR 0018, non fusionné) : `harness` changerait alors de contour.
