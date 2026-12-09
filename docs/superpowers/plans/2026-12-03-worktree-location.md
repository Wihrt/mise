# Emplacement des worktrees — plan d'implémentation

> **For agentic workers:** REQUIRED SUB-SKILL: Use stacked-tdd-mr (wrapper over superpowers:subagent-driven-development) to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** la garde `require-worktree` refuse éditions et commits dans un worktree hors de `<checkout principal>/.claude/worktrees/`, et `.claude/worktrees/` est ignoré par git partout.

**Architecture:** une méthode de plus sur le port `Checkout` (`harness/internal/app/worktree.go`), implémentée par `git.Repo` (`harness/internal/adapters/git/repo.go`) ; `RequireWorktree` l'interroge après le contrôle existant du checkout principal. Le gitignore global est posé par une entrée `line` de `[dotfiles]` dans `config.toml`.

**Tech Stack:** Go (harness), bats (acceptance), mise `[dotfiles]`.

**Spec:** `docs/superpowers/specs/2026-12-03-worktree-location-design.md` (WTL-001..WTL-005)

## Global Constraints

- Emplacement attendu : `<racine du checkout principal>/.claude/worktrees/`.
- Garde active seulement pour un dépôt qui a un remote `origin`.
- Le comportement actuel dans le checkout principal (refus, exemption des fichiers ignorés) ne change pas.
- git n'est appelé que dans `harness/internal/adapters/git/` ; `app` ne dépend que du port.
- Le contenu existant de `~/.config/git/ignore` est conservé.

## Review Focus

1. Worktree sous un dossier dont le nom commence par `.claude/worktrees` sans en être un enfant (`.claude/worktrees-old/x`) : refusé — test unitaire de l'adaptateur (Task 1, Step 3).
2. Chemins avec liens symboliques (checkout principal atteint par un lien, `/tmp` → `/private/tmp`) : la comparaison se fait sur chemins résolus — test unitaire de l'adaptateur (Task 1, Step 3).
3. Fichier visé qui n'existe pas encore (`Write` d'un nouveau fichier dans un sous-dossier absent) : le dossier existant le plus proche décide, comme aujourd'hui — couvert par la remontée existante de `edit()`, test unitaire app (Task 1, Step 3).
4. Dossier hors de tout dépôt git : autorisé — test unitaire de l'adaptateur (Task 1, Step 3).
5. Checkout principal lui-même : le message reste celui du checkout principal, pas celui d'emplacement — test unitaire app (Task 1, Step 3).

---

### Task 1: garde d'emplacement des worktrees

**Criteria:** WTL-001, WTL-002, WTL-003, WTL-004 · **Frontière :** `harness hook require-worktree` (bats dans `claude/hooks/tests/`, nouveau fichier, lancé par `test:hooks`)

**Branch:** `feat/worktree-location` (base `origin/main`, porte le commit de spec `fbb71cd`)

**Files:**
- Modify: `harness/internal/app/worktree.go` (port `Checkout`, `Evaluate`, `edit`)
- Modify: `harness/internal/adapters/git/repo.go` (implémentation)
- Test: `harness/internal/app/` (tests de `RequireWorktree` existants, fake `Checkout`), `harness/internal/adapters/git/repo_test.go`
- Modify: `claude/CLAUDE.md` (section Worktrees)
- Modify: `claude/skills/parallel-repo-plan-dispatch/SKILL.md:37-38`, `claude/skills/parallel-repo-plan-dispatch/templates/task-brief.md:10`

**Interfaces:**
- Produces: sur le port `Checkout`, `WorktreeHome(dir string) (home string, misplaced bool)` — `misplaced` vrai quand `dir` est dans un worktree lié d'un dépôt qui a un remote `origin` et dont la racine (`--show-toplevel`, résolue) n'est pas sous `home` ; `home` = `<racine du checkout principal>/.claude/worktrees` (racine principale = parent de `git rev-parse --path-format=absolute --git-common-dir`, résolu). Faux hors git, dans le checkout principal, sans `origin`.

- [ ] **Step 1: acceptance (acceptance-writer)** — WTL-001..004, rouges sur le binaire actuel ; commit `test(worktree-location): acceptance`.
- [ ] **Step 2: run** `mise run test:hooks` — attendu : WTL-001 et WTL-002 `not ok` (décision `allow`), WTL-003 et WTL-004 `ok`.
- [ ] **Step 3: unit tests**
  - adaptateur (`repo_test.go`, dépôts git temporaires) : worktree lié hors home + `origin` → `misplaced` et `home` = `<main>/.claude/worktrees` ; sous `<main>/.claude/worktrees/x` → non ; sous `<main>/.claude/worktrees-old/x` → oui ; sans `origin` → non ; checkout principal → non ; hors git → non ; main atteint par un lien symbolique → même verdict que par le chemin réel.
  - app (fake `Checkout`) : édition dans un worktree `misplaced` → refus dont le message contient `home` et `git worktree add <home>/` ; `git commit` et `git -C <dir> commit` idem ; checkout principal → message actuel inchangé ; worktree bien placé → autorisé.
