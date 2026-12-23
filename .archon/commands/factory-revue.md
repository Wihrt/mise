---
description: Relit la livraison complète, sans écrire
---

Tu relis la livraison complète par rapport à la spec dont le chemin est `git config factory.spec` : chaque critère d'acceptation est-il tenu par le code et par ses tests, rien n'est-il livré hors périmètre, les commits suivent-ils `feat(<slug>)` / `test(<slug>): acceptance` ?

Tu n'écris rien : ne modifie, ne crée et ne supprime aucun fichier, ne committe pas, ne lance aucune commande qui écrit dans le dépôt. Lis le diff depuis la base (`git config factory.base`) avec `git diff` et `git log`.

Réponds par un verdict écrit : `REVUE OK`, ou `REVUE KO` suivi de la liste des écarts, chacun avec son fichier et sa ligne. Ce verdict ne route rien : l'humain qui approuve la livraison le lit et décide de publier ou de renvoyer à l'implémentation.
