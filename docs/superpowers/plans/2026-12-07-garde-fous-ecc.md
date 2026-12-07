# Garde-fous repris d'ECC — plan d'implémentation

> **For agentic workers:** REQUIRED SUB-SKILL: Use stacked-tdd-mr (wrapper over superpowers:subagent-driven-development) to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** cinq garde-fous dans le harnais : refus du contournement des hooks git, `permissions.deny` sur les clés du poste, confirmation avant d'écrire une config de qualité, `harness lint claude`, `harness lint unicode`.

**Architecture:** deux politiques de hook dans `harness/internal/app` (même forme que `ShellGuard` : `New…(parser)`, `Evaluate(domain.Request) domain.Decision`), branchées dans `policy()` de `harness/cmd/harness/main.go` et dans `claude/settings.json`. Deux contrôles dans un nouveau package `harness/internal/app/lint`, exposés par une sous-commande `harness lint <claude|unicode>` (`harness/cmd/harness/lint.go`, sur le modèle de `k8s.go`) et lancés par des tâches `mise-tasks/lint/*` via `.tdd/harness`.

**Tech Stack:** Go (module `harness/`), go-toml (déjà dépendance), mise tasks, prek, bats.

**Spec:** `docs/superpowers/specs/2026-12-07-garde-fous-ecc-design.md`

## Global Constraints

- Aucun fichier ECC importé ; toute décision en Go avec tests unitaires (mesurés par `mise run mutation`).
- Aucun mécanisme pour désactiver un garde-fou (variable, exception par branche).
- Messages de hook en anglais, comme les hooks existants ; refus = `domain.Denied`, confirmation = `domain.Asked`, sinon `domain.Allowed()`.
- Sortie des lints : une ligne par défaut `lint:<claude|unicode>: <fichier>[:<ligne>:<colonne>]: <problème>`, code 1 s'il y en a, 0 sinon, sortie vide si rien.
- Acceptation dans `harness/acceptance/` (binaire `harness`, entrée JSON de hook) ; écrite par `acceptance-writer` à partir des critères, jamais dans ce plan.

## Review Focus

1. Un `--no-verify` dans une valeur (message de commit, argument de `grep`) n'est pas un flag : `git commit -m "… --no-verify …"` passe. → Task 1, `TestGitBypassIgnoresFlagInsideValue`.
2. `-n` groupé avec un flag à valeur (`git commit -nm x`, `-anm`) est refusé, mais `git commit -m -n` (valeur `-n`) passe. → Task 1, `TestGitBypassGroupedShortFlags`.
3. Un chemin de worktree (`/home/u/repo/.claude/worktrees/x/mise.toml`) déclenche `ask` comme à la racine ; `mise.toml.bak`, `my-mise.toml` ne le déclenchent pas. → Task 3, `TestConfigGuardMatchesByNameNotSubstring`.
4. Un `config.toml` dont l'entrée `[dotfiles]` existe sous une autre forme TOML (table inline ou table complète) est accepté. → Task 4, `TestDotfilesEntryForms`.
5. Une ligne contenant plusieurs caractères interdits les rapporte tous, colonne en runes (pas en octets). → Task 5, `TestUnicodeColumnsAreRunes`.

---

### Task 1: `git-bypass-guard` (A1)

**Slug** `git-bypass`, préfixe `BYP`, branche `feat/git-bypass-guard` (renommer `feat/ecc-guards`, qui porte déjà les deux commits de spec ; cette MR les livre). **Criteria:** BYP-001, BYP-002, BYP-003. **Frontière** : binaire `harness`, `claude/settings.json`.

**Files:**
- Modify: `harness/internal/domain/invocation.go` (accès aux affectations)
- Test: `harness/internal/domain/invocation_test.go`
- Create: `harness/internal/app/gitbypass.go`
- Test: `harness/internal/app/gitbypass_test.go`
- Modify: `harness/cmd/harness/main.go` (`policy()` : `case "git-bypass-guard"`), `harness/cmd/harness/main_test.go` (une ligne de table : refus et passage)
- Modify: `claude/settings.json` (entrée PreToolUse `Bash` → `~/.local/bin/harness hook git-bypass-guard`, après `shell-guard`)

