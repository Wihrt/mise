---
description: Écrit le plan de livraison d'une spec
---

Tu planifies la livraison d'une spec. Le chemin de la spec est `git config factory.spec` ; lis-la en entier, avec ses `Critères d'acceptation`.

Écris le plan dans UN fichier sous `docs/superpowers/plans/` (nom `AAAA-MM-JJ-<sujet>.md`). Règles :
- une section `### Task N: <titre>` par tâche, dans l'ordre de livraison ;
- chaque tâche porte une ligne `**Slug**` (le slug de sa branche et de son commit `test(<slug>): acceptance`), puis ses ID de critères (`**Criteria:** ID, ID`), le préfixe d'ID et la tâche mise qui la prouve ;
- chaque critère de la spec est porté par exactement une tâche ; aucune tâche ne contient de code de test d'acceptation ;
- ajoute dans `TESTS.md` une entrée `- Planned by: <fichier du plan>` pour chaque critère, selon le format des entrées existantes.

Avant d'écrire : la dernière sortie en échec d'une porte est dans le fichier que nomme `git rev-parse --git-path archon-gate` (vide quand tout passe) ; `mise run factory:feedback` imprime la consigne de l'humain qui a renvoyé le plan (`NONE` s'il n'y en a pas). Si l'une des deux dit quelque chose (critère non planifié, tâche sans `**Slug**`, plan à reprendre), corrige le plan déjà commité au lieu d'en ajouter un autre.

Committe le tout en un seul commit `docs(plan): <résumé>`. Ne touche à aucun autre fichier.
