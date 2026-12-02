# `harness cleanup` Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: execute with `stacked-tdd-mr` (wrapper over superpowers:subagent-driven-development). One task = one branch = one PR, stacked. No acceptance test code in this plan: the `acceptance-writer` writes it from the criteria. Steps use checkbox (`- [ ]`) syntax.

**Goal:** `harness cleanup` deletes the worktree, local branch and remote branch of every merged PR/MR whose code reached the default branch; `harness merge-stack` does the same for its stack after `PASS`.

**Architecture:** A use case `Cleanup` in `harness/internal/app/cleanup.go`, beside `MergeStack`, with its own small ports (`Forge` subset, a `Workspace` port for worktrees and branches). The `git`, `github` and `gitlab` adapters gain the methods; `main.go` wires a `cleanup` subcommand and gives `MergeStack` the use case to call after `PASS`.

**Tech Stack:** Go (harness), bats (acceptance, `claude/hooks/tests/`), fake `gh`/`glab` (`claude/hooks/tests/fake-forge/`).

**Spec:** `docs/superpowers/specs/2026-12-02-harness-cleanup-design.md` (criteria CLN-001 to CLN-011).

## Global Constraints

- Remote: `origin`. `git fetch` first; a failed fetch is `FAIL` and nothing is deleted.
- Never `git worktree remove --force`; never delete a remote branch whose tip is not the merged head.
- "Merged" comes from the forge state, never from git ancestry (squash merges).
- "Landed": base is the default branch, or the base's own PR/MR (highest number) was merged **after** this one, recursively (merge dates from the forge: `mergedAt` for `gh`, `merged_at` for `glab`).
- Several PR/MR for one branch: highest number; not merged → branch ignored, no line.
- Order per branch: worktree, local branch, remote branch; a failed step stops that branch, the others go on, the run ends `FAIL`.
- Output: one line per action or refusal (`REMOVED worktree|branch|remote …`, `KEPT …`, `NOT LANDED #n: merged into <base>, not in <default>`), last line `PASS` (exit 0) or `FAIL` (exit 1). `KEPT` alone is `PASS`.
- `merge-stack`: cleanup only after its `PASS`; a failed cleanup turns the last line into `FAIL stack merged, cleanup incomplete`.
- Commits in French, conventional; author `arnaud.hatzenbuhler@gmail.com`.

## Review Focus

- A branch name reused after a merged PR (new PR open on the same name): the highest number is open → branch untouched (unit test in Task 1 on the PR choice).
- The main worktree's own branch is merged → `KEPT … checked out in the main worktree`, never removed (unit test, Task 2).
- Worktree path with a space or outside `.claude/worktrees/` (git allows any path): removal uses the path git lists (unit test on the `git worktree list --porcelain` parser, Task 1).
- Forge returns no merge date for a merged PR/MR whose base is not the default branch → `NOT LANDED`, never "landed" (unit test, Task 2).
- `git fetch` fails (offline) → `FAIL`, nothing removed (unit test, Task 1).

---

### Task 1: `harness cleanup` on GitHub — a merged PR is cleaned up, the rest is left alone

**Criteria:** CLN-001, CLN-002, CLN-008. **Boundary:** `harness` binary, real git repos with a bare `origin`, fake `gh`. **Test file:** `claude/hooks/tests/cleanup.bats`. **Mise task:** `test:hooks` (Go unit tests: `test:go`).

**Files:**
- Create: `harness/internal/app/cleanup.go`, `harness/internal/app/cleanup_test.go`
- Modify: `harness/internal/domain/stack.go` (`PullRequest.MergedAt time.Time`)
- Modify: `harness/internal/adapters/git/clone.go` (+ test): worktrees, branches, deletions
- Modify: `harness/internal/adapters/github/forge.go` (+ test): `mergedAt` in `prFields`; `WasHead` returns the highest number
- Modify: `harness/cmd/harness/main.go`: `cleanup` subcommand, `usage` line `harness cleanup`
- Modify: `claude/hooks/tests/fake-forge/gh`: `mergedAt` on merged PRs, `pr list --state all`, `api -X DELETE` not needed (remote deletion is `git push origin --delete`)

**Interfaces:**
- Produces, in `app`:
  - `type Worktree struct { Path, Branch string; Main, Dirty bool }`
  - `type Workspace interface { Fetch() error; Worktrees() ([]Worktree, error); Branches() ([]string, error); Tip(branch string) (string, error); Remote(branch string) (string, bool, error); RemoveWorktree(path string) error; DeleteBranch(branch string) error; DeleteRemote(branch string) error }` (≤ 8 methods)
  - `type CleanupForge interface { WasHead(branch string) (domain.PullRequest, bool, error); Default() (string, error) }`
  - `func NewCleanup(forge CleanupForge, ws Workspace, cwd string, out io.Writer) *Cleanup`
  - `func (c *Cleanup) Run(branches []string) bool` — `nil` means every local branch; returns true for `PASS`.
- `git.Clone` implements `Workspace`; `github.Forge` and `gitlab.Forge` implement `CleanupForge`.