**Interfaces:**
- Produces (domain) : `func (i Invocation) Assignments() []string` — les mots `NAME=valeur` qui précèdent le programme, y compris ceux passés à `env` (`env A=1 B=2 git` → `["A=1","B=2"]`), dans l'ordre. `Unwrap` ne change pas.
- Produces (app) : `type GitBypassGuard struct`, `func NewGitBypassGuard(parser CommandParser) *GitBypassGuard`, `func (g *GitBypassGuard) Evaluate(req domain.Request) domain.Decision`.
- Consumes : `gitSub`, `gitFlags` (`internal/app/hooks.go`), `Invocation.Unwrap`, `FlagValues`, `HasArg`, `Operands`.

- [ ] **Step 1: tests unitaires `Assignments`** — `TestAssignments` : `FOO=1 git x` → `["FOO=1"]` ; `env A=1 B=2 git` → `["A=1","B=2"]` ; `sudo SKIP=x git` → `["SKIP=x"]` ; `git x` → `nil` ; `git commit -m A=1` → `nil`.
- [ ] **Step 2:** `go test ./internal/domain/ -run TestAssignments` → FAIL (méthode absente).
- [ ] **Step 3:** implémenter `Assignments` (réutiliser la regexp `assignment` de `wrappers.go`).
- [ ] **Step 4: tests unitaires de la politique** dans `gitbypass_test.go`, tables nommées :
  - `TestGitBypassDenies` : chaque forme de BYP-001 → `Verdict == domain.Deny` et `Reason` contient la forme (`--no-verify`, `core.hooksPath`, `include.path`, `includeIf`, `GIT_CONFIG_COUNT`, `GIT_CONFIG_PARAMETERS`, `SKIP`, `HUSKY`, `PRE_COMMIT_ALLOW_NO_CONFIG`, `alias`, `prek uninstall`).
  - `TestGitBypassAllows` : chaque forme de BYP-002 → `domain.Allow`.
  - `TestGitBypassIgnoresFlagInsideValue` : `git commit -m "x --no-verify"`, `git commit -F msg --cleanup=strip` → Allow.
  - `TestGitBypassGroupedShortFlags` : `git commit -nm x`, `git commit -anm x` → Deny ; `git commit -m -n` → Allow ; `git push -n` → Allow.
  - `TestGitBypassNonBashIsAllowed` : `Tool: "Edit"` → Allow.
- [ ] **Step 5:** `go test ./internal/app/ -run TestGitBypass` → FAIL.
- [ ] **Step 6:** implémenter. Règles (spec « A1 » + « Précisions ») :
  - sous-commandes à `--no-verify` : `commit`, `push`, `merge`, `am`, `rebase` ; `-n` (seul ou dans un groupe de lettres courtes avant toute lettre à valeur `m`, `F`, `c`, `C`, `t`) : `commit` seul ;
  - `-c <clé>=…` global (via `FlagValues("-c")` avant la sous-commande) : clé sans casse `core.hookspath`, `include.path`, `includeif.*.path`, ou `alias.*` dont la valeur contient `--no-verify` ou commence par `commit` et contient ` -n` ;
  - `git config [--global|--local|--system|--add|--replace-all] <clé> <valeur>` : mêmes clés ; `--get`, `--get-all`, `-l`, `--list` passent ;
  - `Assignments()` d'une invocation `git` contenant `GIT_CONFIG_COUNT=`, `GIT_CONFIG_PARAMETERS=`, `SKIP=`, `HUSKY=`, `PRE_COMMIT_ALLOW_NO_CONFIG=` ;
  - invocation `prek` dont le premier opérande est `uninstall`.
  Raison : `"Bypassing git hooks is refused (<forme>): fix what the hook reports, or ask the user to run the command."`
- [ ] **Step 7:** `go test ./...` (dans `harness/`) → PASS.
- [ ] **Step 8:** brancher : `case "git-bypass-guard": return app.NewGitBypassGuard(parser)` ; ligne de table dans `main_test.go` ; entrée `claude/settings.json`.
- [ ] **Step 9:** `mise run test:go` et `mise run lint` → PASS ; commit `feat(git-bypass): …`.

