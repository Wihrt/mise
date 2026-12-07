# 9. L'étape Refactor du TDD est faite par un agent dédié, piloté par des mesures

Date : 2026-12-07

## Statut

Proposé

## Contexte

Les stacks font le Red (acceptance-writer) et le Green (implementer) ; le Refactor n'est qu'une option du Green (`claude/agents/implementer.md:30`). Un agent à qui l'on demande seulement « d'améliorer le code » n'a pas de cible : il produit du bruit ou rien. Des outils en donnent une : sur `harness/`, le 2026-12-07, `deadcode` signale une fonction morte et `gocognit` cinq fonctions trop complexes (jusqu'à 57). Le découpage des domaines, lui, n'est pas mesurable et reste à l'appréciation de l'utilisateur.

Spec : `docs/superpowers/specs/2026-12-07-etape-refactor-design.md`.

Options considérées :

1. Agent `refactorer` (Sonnet) dédié, qui traite la liste de constats de `harness refactor findings` (code mort, doublons, complexité ; Go et Python) sur les fichiers de la tâche, contrôlé par `harness gate refactor` : cible mesurée et vérifiable ; ce qu'aucun outil ne mesure lui échappe.
2. Agent au jugement libre : couvre tout, rien ne vérifie ce qu'il fait.
3. Pas d'agent, seuils bloquants respectés par le Green : le moins cher, le code ne s'améliore qu'au franchissement d'un seuil.

## Décision

Option 1. Chaque tâche d'une stack a trois étapes : Red, Green, Refactor. Le `refactorer` ne traite que les constats listés par le harnais, tests unitaires compris ; il ne déplace aucune frontière de domaine. Il peut contester un test d'acceptation par `CRITERION-ISSUE` avec un critère proposé ; l'orchestrateur tranche et l'acceptance-writer réécrit. `harness gate refactor` refuse toute passe qui contient un commit autre que `refactor`, touche un test d'acceptation ou `COVERAGE.md`. L'implementer ne fait plus que le Green.

## Conséquences

- Le code et les tests se simplifient à chaque tâche, sur des cibles citables.
- Un agent Sonnet de plus par tâche ; la mutation reste une fois par tâche.
- Les dépôts Go et Python déclarent le besoin `refactor` et ses outils (`deadcode`, `vulture`, `pylint`) ; leur migration est une suite séparée.
- Nommage et découpage restent hors mesure : revue finale et appréciation de l'utilisateur.
- À revoir si les seuils donnent des listes vides ou ingérables, ou si les `SKIPPED` dominent.
