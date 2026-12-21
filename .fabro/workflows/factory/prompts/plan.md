Tu planifies la livraison d'une spec. Le chemin de la spec est le but du run (`goal`) ; lis-la en entier, avec ses `Critères d'acceptation`.

Écris le plan dans UN fichier sous `docs/superpowers/plans/` (nom `AAAA-MM-JJ-<sujet>.md`). Règles :
- une section `### Task N: <titre>` par tâche, dans l'ordre de livraison ;
- chaque tâche porte une ligne `**Slug**` (le slug de sa branche et de son commit `test(<slug>): acceptance`), puis ses ID de critères (`**Criteria:** ID, ID`), le préfixe d'ID et la tâche mise qui la prouve ;
- chaque critère de la spec est porté par exactement une tâche ; aucune tâche ne contient de code de test d'acceptation ;
- ajoute dans `TESTS.md` une entrée `- Planned by: <fichier du plan>` pour chaque critère, selon le format des entrées existantes.

Si un retour de contrôle ou d'un humain figure dans le contexte (critère non planifié, tâche sans `**Slug**`, plan à reprendre), corrige le plan en conséquence.

Committe le tout en un seul commit `docs(plan): <résumé>`. Ne touche à aucun autre fichier.