### Task 2: `permissions.deny` (A2)

**Slug** `deny-secrets`, préfixe `PRM`, branche `feat/deny-secrets` (sur Task 1). **Criteria:** PRM-001. **Frontière** : fichier `claude/settings.json`.

**Files:**
- Modify: `claude/settings.json` — `permissions.deny`, dans cet ordre exact :
  `Read(~/.ssh/**)`, `Edit(~/.ssh/**)`, `Read(~/.aws/**)`, `Edit(~/.aws/**)`, `Read(~/.config/fnox/age.txt)`, `Edit(~/.config/fnox/age.txt)`, `Read(~/.config/fnox/bw_session)`, `Edit(~/.config/fnox/bw_session)`.
- Modify: `MISE.md` (ou la section de `README.md` qui décrit `claude/settings.json`) : deux lignes — ce que couvrent ces règles, et la limite Bash (`grep -r`, script qui ouvre le fichier), avec le lien https://code.claude.com/docs/en/permissions.md.

Pas de code Go : aucune décision. Pas de test unitaire (rien à muter) ; l'acceptation lit le fichier.

- [ ] **Step 1:** vérifier qu'aucune entrée de `permissions.allow` ne recouvre ces chemins : `jq -r '.permissions.allow[]' claude/settings.json | grep -E 'ssh|aws|fnox'` → vide.
- [ ] **Step 2:** écrire la clé `deny` ; `jq . claude/settings.json` → OK ; `mise run lint` → PASS.
- [ ] **Step 3:** doc ; commit `feat(deny-secrets): …`.

### Task 3: `config-guard` (A3)

**Slug** `config-guard`, préfixe `CFG`, branche `feat/config-guard` (sur Task 2). **Criteria:** CFG-001, CFG-002, CFG-003. **Frontière** : binaire `harness`, `claude/settings.json`.

**Files:**
- Create: `harness/internal/domain/qualityconfig.go` — la table
- Test: `harness/internal/domain/qualityconfig_test.go`
- Create: `harness/internal/app/configguard.go`
- Test: `harness/internal/app/configguard_test.go`
- Modify: `harness/cmd/harness/main.go` (`case "config-guard"`), `main_test.go` (une ligne)
- Modify: `claude/settings.json` (entrée PreToolUse `Edit|Write|NotebookEdit` → `~/.local/bin/harness hook config-guard`)

**Interfaces:**
- Produces (domain) : `func QualityConfig(path string) bool` — vrai si la base du chemin est dans `qualityNames`, correspond à `mise.*.toml` ou `.renovaterc*`, ou si le chemin contient un segment de dossier de `qualityDirs`.
  - `qualityNames` : `.golangci.yml`, `.golangci.yaml`, `.golangci.toml`, `ruff.toml`, `.ruff.toml`, `pyproject.toml`, `.pre-commit-config.yaml`, `mise.toml`, `.mise.toml`, `.gitlab-ci.yml`, `renovate.json`, `renovate.json5`, `.coveragerc`, `.gremlins.yaml`, `stack.toml`
  - `qualityDirs` : `mise-tasks/lint/`, `mise-tasks/test/`, `.github/workflows/`, `.gitlab/ci/` ; et toute base commençant par `mutation` sous `mise-tasks/`
- Produces (app) : `type ConfigGuard struct`, `func NewConfigGuard() *ConfigGuard`, `Evaluate(domain.Request) domain.Decision` → `Asked` si `req.EditsFile() && domain.QualityConfig(req.Path)`, sinon `Allowed()`.
  Raison : `"<path> is a quality configuration file (lint, tests, mutation, CI, Renovate): confirm the change was asked for."`

