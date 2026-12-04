# Tests lancés depuis un hook git — correctif

> REQUIRED SUB-SKILL: Use stacked-tdd-mr. Tâche de correction (« Work without a test » → cause prouvée → critères ci-dessous).

**Cause prouvée (2026-12-04, clone jetable).**
- Un hook `pre-push` lancé depuis un worktree reçoit `GIT_DIR=<repo>/.git/worktrees/<nom>` (avec `GIT_EDITOR`, `GIT_EXEC_PATH`, `GIT_PREFIX`).
- Aucune tâche de test ne retire ces variables. Avec `GIT_DIR` exporté, le `git init <fixture>` d'un test ré-initialise le vrai dépôt (`core.bare = true` dans `.git/config` partagé) et ses commits partent sur le HEAD du vrai worktree.
- Fichiers qui fuient : `.config/tests/dotfiles.bats` (l. 70), `claude/hooks/tests/agent-guard.bats`, `worktree-location.bats`, `require-worktree.bats`, `never-merge-push.bats`.
- Le hook `pre-push` (`mise run test`) n'était pas installé ; `check` → `setup` → `prek install` l'a installé, et le premier push a écrit `core.bare = true` dans le vrai dépôt.
- HAR-001 échouait en local depuis un worktree, sans rapport avec les hooks : lancé depuis un dossier sous `~/.config/mise`, `mise dot apply` charge aussi le `config.toml` du checkout principal (recherche dans les dossiers parents), dont les `[dotfiles]` l'emportent ; depuis un dossier hors du dépôt, les liens pointent vers le dépôt testé.

**Slug** `hook-env`, préfixe `HOOK`, branche `chore/tooling-tools` (la migration ; `main` n'est plus outillé pour le harnais installé).

## Critères d'acceptation

### HOOK-001 — Les tests lancés depuis un hook git ne touchent pas le vrai dépôt

- **Étant donné** un clone jetable de ce dépôt, avec un worktree sous `.claude/worktrees/<nom>`, et l'environnement qu'un hook `pre-push` reçoit de ce worktree (`GIT_DIR` = le dossier git du worktree)
- **Quand** `mise run test:dotfiles` tourne depuis ce worktree avec cet environnement
- **Alors**
  - la tâche réussit (exit 0), HAR-001 compris
  - `core.bare` du clone vaut toujours `false`
  - le HEAD du worktree n'a pas bougé et `git status --short` du worktree est inchangé
- **Frontière** : la tâche mise `test:dotfiles`, dans le clone

### HOOK-002 — Toute tâche de test ou de mutation retire les variables git d'un hook

- **Étant donné** un fichier de tâche sous `mise-tasks/test/` ou `mise-tasks/mutation/` dont aucune ligne avant sa première commande n'est `unset $(git rev-parse --local-env-vars)`
- **Quand** `mise run lint:harness` tourne
- **Alors** il échoue et nomme ce fichier ; avec la ligne, il ne dit rien de ce fichier
- **Frontière** : la tâche mise `lint:harness` (`.config/lint-harness`)

## Hors critère

- La correction de HAR-001 (lancer `mise dot apply` depuis un dossier hors du dépôt) est prouvée par HOOK-001.
- Règle de travail ajoutée au skill `stacked-tdd-mr` : aucun échec local classé « environnemental » sans cause prouvée ; un rouge local qui revient passe par `systematic-debugging`, et le registre cite la preuve (commit `docs`).
