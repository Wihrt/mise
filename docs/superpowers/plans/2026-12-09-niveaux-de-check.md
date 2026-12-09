# Niveaux de check — plan d'implémentation

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (via `stacked-tdd-mr`) to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** un dépôt outillé a une tâche `check` à trois niveaux (`lite`, `normal`, `full`) où le diff choisit les suites, posée par les gabarits et vérifiée par l'audit.

**Architecture:** `check` est un fichier de tâche bash qui enchaîne : prek, puis `mise run --affected` sur les tâches de `CHECK_TASKS`. La sélection est faite par mise sur les `sources` des tâches ; le script ne lit aucune sortie pour décider. L'audit (Go, `harness/`) lit `sources` et `CHECK_TASKS` par la commande `mise`, comme le reste.

**Tech Stack:** bash (fichiers de tâche), mise 2026.11.10 (`--affected`), prek, Go (harnais), tests d'acceptation `harness/acceptance` (binaire et `mise` sur dépôt jetable), gremlins.

**Spec:** `claude/docs/specs/2026-12-09-niveaux-de-check-design.md` (ADR 0007). Ses « faits établis » valent pour chaque tâche : ne pas les redécouvrir.

## Global Constraints

- Une seule tâche d'entrée : `mise run check <niveau> [--plan]`, niveau parmi `lite`, `normal`, `full`, défaut `normal`. Aucune tâche `check:*`, aucun préfixe réservé, aucune tâche enveloppe.
- Variables, toutes dans `[env]` du `mise.toml` du dépôt : `CHECK_TASKS` (noms séparés par des espaces, dans l'ordre de passage), `CHECK_BASE` (défaut `origin/main`), `CHECK_DOWN` (facultative, une tâche), `CHECK_ENV` (facultative, affectations `NOM=valeur` séparées par des espaces).
- `check` exporte `CHECK_LEVEL` (`lite`, `normal`, `full`) à ce qu'il lance.
- `CHECK_BASE` remplace `MUTATION_BASE` partout (gabarits, ce dépôt, sa CI, le skill). `MUTATION_FULL` ne change pas.
- `normal` et `full` lancent mise avec `--jobs 1 --force` ; `normal` ajoute `--affected --affected-base "$CHECK_BASE"`, `full` ajoute `--continue-on-error`.
- Une tâche qui lance une commande est un fichier sous `mise-tasks/` (ADR 0006) ; chaque argument d'une tâche a un `env=`.
- Le script enchaîne et garde ; il ne décide rien d'après une sortie qu'il lirait. Ce qui décide est mise (`--affected`) ou le Go du harnais.
- Sorties de l'audit inchangées : lignes `OK`, `MISSING: détail`, `ACCEPTED: raison`, puis `PASS` ou `FAIL`.
- Aucun code de test d'acceptation dans ce plan : l'acceptance-writer l'écrit depuis les critères.
- Commits conventionnels ; sous-agents en Sonnet ou Haiku ; une merge request par tâche, empilées.

## Review Focus

1. `CHECK_TASKS` vide ou absent : `check normal` et `check full` doivent échouer en le disant, pas passer faute de suite (tâche 1).
2. `CHECK_BASE` égal à HEAD (diff vide) en `normal` : la passe dit qu'il n'y a rien à vérifier et sort 0 sans lancer de suite ni de démarrage (tâche 1).
3. Un nom de `CHECK_TASKS` qui est une tâche composée (`test`) : l'audit le refuse, car `--affected` la jouerait en bloc (tâche 3).
4. Un besoin requis couvert seulement par le hook `pre-push` `mise run test` : il reste accepté par la spec ; vérifier que l'audit suit toujours `depends` depuis la tâche d'un hook (tâche 3).
5. Un dépôt en monorepo : hors périmètre (question ouverte 1 de la spec) ; `ServiceSocle` ne reçoit aucune des nouvelles lignes, et un test le fige (tâche 3).

---

### Task 1: la tâche `check` des gabarits

**Critères :** NIV-001, NIV-002, NIV-003, NIV-004, NIV-005, NIV-006, NIV-007. **Mode :** atdd. **Tâche de test :** `test:go`. **Slug :** check.

**Files:**
- Create: `claude/skills/repo-tooling/templates/mise-tasks/check`
- Modify: `claude/skills/repo-tooling/templates/mise.toml` : retirer `[tasks.check]` ; ajouter `min_version = "2026.11.10"` ; ajouter `[env]` avec `CHECK_BASE = "{{ get_env(name='CHECK_BASE', default='origin/main') }}"` et `CHECK_TASKS = ""` suivi d'un commentaire qui dit de le remplir avec les tâches des parties copiées.
- Modify: `claude/skills/repo-tooling/templates/mutation/mise.toml` : `MUTATION_BASE` devient `CHECK_BASE` (la ligne part, la base est dans `mise.toml`).
- Modify: `claude/skills/repo-tooling/templates/{go,py}/mise-tasks/{test,mutation}/*`, `templates/{go,py}/container/mise-tasks/test/container`, `templates/helm/mise-tasks/mutation/helm/*` : une ligne `#MISE sources=[...]` chacune, et `CHECK_BASE` là où `MUTATION_BASE` était lu.
- Modify: `claude/skills/repo-tooling/templates/monorepo.toml` : son `check` racine n'est pas touché (hors périmètre), un commentaire le dit.
- Modify: `harness/acceptance/templates_test.go`, `harness/acceptance/mutation_*_test.go` : `MUTATION_BASE=` devient `CHECK_BASE=` dans les appels existants.
- Test: `harness/acceptance/check_levels_test.go` (acceptance-writer).

**Interfaces:**
- Consumes: `fromTemplates(t, dir, parts...)`, `mergeMise(t, dir, fragment)`, `newRepo`, `run`, `runBoth` de `harness/acceptance`.
- Produces: le fichier de tâche `check`, son en-tête exact :
  ```
  #MISE description="Check the change: lite (prek on the changed files), normal (the suites the diff touches), full (every suite)"
  #USAGE arg "[level]" env="CHECK_LEVEL" default="normal" { choices "lite" "normal" "full" }
  #USAGE flag "--plan" env="CHECK_PLAN" help="say what the level would run, and why, without running it"
  ```
  et les `sources` des gabarits :
  | Tâche | `sources` |
  |---|---|
  | `test:go` | `["**/*.go", "go.mod", "go.sum"]` |
  | `mutation:go` | `["**/*.go", "!**/*_test.go", "go.mod", "go.sum"]` |
  | `test:py` | `["**/*.py", "pyproject.toml", "uv.lock"]` |
  | `mutation:py` | `["src/**/*.py", "pyproject.toml", "uv.lock"]` |
  | `test:container` | les sources de la suite du langage, plus `["Dockerfile", "compose*.yaml"]` |
  | `mutation:helm:<chart>` | `["<chart>/**"]` |

- [ ] **Step 1: vérifier sur mise 2026.11.10 ce que la spec ne dit pas.** Dans un dépôt jetable : (a) une ligne `#MISE sources=[...]` d'un fichier de tâche est lue (`mise tasks ls --json` la montre : déjà vu) ; (b) une variable exportée par le script avant `mise run` l'emporte sur la même variable de `[env]` de `mise.toml` dans la tâche lancée ; sinon noter comment `CHECK_ENV` doit être appliqué ; (c) `mise run --affected` refuse ou non un arbre sale quand seuls les commits doivent compter (`--affected-committed`). Écrire les trois réponses en commentaire en tête du fichier `check`. Une réponse qui contredit la spec : BLOCKED, avec la sortie.
- [ ] **Step 2: acceptance-writer** : `check_levels_test.go`, `TestNIV001_*` à `TestNIV007_*`, sur un dépôt jetable fait par `fromTemplates` avec deux suites factices ajoutées par `mergeMise` (des fichiers de tâche qui écrivent leur nom dans un journal), l'une dépendant d'un démarrage factice.
- [ ] **Step 3: rouge vu** : `go test ./acceptance -run 'TestNIV00[1-7]' -count=1` dans `harness/`.
- [ ] **Step 4: écrire `templates/mise-tasks/check`.** Des fonctions, dans cet ordre d'appel :
  - `apply_env` : exporte chaque affectation de `CHECK_ENV`.
  - `lite` : `prek run`, avec `--from-ref "$CHECK_BASE" --to-ref HEAD` si l'appelant a donné `CHECK_BASE`.
  - `refuse_unseen` (normal) : échec « commit first » si `git status --porcelain` n'est pas vide ; échec « no ref $CHECK_BASE to compare with: fetch it or pass CHECK_BASE » si `git rev-parse --verify` échoue.
  - `tasks` : échec « CHECK_TASKS is empty: name the tasks the levels run in mise.toml » si la liste est vide ; sinon les noms joints par ` ::: `.
  - `plan` : `mise run --affected --affected-base "$CHECK_BASE" --affected-explain` (normal) ou la liste complète (full), sans rien lancer.
  - `normal` : `prek run --from-ref "$CHECK_BASE" --to-ref HEAD --skip no-commit-to-branch`, puis `mise run --jobs 1 --force --affected --affected-base "$CHECK_BASE" <tâches>` ; « nothing changed since $CHECK_BASE » et code 0 si `git diff --quiet "$CHECK_BASE"...HEAD`.
  - `full` : `mise run lint`, puis `mise run --jobs 1 --force --continue-on-error <tâches>`.
  - `down` : `mise run "$CHECK_DOWN"` si la variable est posée ; installé par `trap ... EXIT` avant de lancer les suites de `normal` et de `full`, jamais pour `lite` ni `--plan`.
- [ ] **Step 5: `sources` et `CHECK_BASE` dans les parties** (tableau ci-dessus), `mise.toml` du gabarit, appels `MUTATION_BASE=` des tests existants.
- [ ] **Step 6: vert** : `go test ./acceptance -count=1` dans `harness/` ; `mise run lint`.
- [ ] **Step 7: commit** `feat(tooling): la tâche check des gabarits a trois niveaux, le diff choisit par les sources`.

### Task 2: ce dépôt adopte `check`

**Critères :** aucun (`chore(tooling)`). **Mode :** direct. **Tâche de test :** `check`. **Slug :** adoption.

**Files:**
- Create: `mise-tasks/check` : le fichier du gabarit, à l'identique.
- Modify: `.config/mise.toml` : retirer `[tasks.check]` ; `min_version = "2026.11.10"` ; `[env]` : `CHECK_BASE` à la place de `MUTATION_BASE`, `CHECK_TASKS = "test:dotfiles test:hooks test:go mutation:go"`.
- Modify: `mise-tasks/test/{go,hooks,dotfiles}`, `mise-tasks/mutation/go` : `#MISE sources=[...]` ; `mutation/go` lit `CHECK_BASE`.
  | Tâche | `sources` |
  |---|---|
  | `test:go` | `["harness/**", "claude/skills/repo-tooling/templates/**"]` (les tests d'acceptation copient les gabarits) |
  | `mutation:go` | `["harness/**/*.go", "!harness/**/*_test.go", "harness/go.mod", "harness/go.sum"]` |
  | `test:hooks` | `["claude/hooks/**", "claude/settings.json", "harness/**/*.go"]` |
  | `test:dotfiles` | `[".config/**", "tasks/**"]` |
- Modify: `stack.toml` : `[tests.mutation] task = "mutation:go"`.
- Modify: `.github/workflows/ci.yml` : l'étape lance `mise run check full`, avec `CHECK_BASE` à la place de `MUTATION_BASE` (même expression). `mutation-full.yml` inchangé.
- Modify: `MISE.md` (`mise run docs:mise`), `README.md` et `docs/README.md` là où `mise run check` est décrit.

**Interfaces:**
- Consumes: le fichier `check` de la tâche 1.
- Produces: rien pour la tâche 3.

- [ ] **Step 1:** copier `check`, poser `sources`, `CHECK_TASKS`, `CHECK_BASE`.
- [ ] **Step 2:** `mise run check normal --plan` sur une branche qui ne change qu'un fichier de `claude/hooks/` nomme `test:hooks` seul ; sur un fichier de `harness/internal/`, `test:go`, `test:hooks` et `mutation:go`. Citer les deux sorties dans le rapport.
- [ ] **Step 3:** `mise run check full` : code 0. `.tdd/harness local tooling --repo .` (après `mise run build:harness`) : `PASS`.
- [ ] **Step 4:** CI, docs, `MISE.md`. `mise run lint` : code 0.
- [ ] **Step 5: commit** `chore(tooling): ce dépôt passe à check lite, normal et full`.

### Task 3: l'audit vérifie les niveaux

**Critères :** NIV-008, NIV-009. **Mode :** atdd. **Tâche de test :** `test:go`. **Slug :** audit.

**Files:**
- Modify: `harness/internal/domain/tooling/socle.go` (+ test) : `Task.Sources []string` ; `MiseConfig.CheckTasks []string` ; `func Check(tasks map[string]Task) Line` ; `func CheckTasks(names []string, tasks map[string]Task) Line` ; `func Covered(names []string, tasks map[string]Task, hooks []Hook) map[string]bool` ; `Reached` est retirée, `reachFrom` reste et sert à `Covered` pour les tâches des hooks. `Socle` ajoute les deux lignes après `TaskFiles` ; `ServiceSocle` ne change pas.
- Modify: `harness/internal/domain/tooling/requirements.go` (+ test) : `needLine` et `Needs` prennent `covered map[string]bool` ; le message devient `task <task> is not in CHECK_TASKS or run by a hook`.
- Modify: `harness/internal/adapters/mise/config.go` (+ test) : `decodeTasks` lit `sources` (`json:"sources"`) ; `Reader.Config` lance aussi `mise env --json` et remplit `CheckTasks` (valeur de `CHECK_TASKS` découpée sur les blancs).
- Modify: `harness/internal/app/tooling/audit.go` (+ test) : `covered := tooling.Covered(socle.Mise.CheckTasks, socle.Mise.Tasks, socle.Hooks)` à la place de `Reached`.
- Modify: `harness/acceptance/helpers_test.go` : `tooledFiles` et `miseToml` posent `check` (copié des gabarits), `CHECK_TASKS` et des `sources`, pour que les tests existants gardent un dépôt conforme.
- Modify: `claude/skills/repo-tooling/SKILL.md` : lignes 10 à 13, 31, 56, 93, 100, 114 à 116 (`check`, prek, CI, `MUTATION_BASE`) ; `claude/skills/repo-tooling/templates/` déjà à jour.
- Modify: `docs/README.md` : les lignes de l'audit.
- Test: `harness/acceptance/tooling_levels_test.go` (acceptance-writer).

**Interfaces:**
- Consumes: le fichier `check` et son en-tête (tâche 1) : un argument d'`env` `CHECK_LEVEL`, un drapeau d'`env` `CHECK_PLAN`.
- Produces: lignes de l'audit, texte exact :
  | Exigence | Détail d'un `MISSING` |
  |---|---|
  | `check` | `no argument with env CHECK_LEVEL` ; `no flag with env CHECK_PLAN` |
  | `check tasks` | `CHECK_TASKS is empty` ; `<tâche> does not exist` ; `<tâche> declares no sources` ; `<tâche> composes other tasks: name the tasks it runs` |
  | `<besoin>` | `task <tâche> is not in CHECK_TASKS or run by a hook` |

- [ ] **Step 1: acceptance-writer** : `tooling_levels_test.go`, `TestNIV008_*`, `TestNIV009_*`.
- [ ] **Step 2: rouge vu** : `go test ./acceptance -run 'TestNIV00[89]' -count=1`.
- [ ] **Step 3: domaine, avec ses tests unitaires de table** : `TestCheck`, `TestCheckTasks`, `TestCovered` dans `socle_test.go` ; `TestNeedsWiring` adapté. Cas à couvrir : liste vide ; nom inconnu ; tâche sans `sources` ; tâche composée (`Commands` faux et `Runs` ou `Depends` non vides) ; besoin couvert par la liste ; besoin couvert par la dépendance d'une tâche de hook actif ; besoin couvert seulement par un hook `manual` (refusé) ; `TestSocleOrder` avec les deux lignes ; `ServiceSocle` sans elles.
- [ ] **Step 4: adaptateur et cas d'usage** : `sources` et `CHECK_TASKS` lus ; `fakeMise` et `conforming()` de `audit_test.go` mis à jour.
- [ ] **Step 5: vert** : `go test ./... -count=1` dans `harness/` ; `mise run build:harness && .tdd/harness local tooling --repo .` : `PASS`, aucune ligne `ACCEPTED`.
- [ ] **Step 6: skill et docs**, puis `mise run check full` : code 0 (il joue `mutation:go` sur le diff).
- [ ] **Step 7: commit** `feat(tooling): l'audit vérifie check, CHECK_TASKS et les sources des suites`.

---

## Après ce plan

Un second plan, dans neon-drifters, une fois la PR #171 fusionnée et le harnais de ce plan publié : les suites reçoivent les `sources` des filtres prek actuels ; les neuf tâches `check*`, les variantes `*:gate`, `cmd/gate needs`, les hooks `manual` et les neuf `[exceptions]` partent.