- [ ] **Step 1: tests** — `TestQualityConfigMatches` (une entrée par famille, en relatif, absolu et sous `.claude/worktrees/x/`) ; `TestConfigGuardMatchesByNameNotSubstring` (`mise.toml.bak`, `my-mise.toml`, `docs/mise.md`, `harness/go.mod`, `lint/x.go` → faux) ; `TestConfigGuardAsksOnlyForFileEdits` (`Bash` → Allow ; `Write` de `.github/workflows/ci.yml` → Ask, raison contient le chemin).
- [ ] **Step 2:** `go test ./internal/domain/ ./internal/app/ -run 'QualityConfig|ConfigGuard'` → FAIL.
- [ ] **Step 3:** implémenter (`path.Base`, `filepath.ToSlash`, `strings.Contains("/"+p, "/"+dir)`).
- [ ] **Step 4:** `go test ./...` → PASS ; brancher (`main.go`, `main_test.go`, `settings.json`).
- [ ] **Step 5:** `mise run test:go`, `mise run lint` → PASS ; commit `feat(config-guard): …`.

### Task 4: `harness lint claude` (B4)

**Slug** `lint-claude`, préfixe `LNT`, branche `feat/lint-claude` (sur Task 3). **Criteria:** LNT-001, LNT-002, LNT-003 ; **Critères modifiés (frontière seule)** : HAR-004, HOOK-002. **Frontière** : binaire `harness`, tâche `lint:harness`.

