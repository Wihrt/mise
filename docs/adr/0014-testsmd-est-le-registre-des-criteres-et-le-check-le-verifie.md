# 14. `TESTS.md` est le registre des critères, et `check` vérifie que chacun a sa preuve

Date : 2026-12-11

## Statut

Proposé

## Contexte

La méthode du harnais (`stacked-tdd-mr`) exige qu'une spec énonce des critères d'acceptation et que chacun soit prouvé par un test. Qu'aucun critère ne reste sans test ne repose que sur le jugement d'un modèle : un verdict non déterministe, rendu par le système qu'il contrôle, sans trace en CI, et qui disparaît dès qu'un autre agent ou un humain fait le changement.

Les critères se trouvent dans des specs (parfois dans un plan pour un correctif), à plusieurs endroits selon le dépôt. neon-drifters tient déjà un `TESTS.md` qui liste ses scénarios, avec une ligne `Implemented by:` en texte libre ; les autres dépôts n'en ont pas.

Spec : `claude/docs/specs/2026-12-11-registre-criteres-design.md`.

## Décision

- `TESTS.md`, à la racine d'un dépôt, est le registre des critères d'acceptation. Une spec ou un plan peut définir ou recopier un critère ; il doit exister au registre, ou être nommé dans le `Replaces:` d'une entrée.
- Chaque entrée nomme ses fichiers de preuve (`Implemented by:`, des chemins), et chacun cite l'identifiant `[ID]`. Le lien se vérifie dans les deux sens par une simple recherche de texte, quel que soit le langage des tests.
- Un critère sans test ne reste pas au registre : il en sort, et la trace reste dans `Replaces:` de son successeur et dans git. Pas de fichier d'exceptions.
- `harness criteria` rend le verdict. La tâche `check` du gabarit `repo-tooling` l'appelle à `normal` (violations touchées depuis `CHECK_BASE`) et à `full` (tout) ; ce n'est pas une suite de `CHECK_TASKS`, qu'un dépôt pourrait ne pas déclarer.

## Conséquences

- La règle vaut quel que soit l'auteur du changement (agent, autre harnais, humain).
- Ce qui reste un jugement est nommé comme tel : qu'un test vérifie bien son critère (revue, écriture à l'aveugle, mutation).
- Chaque dépôt qui a des specs doit tenir un `TESTS.md` conforme avant de reprendre le gabarit : mise dans la même pile, puis neon-drifters et homelab chacun dans sa merge request.
- Le gabarit étant copié et non synchronisé, un dépôt qui ne le reprend pas n'a pas l'étape.
