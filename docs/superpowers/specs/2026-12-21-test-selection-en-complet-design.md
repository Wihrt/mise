# `--test-selection` en mutation complète Go

## Intention

La mutation complète Go (`MUTATION_FULL=1`) mute tout le code. Sur un gros dépôt, relancer tous les tests du module pour chaque mutant coûte trop cher. `gremlins unleash --test-selection` ne lance, pour chaque mutant, que les tests qui exécutent la ligne mutée. La spec `2026-12-08-gremlins-080-design.md` l'interdit partout (critère GRM-004) sur la foi d'une mesure faite sur un diff. Cette spec le rend en exécution complète.

## Objectifs

- L'exécution complète de `mutation:go` passe `--test-selection` à `gremlins unleash`, en plus de `--cross-package`.
- L'exécution sur diff ne change pas : ni `--cross-package`, ni `--test-selection`.

## Non-objectifs

- Aucune variable d'activation : le drapeau est toujours présent en exécution complète.
- Aucune mesure de durée sur ce dépôt avant la fusion. Décision d'Arnaud du 2026-12-21 : le drapeau a déjà été essayé sur d'autres projets, et le besoin porte sur la grosse volumétrie.
- Les tâches `mutation:py` et `mutation:helm` ne changent pas.

## Anti-objectifs

- Allonger le `check` d'une tâche : la mesure du 2026-12-08 (365 s avec le drapeau contre 83 s sans, sur un diff) reste la raison de ne pas l'ajouter à l'exécution sur diff.

## Approches

1. **Toujours présent en exécution complète (retenue).** Une ligne par tâche ; le comportement se lit dans la tâche. La carte des tests se paie une fois et s'amortit sur tous les mutants du module.
2. **Variable d'activation** (`MUTATION_TEST_SELECTION=1`). Laisse le choix à chaque dépôt, mais ajoute un réglage que personne ne demande et une branche de plus à prouver. Écartée.
3. **Présent partout, diff compris.** Écartée par la mesure du 2026-12-08 : un diff mute trop peu de code pour amortir la carte.

## Conception

- **Gabarit Go.** `claude/skills/repo-tooling/templates/go/mise-tasks/mutation/go` : l'appel de l'exécution complète devient `gremlins unleash --cross-package --test-selection …`. L'appel sur diff ne change pas.
- **Tâche de ce dépôt.** `mise-tasks/mutation/go` reçoit le même changement, vérifié par lecture en revue : le critère porte sur le gabarit.
- **Textes.** `claude/skills/repo-tooling/SKILL.md` (ligne « Go: the verdict is… ») dit que l'exécution complète passe les deux drapeaux. La spec `2026-12-08-gremlins-080-design.md` reste telle quelle : elle date sa décision, celle-ci la remplace.
- **Registre.** GRM-007 remplace GRM-004 dans `TESTS.md` (`- Replaces: GRM-004`), et `harness/acceptance/mutation_selection_test.go` cite `[GRM-007]`.

Pas de section `## Diagramme` : aucun paquet Go ne change (deux scripts de tâche et un texte), et `harness diagram` n'a pas d'extracteur pour ce dépôt (`ERROR no diagram extractor for the stack of the repository (none)`, 2026-12-21).

### Laissé au constructeur

- L'ordre des deux drapeaux sur la ligne de commande.

## Critères d'acceptation

### GRM-007 — Le modèle Go élargit et sélectionne les tests en exécution complète seulement
- **Étant donné** un module construit depuis le modèle Go, un `gremlins` espion qui note ses arguments, et une ligne Go changée depuis `CHECK_BASE`
- **Quand** `mise run mutation:go` est lancé, puis `MUTATION_FULL=1 mise run mutation:go`
- **Alors**
  - au premier appel, les arguments de `gremlins unleash` ne contiennent pas `--cross-package`
  - au premier appel, ils ne contiennent pas `--test-selection`
  - au second appel, ils contiennent `--cross-package`
  - au second appel, ils contiennent `--test-selection`
  - la dernière ligne de chaque exécution est celle de la porte
- **Frontière** : tâche `mutation:go` du modèle
- **Remplace** : GRM-004