**Files:**
- Create: `harness/internal/app/lint/claude.go`, `harness/internal/app/lint/frontmatter.go`
- Test: `harness/internal/app/lint/claude_test.go`, `frontmatter_test.go`
- Create: `harness/cmd/harness/lint.go` (`runLint(args []string, stdout io.Writer) int` : `claude` et, en Task 5, `unicode`) ; Modify: `main.go` (dispatch `case "lint"`, ligne d'usage `harness lint <claude|unicode> [--root <dir>] [paths…]`, commentaire du package)
- Test: `harness/cmd/harness/lint_test.go`
- Modify: `mise-tasks/lint/harness` → `#MISE depends=["build:harness"]`, `#MISE dir="{{config_root}}"`, `.tdd/harness lint claude --root . "$@"`
- Delete: `.config/lint-harness` ; Modify: `mise-tasks/lint/shell` (retirer `'.config/lint-harness'`)
- Modify (frontière HAR-004, HOOK-002, par `acceptance-writer`) : `.config/tests/dotfiles.bats:45-55`, `claude/hooks/tests/hook-env.bats:37-53` — l'appel `"$REPO/.config/lint-harness" <racine>` devient le binaire `harness lint claude --root <racine>` ; assertions inchangées.

**Interfaces:**
- Produces (domain, `harness/internal/domain/lint.go` + test) : `type Problem struct { File string; Line, Col int; Text string }` et `func (p Problem) String(tool string) string` (format des Global Constraints ; `:<ligne>:<colonne>` seulement si `Line > 0`) — partagé avec Task 5.
- Produces : `func Claude(repo fs.FS, hooks []string) []domain.Problem` (le binaire passe `os.DirFS(root)` ; les tests `fstest.MapFS`) — `hooks` = noms connus de `harness hook`, fournis par `cmd` (une liste `hookNames` dans `main.go`, à côté de `policy()`, testée contre `policy()` : chaque nom donne une politique non nulle).
- Produces : `func frontmatter(content string) (map[string]string, bool)` — clés de premier niveau entre deux `---`.

Contrôles et textes exacts (spec B4) :
1. `skill without a [dotfiles] entry: <s>` (fichier `config.toml`) — entrée de clé `~/.claude/skills/<s>` dont `source` = `claude/skills/<s>`, lue par go-toml.
2. `[dotfiles] source does not exist: <source>` (fichier `config.toml`).
3. `test task without the git env unset: <chemin>` — ligne exacte `unset $(git rev-parse --local-env-vars)` dans chaque fichier de `mise-tasks/test/` et `mise-tasks/mutation/`.
4. `SKILL.md` : `no frontmatter`, `name "<n>" differs from directory "<d>"`, `empty description`.
5. agent : `no frontmatter`, `name "<n>" differs from file "<f>"`, `empty description`, `model "<m>" is not sonnet or haiku`.
6. `broken link: <cible>` — liens Markdown relatifs (ni `http`, ni `#`, ni `mailto:`), ancre retirée, résolus depuis le dossier du fichier.
7. `claude/settings.json` : `unknown hook: <nom>` pour toute commande `~/.local/bin/harness hook <nom>`.

- [ ] **Step 1: tests** — `TestFrontmatter` ; `TestClaudeCleanRepo` (dépôt minimal conforme → aucun `Problem`) ; `TestClaudeEachDefect` (une sous-test par contrôle 1–7, texte exact) ; `TestDotfilesEntryForms` (table inline et table complète acceptées) ; `TestHookNamesMatchPolicy` (`cmd`) ; `TestRunLintExitCodes` (`cmd` : 0 et vide / 1 et lignes / 2 et usage sur sous-commande inconnue).
- [ ] **Step 2:** `go test ./...` → FAIL.
- [ ] **Step 3:** implémenter ; `go test ./...` → PASS.
- [ ] **Step 4:** tâche, suppression du script, `lint:shell` ; `mise run lint:harness` sur ce dépôt → 0 ; corriger ce qu'il trouve dans `claude/` s'il trouve (commit séparé `fix(lint-claude): …`, listé dans la MR).
- [ ] **Step 5:** `mise run test`, `mise run lint` → PASS ; commit `feat(lint-claude): …`.

### Task 5: `harness lint unicode` (B5)

**Slug** `lint-unicode`, préfixe `UNI`, branche `feat/lint-unicode` (sur Task 4). **Criteria:** UNI-001, UNI-002, UNI-003. **Frontière** : binaire `harness`, tâche `lint:unicode`, prek.

**Files:**
- Create: `harness/internal/app/lint/unicode.go` ; Test: `unicode_test.go`
- Modify: `harness/cmd/harness/lint.go` (`unicode`), `lint_test.go`
- Create: `mise-tasks/lint/unicode` (`#MISE description="Refuse invisible Unicode characters in claude/ and docs/"`, `depends=["build:harness"]`, `dir="{{config_root}}"`, `.tdd/harness lint unicode --root . "$@"`)
- Modify: `.pre-commit-config.yaml` — hook local `lint-unicode`, `entry: mise run lint:unicode`, `files: ^(claude|docs)/`, à côté de `lint-typos`

**Interfaces:**
- Consumes : `domain.Problem` (Task 4).
- Produces : `func Unicode(repo fs.FS, paths []string) []domain.Problem` — `paths` vides : parcours (`fs.WalkDir`) de `claude` et `docs` sans `.git` ; sinon ces fichiers seuls. Fichier binaire (octet nul dans les 8 premiers Ko) ignoré.
- Produces : `func forbidden(prev, r rune, offset int) (name string, bad bool)`. Interdits : U+200B–U+200F (U+200D permis si `prev` ∈ U+2600–U+27BF ∪ U+1F000–U+1FAFF), U+202A–U+202E, U+2060–U+2064, U+2066–U+2069, U+FEFF si `offset > 0`, U+E0000–U+E007F. Texte : `U+%04X <nom>` avec noms courts `ZERO WIDTH SPACE`, `ZWNJ`, `ZWJ`, `LRM`, `RLM`, `BIDI EMBEDDING/OVERRIDE`, `WORD JOINER/INVISIBLE`, `BIDI ISOLATE`, `BOM`, `TAG`.

- [ ] **Step 1: tests** — `TestForbiddenTable` (chaque plage, bornes incluses et voisins exclus) ; `TestZWJAfterPictograph` ; `TestUnicodeColumnsAreRunes` (ligne `é` + U+200B + `x` + U+202E → deux `Problem`, colonnes 2 et 4) ; `TestUnicodeSkipsBinaryAndGit` ; `TestUnicodeExplicitPaths`.
- [ ] **Step 2:** `go test ./internal/app/lint/` → FAIL.
- [ ] **Step 3:** implémenter ; `go test ./...` → PASS.
- [ ] **Step 4:** tâche + prek ; `mise run lint:unicode` sur ce dépôt → 0 (sinon corriger les fichiers, commit séparé).
- [ ] **Step 5:** `mise run test`, `mise run lint` → PASS ; commit `feat(lint-unicode): …`.
