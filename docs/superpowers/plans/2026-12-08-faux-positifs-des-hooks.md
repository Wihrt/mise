# Faux positifs des hooks de commit — plan d'implémentation

> **For agentic workers:** REQUIRED SUB-SKILL: Use stacked-tdd-mr (wrapper over superpowers:subagent-driven-development) to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `require-worktree` juge un commit dans le dossier où il s'exécute (`cd`, `pushd`, `-C`), et `tooling-guard` audite l'index plutôt que le worktree.

**Architecture:** le calcul « commits d'un appel Bash avec leur dossier » quitte `toolingguard.go` pour `hooks.go`, et les deux politiques l'utilisent. `ToolingGuard` reçoit un nouveau port `IndexSnapshot`, implémenté dans `internal/adapters/git` : il exporte l'index dans un dossier temporaire, l'audit tourne sur ce dossier, puis le dossier est supprimé.

**Tech Stack:** Go (module `harness/`), git, mise.

**Spec:** `docs/superpowers/specs/2026-12-08-faux-positifs-des-hooks-design.md`

## Global Constraints

- Les messages de hook restent en anglais, comme les hooks existants : refus `domain.Denied`, sinon `domain.Allowed()`.
- Le refus du tooling-guard cite toujours la racine du **vrai** dépôt (`harness local tooling --repo <racine>`), jamais le dossier temporaire.
- Un instantané qui ne peut pas être fait compte comme un audit échoué, avec `ERROR: <cause>` comme seule ligne MISSING. C'est le comportement actuel de `ToolingGuard.audit`.
- Le hook ne modifie jamais la liste de confiance mise du poste (pas de `mise trust`, pas de `MISE_YES`). Le dossier temporaire n'est tenu pour digne de confiance par mise que si le vrai dépôt l'est déjà.
- Les tests d'acceptation se trouvent dans `harness/acceptance/` (binaire `harness`, entrée JSON de hook, helpers de `tooling_guard_test.go`). Ils sont écrits par `acceptance-writer` à partir des critères, jamais dans ce plan.

## Review Focus

1. `(cd <worktree>) && git commit` : le `cd` se termine avec le sous-shell, donc le commit est jugé dans le dossier de l'appel. → Task 1, `TestRequireWorktreeFollowsCd`, cas « subshell ».
2. `cd <worktree> && git -C <clone> commit` : le `-C` l'emporte sur le `cd`, et le commit est refusé. → Task 1, même test, cas « -C after cd ».
3. `cd "$W" && git commit` : une cible calculée n'est pas suivie, et le dossier de l'appel est jugé (règle actuelle de `cdTarget`). → Task 1, même test, cas « computed cd ».
4. Un fichier non suivi **et** un `MISE.md` rendu périmé par lui (le cas iam-core) ne bloquent pas le commit. → couvert par HFP-003 (acceptance) ; unitaire en Task 2, `TestToolingGuardAuditsTheSnapshot`.
5. Le dossier temporaire est supprimé, refus compris. → Task 2, `TestToolingGuardReleasesTheSnapshot`.

---

### Task 1: dossier effectif d'un commit pour `require-worktree`

**Slug** `commit-dir`, préfixe `HFP`, branche `fix/hook-false-positives`, qui porte déjà le commit de spec et le plan. **Criteria:** HFP-001, HFP-002. **Frontière** : `harness hook require-worktree`.

**Files:**
- Modify: `harness/internal/app/hooks.go` : ajout de `commit`, `commitsOf`, `currentDir`, `cdTarget`, déplacés depuis `toolingguard.go`.
- Modify: `harness/internal/app/toolingguard.go:64-118` : suppression des définitions déplacées ; `Evaluate` appelle `commitsOf(g.parser, req)`.
- Modify: `harness/internal/app/worktree.go:40-49` : la boucle porte sur `commitsOf(p.parser, req)` et utilise `c.dir`.
- Test: `harness/internal/app/policies_test.go` (à côté de `TestRequireWorktree`).

**Interfaces:**
- Produces (app, non exporté) : `type commit struct { inv domain.Invocation; dir string }` et `func commitsOf(parser CommandParser, req domain.Request) []commit`. Comportement identique à l'actuel `(*ToolingGuard).commits` : liste vide hors Bash ; `cd`/`pushd` suivis par scope ; `-C` appliqué ensuite via `gitDir`.

- [ ] **Step 1 : écrire le test qui échoue.** `TestRequireWorktreeFollowsCd`, tableau de cas, avec les fakes de `TestRequireWorktree` (clone `/repo`, worktree `/repo/.claude/worktrees/w`) :
  - « cd to worktree », cwd `/repo`, `cd /repo/.claude/worktrees/w && git commit -m x` → Allow ;
  - « cd to clone », cwd `/repo/.claude/worktrees/w`, `cd /repo && git commit -m x` → Deny, la raison contient `/repo` ;
  - « subshell », cwd `/repo`, `(cd /repo/.claude/worktrees/w) && git commit -m x` → Deny ;
  - « -C after cd », cwd `/repo/.claude/worktrees/w`, `cd /repo/.claude/worktrees/w && git -C /repo commit -m x` → Deny ;
  - « computed cd », cwd `/repo`, `cd "$W" && git commit -m x` → Deny.
