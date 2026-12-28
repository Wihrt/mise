# 22. L'agent fusionne une pile sur demande, par harness merge-stack

Date : 2026-12-28

## Statut

Proposé

Amende l'[ADR 0016](0016-la-barriere-est-ce-que-le-shell-de-l-agent-peut-atteindre.md) : la fusion peut se faire depuis une session, à la demande d'Arnaud.

## Contexte

- L'ADR 0016 fait sortir la fusion de la session : sur le poste, l'agent porte l'identité d'un robot et la forge refuse sa fusion. `claude/CLAUDE.md` et les skills en ont tiré « never run `harness merge-stack` ».
- Dans une session cloud, il n'y a pas de robot : `gh api user` y répond avec le compte d'Arnaud (relevé du 2026-12-28). La forge n'y refuse donc pas la fusion à l'agent ; seuls la règle et le hook `never-merge` le retiennent.
- Le 2026-12-27, Arnaud a demandé trois fois dans une session cloud la fusion d'une pile de dix-huit PR vertes. La règle, puis l'usage de GraphQL par `harness`, l'ont renvoyé à son terminal.
- Le hook `never-merge` répond déjà `ask` à `harness merge-stack` et `deny` à `gh pr merge` et aux appels d'API qui fusionnent (`harness/internal/app/nevermerge.go`, FUS-009) : la règle écrite est plus stricte que le hook.

Options :
1. Garder la règle. Compromis : aucune fusion ne part d'une session, mais Arnaud a besoin d'un terminal pour chaque pile.
2. Autoriser `harness merge-stack` quand le message d'Arnaud le demande. Compromis : dans une session cloud, la garantie devient l'accord demandé par le hook, et non plus un refus de la forge.
3. Autoriser toute commande de fusion sur demande. Compromis : plus souple, mais `gh pr merge` ne vérifie ni la pile avant, ni la branche par défaut après.

## Décision

L'agent lance `harness merge-stack <MR du haut>` quand Arnaud le demande dans son message, pour la pile ou la merge request qu'il nomme. Une demande ne vaut que pour cette pile. L'agent lance d'abord `--dry-run` et s'arrête au premier obstacle. Le hook `never-merge` reste inchangé : il demande l'accord avant la fusion, et refuse toute autre façon de fusionner.

Quand la forge refuse la fusion à l'identité de la session, l'agent le dit et donne la commande à Arnaud.

## Conséquences

- Plus facile : une pile verte se fusionne depuis une session cloud, téléphone compris.
- Plus difficile : dans une session cloud, un agent qui passerait outre la règle et le hook ne serait pas arrêté par la forge. C'était déjà vrai avant cette décision.
- Inchangé : sur le poste, le robot de l'ADR 0016 ne peut toujours pas fusionner sans approbation.
- Condition : `harness` parle encore à GitHub par GraphQL, que les sessions cloud refusent. La fusion n'y sera possible qu'après son passage à l'API REST.
- À revoir si : une fusion part sans demande d'Arnaud, ou si les sessions cloud reçoivent une identité de robot.
