# 14. La preuve d'une merge request est ce que la CI a jugé

Date : 2026-12-14

## Statut

Proposé

## Contexte

- Le harnais doit donner une preuve de qualité pour chaque merge request. La règle voulue (Arnaud, 2026-12-14) : les tests passent, et le harnais vérifie que les tests ont bien été lancés.
- Aujourd'hui la CI joue `mise run check full`, mais rien ne fait échouer une suite qui joue zéro test, un test sauté, un critère sans test, ou un test d'acceptation retouché après coup. `harness check summary` affiche ces faits sans les juger.
- Le reste de la preuve est déclaré par l'agent : la porte de couverture est jouée sur sa machine, `.tdd/check-proof.json` est local et ignoré par git, le registre des arbitrages est relu par un autre agent.
- Cas réel : mise#211 (2026-12-14), cinq checks verts, aucun fichier Go modifié, donc aucune mutation ; la merge request prouve « les tests passent » sans dire lesquels ont tourné pour quels critères.
- L'ADR 0012 pose que les règles de livraison vivent dans le dépôt et que la CI en est le dernier filet.

Spec : `docs/superpowers/specs/2026-12-14-preuve-jugee-en-ci-design.md` (PRF-001 à PRF-007).

Options :
1. Garder la preuve chez l'orchestrateur (preuve de `check` relue, portes citées dans le rapport de statut). Compromis : rien à changer, mais la preuve reste la parole d'un agent et ne se lit pas depuis la merge request.
2. Publier sur la merge request la preuve faite par l'agent. Compromis : lisible, mais toujours produite par celui qu'elle juge.
3. Faire juger par la CI, sur un clone neuf, ce qui fait la preuve, et y déclarer les critères livrés par une ligne du commit d'acceptation. Compromis : une commande de plus dans `check`, une convention de message de commit, et un commit `chore(tooling)` par dépôt outillé.

## Décision

La preuve d'une merge request est ce que `mise run check full` a jugé en CI. Ce que l'agent constate sur sa machine sert à aller vite, pas à prouver.

En conséquence :
- `check` appelle une porte du harnais après les suites ; elle fait échouer la passe quand une suite de tests n'a pas tourné ou n'a joué aucun test, quand un test est sauté sans exception motivée, quand un critère livré n'a pas de test réussi, ou quand un test d'acceptation est retouché par un commit de code ;
- le commit d'acceptation déclare les critères qu'il livre par une ligne `Criteres: <ID> …` ; une merge request qui porte un commit `feat` sans aucune de ces lignes est refusée ;
- ce que la merge request change à la règle qui la juge (`CHECK_TASKS`, exceptions, hooks, CI, tests supprimés) est montré dans le résumé du job, sans refus ;
- en CI, une porte qui ne peut pas tourner fait échouer la passe.

`harness check run` et `check verify` restent : ils évitent à l'orchestrateur de rejouer une passe, ils ne sont pas la preuve.

## Conséquences

- Plus facile : « CI verte » a un sens précis et identique dans tous les dépôts outillés ; un relecteur lit dans le résumé du job quelles suites ont tourné, combien de tests, pour quels critères.
- Plus facile : le corps d'une merge request pourra être généré depuis les lignes `Criteres:`, sans la forge.
- Plus difficile : un test sauté ou une suite absente de la CI demande une exception écrite, avec sa raison, dans `stack.toml`.
- Plus difficile : une merge request qui modifie légitimement sa règle l'affiche à chaque fois.
- La preuve ne dit toujours pas qu'un test détecte une régression : c'est le rôle de la mutation, de la couverture, et d'un lot suivant (rejouer les tests d'acceptation sur le commit d'avant).
- Rien n'oblige la forge à exiger la CI verte : c'est un réglage du dépôt, hors du harnais.
- À revoir si : les exceptions de tests sautés se multiplient au point de ne plus être lues, ou si la convention `Criteres:` est régulièrement oubliée malgré le refus.
