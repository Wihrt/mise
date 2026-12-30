# `harness` par l'API REST de GitHub Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: execute with `stacked-tdd-mr` (wrapper over superpowers:subagent-driven-development). One task = one branch = one PR, stacked. No acceptance test code in this plan: the `acceptance-writer` writes it from the criteria. Steps use checkbox (`- [ ]`) syntax.

**Goal:** `harness merge-stack` and `harness cleanup` work on GitHub with REST calls only, so that they run in a Claude Code cloud session.

**Architecture:** Only the GitHub adapter changes, behind the existing `Forge` port. It keeps running the `gh` CLI, always as `gh api <REST path>`. The core (`mergestack.go`, `cleanup.go`) and the GitLab adapter are not touched.

**Tech Stack:** Go (`harness/`), `gh api`, bats (`claude/hooks/tests/`), the fake `gh` (`claude/hooks/tests/fake-forge/gh`).

**Spec:** `docs/superpowers/specs/2026-12-28-harness-github-rest-design.md` (criteria RST-001 to RST-010).

## Global Constraints

- The only `gh` subcommand is `api`, never `api graphql`. No fallback to `gh pr` or `gh repo`.
- Paths start with `repos/{owner}/{repo}`; `gh` fills the placeholders. A `head` filter is always `{owner}:<branch>`, the branch percent-encoded.
- Lists: `per_page=100&page=N`, page after page until one is short. Never `--paginate`.
- A pull request whose head repository is not its base repository is dropped from the lookups by head branch (a deleted head repository is `null`: dropped too). `ByBase` keeps it: `cleanup` retargets it before it deletes the base branch.
- `domain.PullRequest.State` stays `open`, `closed` or `merged`: REST says `closed` for both, `merged_at` decides.
- Passing conclusions: `success`, `skipped`, `neutral`. Commit statuses count: `failure` and `error` fail, `pending` waits, `total_count: 0` is ignored.
- A pull request whose `mergeable_state` is `blocked` or `behind` is never merged: GitHub would accept it from an administrator.
- Merge: `PUT …/pulls/<n>/merge` with `merge_method=merge` and `sha=<checked sha>`.
- Output lines and exit codes of both commands do not change, except the new refusal of RST-006 and the stricter verdict of RST-004 (a cancelled check without a later run, a failure followed by a separate green run).
- `mergestack.go`, `cleanup.go`, `nevermerge.go` and `internal/adapters/gitlab/` have no diff.
- Existing bats scenarios keep their assertions; their fixtures (`prs.json`, `main-checks`) keep their format, the fake `gh` translates them to REST answers.
- Commits in French, conventional.

## Review Focus