- [ ] **Step 2 :** `go test ./internal/app/ -run TestRequireWorktreeFollowsCd` → FAIL sur « cd to worktree ».
- [ ] **Step 3 : déplacer `commits`/`currentDir`/`cdTarget` dans `hooks.go` sous la forme `commitsOf(parser, req)`, puis brancher les deux politiques dessus.** Aucun changement de logique.
- [ ] **Step 4 :** `go test ./internal/app/...` → PASS. Les tests existants du tooling-guard, scopes `cd` compris (`toolingguard_test.go:266-267`), passent sans modification.
- [ ] **Step 5 : commit** `fix(commit-dir): require-worktree suit le cd qui précède le commit`.

---

### Task 2: `tooling-guard` audite l'index

**Slug** `index-audit`, préfixe `HFP`, branche `fix/tooling-guard-index`, sur la branche de Task 1. **Criteria:** HFP-003, HFP-004. **Frontière** : `harness hook tooling-guard`.

**Files:**
- Modify: `harness/internal/app/toolingguard.go` : nouveau port, constructeur, `audit`.
- Create: `harness/internal/adapters/git/snapshot.go`.
- Test: `harness/internal/adapters/git/snapshot_test.go` (vrai dépôt git dans `t.TempDir()`, comme `repo_test.go`).
- Modify: `harness/internal/app/toolingguard_test.go` : fake `IndexSnapshot`, nouveaux tests.
- Modify: `harness/cmd/harness/main.go:69` : branchement.

**Interfaces:**
- Consumes : `commitsOf` (Task 1).
- Produces (app) : `type IndexSnapshot interface { Snapshot(repo string) (dir string, release func(), err error) }` ; `func NewToolingGuard(parser CommandParser, repos Toplevel, index IndexSnapshot, auditor Auditor) *ToolingGuard`.
- Produces (adapters/git) : `type IndexSnapshot struct`, `func NewIndexSnapshot() *IndexSnapshot`, `func (s *IndexSnapshot) Snapshot(repo string) (string, func(), error)`.

- [ ] **Step 1 : tests de l'application qui échouent** (`toolingguard_test.go`) :
  - `TestToolingGuardAuditsTheSnapshot` : le fake snapshot rend `/snap` pour `/repo`, et le fake auditor échoue pour `/repo` mais passe pour `/snap`. Un commit `feat: x` dans `/repo` → Allow, et l'auditor a reçu `/snap`.
  - `TestToolingGuardCitesTheRealRepo` : l'auditor échoue pour `/snap` avec `MISSING x`. Le refus contient `--repo /repo` et ne contient pas `/snap`.
  - `TestToolingGuardSnapshotErrorFails` : le snapshot rend une erreur `boom`. → Deny, et la raison contient `ERROR: boom`.
  - `TestToolingGuardReleasesTheSnapshot` : `release` est appelé une fois, qu'il y ait refus ou accord.
  - `TestToolingGuardSnapshotsOncePerRepo` : deux `git commit` du même dépôt dans un appel → un seul `Snapshot`.
- [ ] **Step 2 :** `go test ./internal/app/ -run TestToolingGuard` → FAIL (compilation : constructeur à 4 arguments).
- [ ] **Step 3 : implémenter dans `ToolingGuard.audit(root)`.** Appeler `Snapshot(root)`, auditer `dir`, appeler `release`. Une erreur de snapshot donne `audit{missing: []string{"ERROR: " + err.Error()}}`. `judge` continue de recevoir `root`.
- [ ] **Step 4 : tests de l'adaptateur qui échouent** (`snapshot_test.go`) :
  - `TestIndexSnapshotHoldsTheIndex` : dans un dépôt avec `a` commité, `b` indexé non commité et `c` non suivi, le dossier rendu contient `a` et `b`, pas `c`.
  - `TestIndexSnapshotIsAGitTreeOfItsFiles` : `git ls-files` lancé dans le dossier rendu liste exactement `a` et `b`.
  - `TestIndexSnapshotReleaseRemovesIt` : après `release()`, le dossier n'existe plus.
  - `TestIndexSnapshotOutsideARepoFails` : un dossier qui n'est pas un dépôt → erreur.
- [ ] **Step 5 :** `go test ./internal/adapters/git/ -run TestIndexSnapshot` → FAIL.
- [ ] **Step 6 : implémenter `Snapshot`.** Créer un dossier avec `os.MkdirTemp("", "harness-index-")`, y exporter l'index par `git -C <repo> checkout-index -a --prefix=<tmp>/`, puis faire de ce dossier un dépôt dont l'index liste ces fichiers (`git init -q`, `git add -A`). Confiance mise : le dossier temporaire n'est tenu pour digne de confiance que si le vrai dépôt l'est déjà (Global Constraints). Le moyen est laissé au constructeur, par exemple `MISE_TRUSTED_CONFIG_PATHS` posé pour l'audit seulement après une lecture de confiance réussie sur le vrai dépôt. `harness/acceptance/tooling_trust_test.go` doit rester vert. `release` fait un `os.RemoveAll`.
- [ ] **Step 7 :** brancher `git.NewIndexSnapshot()` dans `cmd/harness/main.go:69`.
- [ ] **Step 8 :** `go test ./...` dans `harness/` → PASS, `acceptance/tooling_trust_test.go` et `acceptance/tooling_guard_test.go` compris.
- [ ] **Step 9 : commit** `fix(index-audit): tooling-guard juge l'index, pas le worktree`.
