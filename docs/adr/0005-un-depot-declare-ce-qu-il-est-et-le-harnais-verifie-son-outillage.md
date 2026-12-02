# 5. Un dépôt déclare ce qu'il est et le harnais vérifie son outillage

Date : 2026-12-01

## Statut

Proposé

## Contexte

Un agent ne doit rien livrer dans un dépôt qui n'a pas le socle : prek, `mise.toml` qui porte tout, tâches de lint et de test, tests unitaires, d'architecture, d'acceptation et de mutation, Renovate. Jusqu'ici la règle tient en une phrase de `stacked-tdd-mr` (« dépôt non conforme : la première tâche est `chore(tooling)` »), que l'agent applique ou non. Le harnais ne sait détecter que la pile (`harness local stack`, `harness/internal/domain/layout/layout.go`) ; il ignore si un service expose une API ou une IHM, et ce que le dépôt livre.

Spec : `claude/docs/specs/2026-12-01-outillage-impose-design.md`.

Options pour la déclaration :
- les réponses Copier de DevKit : une seule source, mais un projet peut ne pas venir de DevKit ;
- un fichier propre au harnais, écrit par une étape d'initialisation : indépendant de la provenance ;
- la détection dans le code : peu fiable, non déterministe.

Options pour l'imposer :
- une commande que les skills appellent : l'agent peut passer outre ;
- la commande et un garde-fou sur les commits : rien d'autre que l'outillage ne se committe ;
- le résultat injecté au début de session : informatif.

## Décision

Nous déclarons ce qu'est un dépôt dans `stack.toml` à sa racine (langages, disposition, ce qu'il expose, ce qu'il livre), écrit par le skill `repo-init`. La commande `harness local tooling` en déduit les exigences et vérifie leur présence. Un besoin est nommé par son rôle, et rempli par une tâche mise, quel que soit l'outil. Tant que l'audit échoue, le hook `tooling-guard` ne laisse passer que les commits `chore(tooling)` et `docs`.

## Conséquences

- Un dépôt est conforme ou non quelle que soit sa provenance ; les gabarits de `repo-tooling` sont le moyen le plus court de le devenir.
- Ajouter une exigence, c'est ajouter une règle au harnais ; elle ne s'active que lorsqu'un outil la satisfait.
- Le premier commit d'outillage d'un dépôt ancien peut être gros.
- La déclaration est le maillon faible : elle est relue dans la merge request d'outillage, et l'audit recoupe ce qu'il peut vérifier seul.
- À revoir si des dépôts légitimes ne peuvent pas porter de `stack.toml`, ou si les dispenses se multiplient.
