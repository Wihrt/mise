# 15. Un garde lit ce qu'il peut lire, et ne demande que ce que le dépôt ne juge pas

Date : 2026-12-18

## Statut

Proposé

## Contexte

- Les hooks Claude Code du harnais refusent ou demandent avant un appel d'outil (ADR 0012). Deux d'entre eux coûtent des tours sans protéger une action :
  - `shell-guard` refuse toute forme `bash -c CHAÎNE`, parce que les autres gardes ne lisent pas la chaîne (`harness/internal/app/shellguard.go:5-6`). Le refus vaut aussi quand la chaîne est un littéral que l'analyseur sait lire.
  - `config-guard` demande à chaque écriture d'un fichier de la liste `harness/internal/domain/qualityconfig.go:12-18`, création comprise. `mise.toml`, `stack.toml` et `pyproject.toml` y figurent, et la mise en place d'un dépôt les écrit tous.
- `shell-guard` a reçu une quinzaine de correctifs en deux jours pour des refus à tort (2026-12-01 et 2026-12-02, dont `de3295e`, `875a6b5`).
- L'audit `harness local tooling` juge déjà `mise.toml` et `stack.toml` à chaque commit, par `tooling-guard` : outil manquant, tâche manquante, `CHECK_TASKS` vide (`harness/internal/domain/tooling/socle.go:263-268`).
- L'analyseur de commandes (`harness/internal/adapters/shell/parser.go`, `mvdan.cc/sh/v3`) descend déjà dans les sous-shells et les substitutions de commande. Il ne descend pas dans la chaîne d'un `bash -c`.

Spec : `docs/superpowers/specs/2026-12-18-allegement-des-gardes-design.md` (ALG-001 à ALG-012).

Options pour `shell-guard` :
1. Le passer en simple conseil. Compromis : plus aucun refus à tort, mais `bash -c 'gh pr merge 12'` échappe à `never-merge`, et de même pour `cluster-guard` et `git-bypass-guard`.
2. Lire la chaîne quand elle est littérale ou donnée par une variable que l'appel affecte, et demander confirmation pour celle que l'analyseur ne peut pas lire. Compromis : un peu de code dans l'analyseur, mais les autres gardes gardent leur vue.
3. Ne rien changer. Compromis : les refus à tort restent.

Options pour `config-guard` :
1. Le retirer. Compromis : un linter affaibli passe sans que personne le voie.
2. Ne plus demander pour une création ni pour les fichiers que l'audit juge déjà. Compromis : la liste des fichiers gardés se raccourcit, et un port de lecture du disque entre dans la politique.

Options pour `tooling-guard`, qui refuse aujourd'hui les commits de tout dépôt non outillé, y compris un fork ou un essai jetable :
1. Demander au lieu de refuser. Compromis : la demande revient à chaque commit.
2. Ne refuser que dans un dépôt qui a un `stack.toml`, conseiller ailleurs. Compromis : un dépôt jamais initialisé passe avec un simple conseil.

## Décision

Un garde lit tout ce que l'analyseur sait lire avant de refuser : la chaîne littérale d'un `bash -c` ou d'un `sh -c` est analysée comme une commande, et chaque garde juge ce qu'elle contient. Une variable dont l'appel donne lui-même la valeur littérale est lue de la même façon. Une chaîne que l'analyseur ne peut pas lire (valeur calculée ou venue de l'environnement) est soumise à confirmation ; `eval` et le script reçu par un tube restent refusés.

Un garde qui porte une convention ne s'impose que là où le dépôt y a adhéré : `tooling-guard` ne refuse que dans un dépôt dont l'index contient `stack.toml`, et conseille ailleurs.

Un garde ne demande confirmation que pour ce qu'aucun contrôle du dépôt ne juge : `config-guard` ne demande plus pour la création d'un fichier, ni pour `mise.toml`, ses variantes et `stack.toml`, que l'audit d'outillage juge à chaque commit.

## Conséquences

- Plus facile : une commande écrite sous `bash -c '…'` passe quand ce qu'elle lance passerait seul, et la mise en place d'un dépôt ne déclenche plus de demande.
- Plus difficile : l'analyseur porte une récursion de plus, bornée comme les autres.
- Plus difficile : un dépôt à soi jamais initialisé ne reçoit plus qu'un conseil.
- `tooling-guard` reste en place dans les dépôts qui ont un `stack.toml`. Le hook prek `commit-msg` ne porte pas encore la règle d'outillage (`mise-tasks/hook/commit-msg` ne lance que `cog verify`) : le garde reste le seul juge tant que la spec `2026-12-10-regles-hors-de-claude` n'est pas livrée.
- À revoir si : une forme de chaîne lue à tort laisse passer une commande qu'un garde aurait refusée, ou si un fichier sorti de `config-guard` est affaibli sans que l'audit le voie.
