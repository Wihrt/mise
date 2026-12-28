# 16. La barrière est ce que le shell de l'agent peut atteindre, pas ce que sa commande dit

Date : 2026-12-18

## Statut

Accepté

Amendé par l'[ADR 0022](0022-l-agent-fusionne-une-pile-sur-demande-par-harness-merge-stack.md) : la fusion peut se faire depuis une session, à la demande d'Arnaud.

## Contexte

- Les gardes `never-merge`, `cluster-guard` et `git-bypass-guard` lisent le texte d'une commande Bash pour refuser une action (ADR 0012). `shell-guard` existe pour que ce texte reste lisible (ADR 0015).
- Cette lecture se contourne sans intention de nuire. Relevé du 2026-12-18 sur la branche `feat/chaine-lue` : `g\h pr merge 12` et `x=gh; $x pr merge 1` passent `never-merge` ; la relecture de la merge request 231 a trouvé six autres formes en un tour (`bash -c '$1 pr merge 1' x gh`, `read CMD`, `declare`, `for`, `printf -v`, `exec "$0"`). Un script Python ou un binaire compilé échappent à toute lecture.
- Le shell de l'agent porte aujourd'hui l'identité d'Arnaud : `GITHUB_TOKEN` est dans son environnement, avec les portées `repo`, `delete_repo`, `admin:org` et `workflow`. Le jeu de règles de `main` sur `Wihrt/mise` exige une merge request, avec zéro approbation.
- Claude Code fournit une sandbox du shell (bubblewrap et socat sous Linux) : écritures limitées au dossier de travail, réseau filtré par nom d'hôte, variables et fichiers d'identifiants retirés (`sandbox.credentials`). Sa documentation prévient qu'elle n'est pas une frontière de sécurité, et qu'elle ne couvre ni les outils Read, Edit et Write, ni les hooks, ni les commandes tapées après `!`.
- Essais du 2026-12-18 sur ce poste, dans une session à part lancée avec `--settings` : la sandbox démarre ; `GITHUB_TOKEN` est absent du shell et `gh auth status` répond « not logged into any GitHub hosts » ; une écriture hors du worktree est refusée ; avec les caches de prek, Go et mise inscriptibles et quatre hôtes autorisés, `go test`, `git commit` (hooks prek compris) et `git ls-remote` passent ; `docker ps` est refusé ; une variable `GH_TOKEN` donnée au processus Claude Code arrive dans le shell.

Spec : `docs/superpowers/specs/2026-12-18-sandbox-du-shell-design.md` (SBX-001 à SBX-006).

Options pour empêcher l'agent de fusionner, d'écrire sur un cluster ou de détruire un dépôt :
1. Continuer à durcir la lecture des commandes. Compromis : aucun code à déplacer, mais chaque forme trouvée en appelle une autre.
2. Faire passer ces actions par un serveur MCP qui les filtre. Compromis : il faut réécrire ce que `gh` et `glab` font déjà, et le shell garde le jeton.
3. Retirer du shell ce qui permet l'action : sandbox, jeton faible pour l'agent, règle de la forge. Compromis : un compte robot à tenir, des réglages de sandbox à entretenir, et la fusion sort de la session.

Options pour l'identité de l'agent sur GitHub :
1. Un compte robot invité en écriture, avec une approbation requise sur la branche par défaut. Compromis : un compte de plus, et chaque fusion demande une approbation explicite.
2. Une application GitHub. Compromis : jetons d'une heure, donc un programme de renouvellement.
3. Le compte d'Arnaud avec un jeton réduit. Compromis : l'agent peut encore fusionner.

Options pour Docker, dont le socket permet de monter le dossier personnel dans un conteneur :
1. Laisser Docker joignable depuis le shell de l'agent. Compromis : la sandbox arrête l'erreur, pas un contournement voulu.
2. Retirer Docker à l'agent. Compromis : plus de tests de conteneur ni de stacks Compose lancés par l'agent.

## Décision

Ce qu'un agent ne doit pas faire, son shell ne peut pas le faire : la barrière est l'accès, pas le texte de la commande.

Le shell de l'agent tourne sous la sandbox de Claude Code sur le poste, sans relance possible hors sandbox. Les jetons et les fichiers d'identifiants d'Arnaud en sont retirés.

L'agent agit sur la forge avec un jeton à lui, donné au processus Claude Code : sous `GH_TOKEN` pour GitHub, où un compte robot porte son identité et où la branche par défaut exige une approbation ; sous `GITLAB_ACCESS_TOKEN` pour GitLab, avec un jeton réduit et une branche par défaut protégée. Dans les deux cas, c'est la forge qui refuse la fusion.

Docker reste joignable depuis le shell de l'agent.

Les gardes qui lisent le texte restent en place comme rappels. Aucune forme de commande n'y est plus ajoutée.

## Conséquences

- Plus facile : une commande écrite autrement, un script ou un binaire ne changent plus rien à ce que l'agent peut atteindre.
- Plus facile : `shell-guard` peut être retiré, et `never-merge`, `cluster-guard` et `git-bypass-guard` allégés, dans une spec ultérieure.
- Plus difficile : la fusion sort de la session. Dans une session Claude Code, `gh` porte l'identité du robot, y compris après `!`. Arnaud approuve et fusionne depuis GitHub ou depuis son propre terminal, où il lance aussi `harness merge-stack`.
- Plus difficile : les réglages de sandbox (dossiers inscriptibles, hôtes autorisés) sont à compléter quand un outil nouveau écrit ou télécharge ailleurs.
- Limite acceptée : Docker joignable est une sortie de la sandbox pour qui la cherche. La garantie reste le jeton faible et la règle de la forge.
- Limite acceptée : les outils Read, Edit et Write ne sont pas sous sandbox ; les règles `permissions.deny` existantes continuent de les couvrir.
- Non essayé : GitLab (portées qu'autorise l'instance, push avec `GITLAB_ACCESS_TOKEN`), à vérifier à la mise en service.
- Non couvert : l'image d'agent `docker/agent`, déjà un conteneur.
- À revoir si : une action irréversible reste possible avec le jeton du robot, ou si la sandbox bloque le flux courant plus d'une fois par semaine.