- [ ] **Step 4: implement** `WorktreeHome` dans `git.Repo`, puis dans `RequireWorktree.edit` et la boucle des commits de `Evaluate` : après le contrôle du checkout principal (inchangé), si `WorktreeHome(dir)` répond `misplaced`, refuser avec un message qui nomme `home` et donne `git worktree add <home>/<nom> <branche>`. Pas d'exemption des fichiers ignorés dans ce cas.
- [ ] **Step 5: docs** — `claude/CLAUDE.md` section Worktrees, ajouter : « Worktrees live in `<repo>/.claude/worktrees/<name>`, never beside the clone; the hook refuses edits and commits elsewhere. » ; dans `parallel-repo-plan-dispatch`, remplacer `<main>-wt-<sujet>` et `../REPO_NAME-BRANCH` par `<main>/.claude/worktrees/<sujet>` (chemin absolu conservé).
- [ ] **Step 6: verify** — `mise run test:hooks` : 0 `not ok` ; `mise run test:go` vert ; `MUTATION_BASE=origin/main mise run mutation` exit 0, `Lived: 0`.
- [ ] **Step 7: commit** `feat(worktree-location): garde d'emplacement des worktrees`.

### Task 2: `.claude/worktrees/` dans le gitignore global

**Criteria:** WTL-005 · **Frontière :** `mise dot apply` sur `HOME` jetable (`.config/tests/dotfiles.bats`, lancé par `test:dotfiles`)

**Branch:** `feat/worktree-ignore` (base `feat/worktree-location`)

**Files:**
- Modify: `config.toml` (`[dotfiles]`)
- Test: `.config/tests/dotfiles.bats`

**Interfaces:**
- Consumes: rien de Task 1.

- [ ] **Step 1: acceptance (acceptance-writer)** — WTL-005, rouge ; commit `test(worktree-ignore): acceptance`.
- [ ] **Step 2: run** — `test:dotfiles` depuis un dossier hors `$HOME` (le lancer sous `$HOME` échoue sur HAR-001, hors champ, voir spec) ou CI ; attendu : WTL-005 `not ok` (`git check-ignore` exit 1).
- [ ] **Step 3: implement** — dans `[dotfiles]` de `config.toml`, entrée `"~/.config/git/ignore/claude-worktrees" = { line = ".claude/worktrees/" }` (même forme que `~/.bashrc/local-bin`), avec un commentaire d'une ligne : pourquoi (worktrees sous `.claude/worktrees/`, spec WTL-005).
- [ ] **Step 4: verify** — WTL-005 et les autres tests de `dotfiles.bats` `ok` ; CI verte. Pas de code Go : pas de mutation.
- [ ] **Step 5: commit** `feat(worktree-ignore): .claude/worktrees ignoré partout`.

### Task 3: corrections de la revue finale

**Criteria:** WTL-006 · **Frontière :** `harness hook require-worktree` (`claude/hooks/tests/worktree-location.bats`)

**Branch:** `feat/worktree-ignore` (top of the stack; Ruling: fixes on top, the stack merges as a whole)

**Files:**
- Modify: `harness/internal/app/worktree.go` (message de refus, commentaire de `RequireWorktree`, port)
- Modify: `harness/internal/adapters/git/repo.go` si le port change
- Modify: `claude/skills/parallel-repo-plan-dispatch/SKILL.md:37`, `templates/task-brief.md:10`

- [ ] **Step 1: acceptance (acceptance-writer)** — WTL-006, rouge ; commit `test(worktree-location): acceptance WTL-006`.
- [ ] **Step 2: fix** — le message de refus (édition et commit) ajoute `git worktree move <racine du worktree> <home>/<basename de la racine>` ; la racine vient du port (`WorktreeHome` rend aussi la racine du worktree, ou méthode voisine). Commentaire de `RequireWorktree` : il refuse aussi hors de `.claude/worktrees/`.
- [ ] **Step 3: docs** — `parallel-repo-plan-dispatch/SKILL.md:37` : `<dir>` devient `<main>/.claude/worktrees/<sujet>` et la phrase qui fait supprimer les worktrees « nested inside the clone » est réécrite (seul l'emplacement `.claude/worktrees/` dans le clone est correct, chemin absolu) ; `templates/task-brief.md:10` : `ROOT_DIR/REPO_NAME/.claude/worktrees/BRANCH` (placeholders en majuscules, comme le reste du gabarit).
- [ ] **Step 4: refactor** — port `Checkout` à 4 méthodes : extraire un port consommateur `WorktreeLocator` (1 méthode) que `RequireWorktree` reçoit à côté de `Checkout` (hexagonal-go : 1 à 3 méthodes). Commit `refactor(worktree-location)`, tests inchangés hors câblage.
- [ ] **Step 5: verify** — `mise run test:hooks` 0 `not ok` ; `mise run test:go` ; `MUTATION_BASE=origin/feat/worktree-location mise run mutation` exit 0, `Lived: 0`.
