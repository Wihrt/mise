# 6. Une tâche mise qui lance une commande est un fichier sous mise-tasks

Date : 2026-12-01

## Statut

Proposé

## Contexte

Les tâches d'un dépôt vivaient dans `mise.toml` avec leur script en chaîne de caractères, ou renvoyaient à un script du dépôt (`.config/lint-harness`, `tasks/gate.sh`) qui n'existe que pour elles. Un script en chaîne TOML ne se lit pas par shellcheck ni par shfmt, ne se relit pas comme du code, et `mise.toml` grossit jusqu'à ne plus montrer ce qui compose quoi. Un script appelé par une tâche cache ce que la tâche fait derrière un second fichier.

Spec : `claude/docs/specs/2026-12-01-outillage-impose-design.md` (OUT-016).

## Décision

Une tâche qui lance une commande est un fichier exécutable sous `mise-tasks/`, un fichier par tâche, son script dedans, ses `description`, `depends`, `dir` et `usage` en lignes `#MISE` et `#USAGE` d'en-tête. `mise.toml` garde les outils et les tâches qui en composent d'autres : un `run` fait seulement d'entrées `{ task = … }` ou `{ tasks = [...] }`, ou des `depends`. `harness local tooling` refuse une tâche de `mise.toml` dont `run` porte une commande (`MISSING task files: <tâche>: move it to mise-tasks/<chemin>`) et un fichier de tâche que git ne suit pas.

## Conséquences

- Un script lu par une seule tâche est la tâche : il y est déplacé. Un script appelé aussi par autre chose qu'une tâche (un test bats, un programme) reste un fichier à part.
- Une différence voulue avec les chaînes `run` : un fichier de tâche tourne sous `set -euo pipefail` (mise lançait la chaîne avec `errexit` seulement). Les arguments passés après `--` (`mise run test:go -- -run X`) sont transmis par `"$@"` à la commande qui les recevait, la dernière de la chaîne, sauf pour `test:hooks` et `test:dotfiles` où c'est `bats`.
- La lecture de l'usage d'une tâche fichier coûte un appel `mise tasks info` par fichier qui porte une ligne `USAGE` ; ils sont lancés par huit.
- Les modèles du skill `repo-tooling` sont convertis : un arbre de fichiers de tâche (`claude/skills/repo-tooling/templates/`), fait.
