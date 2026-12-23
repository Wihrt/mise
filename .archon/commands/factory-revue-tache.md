---
description: Relit la tâche courante, sans écrire
---

Tu relis UNE tâche livrée d'un run Archon, par rapport à la spec dont le chemin est `git config factory.spec`. La tâche est celle de le fichier que nomme `git rev-parse --git-path factory-current` (son slug) ; ses critères d'acceptation sont dans le plan, le fichier ajouté sous `docs/superpowers/plans/` depuis la base (`git config factory.base`). Lis le diff de la tâche depuis `mise trust -q && mise run factory:task-base` (`git diff $(mise run factory:task-base)`), avec `git log` : chaque critère de la tâche est-il tenu par le code et par ses tests, rien n'est-il livré hors périmètre, les commits suivent-ils `feat(<slug>)` / `test(<slug>): acceptance` ?

Tu n'écris rien : ne modifie, ne crée et ne supprime aucun fichier, ne committe pas, ne lance aucune commande qui écrit dans le dépôt.

Termine ta réponse par une dernière ligne, seule : `REVUE OK`, ou, après la liste des écarts (chacun avec son fichier et sa ligne), `REVUE KO`. Une réponse dont la dernière ligne n'est pas `REVUE OK` est un refus : `qg` lit cette ligne, et l'agent d'implémentation rappelé reçoit ta réponse comme consigne.
