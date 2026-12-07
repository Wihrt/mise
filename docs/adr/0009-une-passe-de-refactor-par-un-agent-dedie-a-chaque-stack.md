# 9. Une passe de refactor par un agent dédié à chaque stack

Date : 2026-12-07

## Statut

Proposé

## Contexte

Le seul refactor du workflow est facultatif et fait par l'implementer sur son propre code (`claude/agents/implementer.md:30`). Le reste du dépôt n'est jamais repris, et aucun outil ne signale le code mort : le besoin `deadcode` est réservé mais requis par aucun outil (`harness/internal/domain/tooling/declaration.go:17,28`). L'utilisateur veut que le code s'améliore à chaque passage. Idée reprise d'ECC (`refactor-cleaner`, `code-simplifier`), réécrite pour Go et Python.

Spec : `docs/superpowers/specs/2026-12-07-passe-de-refactor-design.md`.

Options considérées :

1. Agent `refactorer` dédié, skill `refactor-pass` (modes tâche, stack, autonome), portes `harness gate deadcode` (exceptions justifiées dans `DEADCODE.md`) et `harness gate refactor` (périmètre) : un œil neuf et des contrôles mesurés ; le plus de travail.
2. Même chose, code mort par une tâche lint et les listes blanches natives : moins de code, mais exclusions sans raison obligatoire ni détection des exclusions périmées.
3. Refactor de l'implementer rendu obligatoire : le plus léger, mais l'implementer relit son propre code.

## Décision

Option 1. Toute tâche d'une stack passe par le `refactorer` (Sonnet) sur le code qu'elle touche ; toute stack se termine par une MR `refactor` sur tout le dépôt, plafonnée à 10 constats ; la même passe se lance seule hors stack. Le code mort est jugé par `deadcode` (Go) et `vulture` (Python), lus par le harnais, avec des exceptions justifiées sur le modèle de `COVERAGE.md`. `harness gate refactor` refuse toute passe qui contient un commit autre que `refactor`, touche un test d'acceptation ou un fichier d'exceptions. Le `refactorer` peut en revanche contester un test d'acceptation par `CRITERION-ISSUE` avec un critère proposé ; l'orchestrateur tranche et l'acceptance-writer réécrit, comme pour toute contestation. L'implementer garde son refactor structurel facultatif ; le `refactorer` passe après lui.

## Conséquences

- Le code est repris à chaque tâche et à chaque stack ; une stack compte une MR de plus.
- Coût en jetons et en temps : un agent de plus par tâche, une passe complète par stack.
- Les dépôts Go et Python doivent déclarer le besoin `deadcode` ; leur migration est une suite séparée.
- La qualité des doublons et simplifications reste un jugement de modèle ; seuls le code mort et le périmètre sont mesurés.
- À revoir si les passes `stack` produisent régulièrement des MR rejetées ou vides : le plafond ou la fréquence changera.