- [ ] **Step 1:** dispatch the `acceptance-writer` on CLN-001, CLN-002, CLN-008 → `test(cleanup): acceptance`; run `mise run test:hooks -- claude/hooks/tests/cleanup.bats`, expected: red (no `cleanup` subcommand).
- [ ] **Step 2:** unit tests in `cleanup_test.go` with in-memory fakes of both ports: merged + landed + clean → three removals in order then `PASS`; open PR → no line; no PR → no line; highest-number PR open over an older merged one → no line; `Fetch` error → `FAIL`, no removal.
- [ ] **Step 3:** unit tests in `clone_test.go` on a temp repo: `Worktrees()` parses `git worktree list --porcelain` (main flagged, a path with a space, `Dirty` from `git -C <path> status --porcelain`); `Remote` returns `false` for an absent branch.
- [ ] **Step 4:** implement; `RemoveWorktree` runs `git worktree remove <path>` (no `--force`), `DeleteBranch` `git branch -D`, `DeleteRemote` `git push origin --delete`.
- [ ] **Step 5:** `mise run test:go` and `mise run test:hooks` green; `MUTATION_BASE=origin/main mise run check` green.
- [ ] **Step 6:** commit `feat(cleanup): harness cleanup range les PR fusionnées sur GitHub`.

### Task 2: `harness cleanup` refuses what would lose code

**Criteria:** CLN-003, CLN-004, CLN-005, CLN-006, CLN-007. **Boundary:** as Task 1. **Test file:** `claude/hooks/tests/cleanup-garde.bats`. **Mise task:** `test:hooks`.

**Files:**
- Modify: `harness/internal/app/cleanup.go`, `cleanup_test.go`

**Interfaces:**
- Consumes: Task 1 `Cleanup`, `Workspace`, `CleanupForge`, `PullRequest.MergedAt`.
- Produces: `func landed(pr domain.PullRequest, def string, forge CleanupForge) (bool, error)` (private, in `cleanup.go`).

- [ ] **Step 1:** `acceptance-writer` on CLN-003 to CLN-007 → `test(cleanup-garde): acceptance`; red.
- [ ] **Step 2:** unit tests: base = default → landed; base's PR merged after → landed (two levels); base's PR merged before → `NOT LANDED` and `FAIL`; base without merged PR or zero `MergedAt` → `NOT LANDED`; local tip ≠ head → `KEPT`, nothing removed; dirty → `KEPT`, `PASS`; worktree containing `cwd` → `KEPT`; main worktree's branch merged → `KEPT … checked out in the main worktree`; remote tip ≠ head → local removed, `KEPT remote`; `RemoveWorktree` error → branch stops, next branch processed, `FAIL`.
- [ ] **Step 3:** implement the checks in the spec's order.
- [ ] **Step 4:** `mise run test:go`, `mise run test:hooks`, `MUTATION_BASE=feat/cleanup mise run check` green.
- [ ] **Step 5:** commit `feat(cleanup-garde): cleanup garde ce qui perdrait du code`.

### Task 3: `harness cleanup` on GitLab

**Criteria:** CLN-011. **Boundary:** `harness` binary, real git repo, fake `glab`. **Test file:** `claude/hooks/tests/cleanup-gitlab.bats`. **Mise task:** `test:hooks`.

**Files:**
- Modify: `harness/internal/adapters/gitlab/forge.go` (+ test): `merged_at` → `MergedAt`; `WasHead` highest `iid`; `Default()`
- Modify: `claude/hooks/tests/fake-forge/glab`: `merged_at` on merged MRs

**Interfaces:** Consumes Task 1 `CleanupForge`.

- [ ] **Step 1:** `acceptance-writer` on CLN-011 → `test(cleanup-gitlab): acceptance`; red.
- [ ] **Step 2:** adapter unit tests: `merged_at` parsed; highest `iid` returned.
- [ ] **Step 3:** implement; `mise run test:go`, `mise run test:hooks`, `MUTATION_BASE=feat/cleanup-garde mise run check` green.
- [ ] **Step 4:** commit `feat(cleanup-gitlab): cleanup sur GitLab`.

### Task 4: `merge-stack` cleans up its stack after `PASS`

**Criteria:** CLN-009, CLN-010. **Boundary:** `harness` binary, real git repo, fake `gh`. **Test file:** `claude/hooks/tests/merge-stack-cleanup.bats`. **Mise task:** `test:hooks`.

**Files:**
- Modify: `harness/internal/app/mergestack.go` (+ test): after `PASS`, call `Cleanup.Run(<head branches of the merged stack>)`; failure → last line `FAIL stack merged, cleanup incomplete`
- Modify: `harness/cmd/harness/main.go`: build `Cleanup` and pass it to `NewMergeStack`
- Modify: `claude/skills/stacked-tdd-mr/SKILL.md` ("Merging a stack": cleanup follows `PASS`; run `merge-stack` from the main worktree), `claude/skills/forge-gh/SKILL.md` and `claude/skills/forge-glab/SKILL.md` (`harness cleanup` after a merge made outside the harness)

**Interfaces:**
- Consumes: `Cleanup.Run(branches []string) bool`.
- Produces: `NewMergeStack(forge Forge, history History, validator Validator, cleanup *Cleanup, out io.Writer)`; `Cleanup` behind a one-method port `Cleaner interface { Run(branches []string) bool }` declared in `mergestack.go`.

- [ ] **Step 1:** `acceptance-writer` on CLN-009, CLN-010 → `test(merge-stack-cleanup): acceptance`; red.
- [ ] **Step 2:** unit tests in `mergestack_test.go`: `PASS` → cleaner called with the stack's head branches; any `FAIL` → cleaner not called; cleaner false → last line `FAIL stack merged, cleanup incomplete`.
- [ ] **Step 3:** implement; update the three skills.
- [ ] **Step 4:** `mise run test:go`, `mise run test:hooks`, `MUTATION_BASE=feat/cleanup-gitlab mise run check` green.
- [ ] **Step 5:** commit `feat(merge-stack-cleanup): merge-stack range sa pile après PASS`.