- More than 30 check runs on a commit (GitHub's default page): a red one on a later page still blocks (unit test, Task 1).
- `mergeable: null` right after a retarget: wait, neither merge nor stop (unit test, Task 1).
- A branch name with `/`, `#` or `+`: the `head` filter finds that branch only (unit test, Task 1).
- GitHub ignores a malformed `head` filter and answers every pull request: one whose head is another branch is never returned (unit test, Task 1).
- Two apps with a check of the same name, one cancelled, the other green and later: the cancelled one still blocks (unit test, Task 2).

---

### Task 1: every GitHub call goes through REST

**Criteria:** RST-001, RST-002, RST-005, RST-006, RST-007, RST-008 (added after the review of the task). **Boundary:** `harness` binary, real git repositories with a bare `origin`, fake `gh`. **Test file:** `claude/hooks/tests/harness-github-rest.bats`. **Mise task:** `test:hooks` (Go unit tests: `test:go`). **Branch:** `claude/festive-ritchie-9cc37a-3-rest-appels`, from the plan branch.

**Files:**
- Create: `claude/hooks/tests/harness-github-rest.bats` (acceptance-writer)
- Modify: `claude/hooks/tests/fake-forge/gh` (acceptance-writer, in the acceptance commit)
- Modify: `harness/internal/adapters/github/forge.go`, `forge_test.go`
- Modify: `TESTS.md`

**Interfaces:**
- Consumes: the port `app.Forge` and `domain.Timing`, unchanged.
- Produces, in package `github`, for Task 2:
  - `type checkRun struct { Name, Status, Conclusion string; StartedAt time.Time; App struct{ Slug string } }`, decoded from `name`, `status`, `conclusion`, `started_at`, `app.slug`
  - `func (f *Forge) checkRuns(sha string) ([]checkRun, error)`: every page
  - `func (f *Forge) waitChecks(sha string, grace time.Duration) (domain.Checks, error)`: `Checks` passes a grace of 0, `CommitChecks` passes `Timing.Grace`
  - `func conclude(runs []checkRun) (verdict domain.Checks, done bool)`

- [ ] **Step 1: acceptance.** Dispatch the `acceptance-writer` on the five criteria. The fake `gh` answers only `gh api` on REST paths; any other command prints `GitHub GraphQL is not available from Claude Code sessions` on stderr and exits 1. Commit `test(rest-appels): acceptance`, with `Criteres: RST-001, RST-002, RST-005, RST-006, RST-007`. Run `mise run test:hooks`: the new file is red, and so are the existing GitHub scenarios of `merge-stack` and `cleanup`; the GitLab ones stay green.
- [ ] **Step 2: unit tests of the reads** in `forge_test.go`: `Get` by number, by URL and by branch; the URL of another repository is an error containing `not a pull request of this clone`; a merged request has `State == "merged"`, `Open == false` and its `MergedAt`; `WasHead` keeps the highest number and drops forks; the two `head` cases of Review Focus; a list of 101 requests is read whole.
- [ ] **Step 3: unit tests of the checks**: a red run on page 2 gives `ChecksFail`; an `in_progress` run is read again until it ends; no run and no grace gives `ChecksNone`; a run still going at `Timing.Timeout` is an error.
- [ ] **Step 4: unit tests of the writes**: `Retarget` sends `PATCH` with `base`; `Merge` waits while `mergeable` is `null`, returns `conflicts with its base` when it is `false`, and sends `sha` and `merge_method=merge`; the error of a refused merge carries GitHub's message.
- [ ] **Step 5: implement** in `forge.go`. For a URL, read the number from its `/pull/<n>` part, then compare the `html_url` received with the URL given, ignoring case and anything after the number.
- [ ] **Step 6: prove.** `mise run test:go`, `mise run test:hooks`, then `CHECK_BASE=origin/<branch below> harness check run`. Expected: `PASS`. `grep -nE '"(pr|repo)"' harness/internal/adapters/github/forge.go` prints nothing.
- [ ] **Step 7: commit** `feat(rest-appels): harness appelle GitHub par REST seulement`.

### Task 2: a replaced cancelled check no longer blocks, a commit status does

**Criteria:** RST-003, RST-004. **Boundary:** as Task 1. **Test file:** `claude/hooks/tests/harness-github-controles.bats`. **Mise task:** `test:hooks`. **Branch:** `claude/festive-ritchie-9cc37a-4-rest-controles`, from Task 1.

**Files:**
- Create: `claude/hooks/tests/harness-github-controles.bats` (acceptance-writer)
- Modify: `claude/hooks/tests/fake-forge/gh` (acceptance-writer): several check runs per request, and commit statuses
- Modify: `harness/internal/adapters/github/forge.go`, `forge_test.go`
- Modify: `TESTS.md`

**Interfaces:**
- Consumes: `checkRun`, `checkRuns`, `waitChecks` and `conclude` of Task 1.
- Produces:
  - `func current(runs []checkRun) []checkRun`: drops a `cancelled` run when a run of the same `Name` and `App.Slug` started later, and nothing else
  - `func (f *Forge) statuses(sha string) (state string, total int, err error)`, from `GET …/commits/<sha>/status`

- [ ] **Step 1: acceptance.** Dispatch the `acceptance-writer` on RST-003 and RST-004. Commit `test(rest-controles): acceptance`, with `Criteres: RST-003, RST-004`. Expected red: both.
- [ ] **Step 2: unit tests of `current`**: cancelled then later success → the success alone; cancelled alone → kept; cancelled later than the success → both kept; failure then later success → both kept; same name under two apps → both kept.
- [ ] **Step 3: unit tests of the statuses**: `failure` and `error` give `ChecksFail`; `pending` with a total of 1 is read again; `pending` with a total of 0 is ignored; a `success` status alone, with no check run, gives `ChecksPass`.
- [ ] **Step 4: implement**: `waitChecks` applies `current` before `conclude`, and combines the verdict with the commit status.
- [ ] **Step 5: prove.** As in Task 1, against the branch of Task 1. Expected: `PASS`.
- [ ] **Step 6: a read-only trial on real data**, by the orchestrator, in a clone of `Wihrt/software-factory`: `harness merge-stack --dry-run https://github.com/Wihrt/software-factory/pull/20` with the binary built from this branch. Expected while the stack is open: last line `PASS nothing merged (dry run)`, with #11 and #12 in the stack. If the stack has been merged since: `ALREADY MERGED #20`.
- [ ] **Step 7: commit** `feat(rest-controles): un contrôle annulé puis rejoué ne bloque plus la pile`.

### Task 3: a check that did not succeed still blocks (characterization)

**Criteria:** RST-009. **Boundary, test file, mise task:** as Task 2. **Branch:** `claude/festive-ritchie-9cc37a-5-rest-garde`, from Task 2. No production code: the tests are green before Task 2 and after it, so the gate wants them in a branch without a `feat` commit.

- [ ] **Step 1: characterization.** Dispatch the `acceptance-writer`. Commit `test(rest-garde): acceptance`, with `Criteres: RST-009` and `Caracterisation: RST-009`. Expected: green here, and on the binary of Task 1.
- [ ] **Step 2: prove.** `mise run check full` against the branch of Task 2. Expected: `CHARACTERIZATION RST-009`, `PASS`.

### Task 4: a check of another event does not replace a cancelled one

**Criteria:** RST-010. **Boundary, test file, mise task:** as Task 2. **Branch:** `claude/festive-ritchie-9cc37a-6-rest-evenement`, from Task 3.

**Files:**
- Modify: `claude/hooks/tests/harness-github-controles.bats`, `claude/hooks/tests/fake-forge/gh` (acceptance-writer), `TESTS.md`
- Modify: `harness/internal/adapters/github/checks.go`, `checks_test.go`

**Interfaces:**
- Consumes: `checkRun`, `checkRuns`, `current`, `list` of Tasks 1 and 2.
- Produces:
  - `checkRun` gains the id of its check suite (`check_suite.id`) and an event, empty when no workflow run has that suite
  - `func (f *Forge) events(sha string) (map[int64]string, error)`: the event of each `check_suite_id`, from every page of `GET …/actions/runs?head_sha=<sha>` (`.workflow_runs`); `sha` is the full one, a short one matches nothing
  - `current` also asks for the same event

- [ ] **Step 1: acceptance.** Dispatch the `acceptance-writer`. Commit `test(rest-evenement): acceptance`, with `Criteres: RST-010`. Expected red: the stack is merged.
- [ ] **Step 2: unit tests**: cancelled `pull_request` then green `workflow_dispatch` → fails; cancelled then green, both `pull_request` → passes; cancelled then green of an app without workflow run → passes; no cancelled run → `actions/runs` is not read; a read error of `actions/runs` is an error, never a pass.
- [ ] **Step 3: implement.** `actions/runs` is read only when a check run is `cancelled`.
- [ ] **Step 4: prove.** `mise run check full` against the branch of Task 3. Expected: `RED RST-010`, `PASS`. Read-only trial by the orchestrator on commit `2cef167` of software-factory: still a pass.
- [ ] **Step 5: commit** `feat(rest-evenement): un contrôle partiel ne remplace plus un contrôle annulé`.

## After the merge, not in this plan

- Publish a version of `harness` and install it in the cloud sessions.
- The first real merge from a cloud session tells whether REST merges and branch deletions are allowed there.
