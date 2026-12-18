---
name: repo-init
description: Use at the start of any work in a repository that has no stack.toml, when the repository changes nature (a new package shipped, a new exposure), or when `harness local tooling` or the tooling-guard hook says the repository is not tooled - writes stack.toml and lists what the audit still asks for.
---

A repository declares what it is in `stack.toml`; `harness local tooling` computes what it must be equipped with from that declaration and checks it. This skill explores the repository, writes the declaration, and hands the list of what is missing to `repo-tooling`. It does not lay the baseline itself. Design: `claude/docs/specs/2026-12-01-outillage-impose-design.md` (ADR 0005).

## When
- No `stack.toml` at the root of the working folder: the audit prints `MISSING stack.toml: lancer repo-init`. Run this skill before anything else. The tooling-guard hook does not refuse commits in a repository without `stack.toml`: it advises using this skill.
- The repository changed nature: a Dockerfile or a chart is now shipped, a language was added, a service now listens (API, UI) or runs a worker. Update the declaration in the same merge request.
- The session start or a refused commit shows `tooling: FAIL` (see "What the harness does with the result").

## Explore, then write `stack.toml`
Look before writing; a wrong declaration is a false green or a false red.
- Tools: the catalogue detects them. Run `~/.local/bin/harness local tools --repo .` and copy its list into `tools`; add by hand a tool the detection cannot see. The audit takes a tracked `go.mod` at the root of the folder with `cmd/` or `internal/` as Go (as `harness local stack` does) and a `pyproject.toml` with a `src/` as Python; `Dockerfile` and any `Chart.yaml` give `docker` and `helm`. A repository with no tool has `tools = []`. The old keys `languages` and `packages` are an ERROR, which prints the translation; so are the old `[tests.<need>]` and `[exceptions]` tables (the error lists the `[tests.<tool>.<need>]` keys to write).
- Layout: `single`, or `monorepo` when the root `mise.toml` has `monorepo_root = true` and `[monorepo] config_roots`.
- What it runs: `exposes` = `api`, `ui`, `worker` (a background process that serves nothing). Empty for a library or infrastructure.
- Existing runners and their targets (`Makefile`, `Taskfile.yml`, `justfile`): they go to `[legacy] tasks` until moved into `mise.toml`.
- Existing tests and the tool of each one: they stay (see below).

```toml
[project]
tools     = ["go", "docker", "helm"]  # ids of the catalogue (`harness local tools`)
layout    = "single"            # single | monorepo
exposes   = ["api"]             # api, ui, worker ; empty = library, infrastructure

[legacy]
tasks = ["Makefile: build, test, lint"]   # runners still to move into mise.toml

# One table per need, under the tool that requires it. `task` is the mise task that fills it; `tool` is informative only.
[tests.go.unit]
task = "test:go"
[tests.go.architecture]
task = "lint:go"
[tests.go.acceptance]
task = "test:container"
[tests.go.mutation]
task = "mutation"
[tests.docker.vuln]
task = "test:image"
# a task that fills the need of two tools is written under each

# only the user decides an exception: [exceptions.<tool>] <need> = "reason"
# [exceptions.ci] check = "reason"   # CI made of include: only, which the audit cannot read
```

- Closed values: `tools` ids of the catalogue (`harness local tools`); `layout` single, monorepo; `exposes` api, ui, worker. Known needs: `unit`, `architecture`, `acceptance`, `mutation`, `sast`, `vuln`, `secrets`, and the reserved `api`, `ui`, `load`, `dast`, `deadcode`. An unknown value or key is an error of the audit.
- Required needs: each tool of `tools` gives the needs of its catalogue entry (`go`, `python`: `unit`, `architecture`, `acceptance`, `mutation`; `docker`: `vuln`, `secrets`, `acceptance`; `helm`: `unit`, `mutation`, `architecture`, `sast`), and its dependencies (`MISSING dependency: <name> (<source>, for <id>)`). A detected tool absent from `tools` is `MISSING declaration: tool <id> detected by <Rule>`. A need is required when the catalogue entry of a listed tool requires it (`sast` by `helm`, `vuln` and `secrets` by `docker`); the other known needs (`api`, `ui`, `load`, `dast`, `deadcode`) are never required, but an entry written for one must name an existing task.
- Name a need by its role, never by a tool. A need already served by a tool of the project keeps that tool (`tool = "gotestsum"`); the audit ignores `tool`. Any mise task can fill a need: `[tests.go.architecture] task = "lint:go"` is fine when lint rules hold the layers.
- The task has to exist in the folder's resolved mise configuration (includes and bricks count), and, for a required need, the task has to be in `CHECK_TASKS` (the suites of `mise run check`) or run by a local prek hook of the pre-commit stage (`mise run <task>`; a pre-push hook does not count), directly or through `depends` or the task entries of `run`. A task named only inside a script (`mise run x` in a `.sh`, a string `run`) is not covered.
- Each need is declared under the tool that requires it, `[tests.<tool>.<need>]`; a table under a tool absent from `tools`, or an unknown need, is an ERROR. The audit line names both: `MISSING <tool>/<need>: <detail>`. A need outside the `Needs` of the tool (`api`, `ui`, `load`, ...) may sit under any listed tool and must name an existing task.
- The CI is judged at the root: a tracked `.github/workflows/*.yml` (a `run:` line) or `.gitlab-ci.yml` (a `script:` line) must run `mise run check` (the CI of this repository runs `mise run check full`), else `MISSING ci: no CI step runs mise run check`.
- `[exceptions.<tool>]` dispenses a required need of that tool, with its reason. Only the user decides one. Never write an exception on your own: list the need as missing and say what would satisfy it. An exception for a need that is not required is an error (stale).
- Monorepo: one `stack.toml` at the root (`layout = "monorepo"`) and one per folder of `config_roots`. A service is judged on `stack.toml`, the declaration, `mise.toml`, tools, task descriptions, arguments, task files, its own `shell` row (judged on the service's own prek configuration) and its needs; Renovate, prek, hooks, `docs/adr`, `docs/README.md`, `MISE.md` and legacy runners are judged at the root only. Any other tracked folder with a `stack.toml` or a mise config is reported (`MISSING <folder>/config_roots: folder not listed in config_roots of the root mise.toml`); a bare folder is not detected, so say which folders are services.

## Run the audit, hand over the list
```bash
~/.local/bin/harness local tooling --repo .
```
One line per requirement in a stable order, then `PASS` or `FAIL`. Exit 0 PASS, 1 FAIL (at least one `MISSING`), 2 error (`ERROR: <message>` then `FAIL`: unreadable `stack.toml`, unknown value or key, stale exception, mise missing, invalid monorepo).

| Line | Meaning |
|---|---|
| `OK <requirement>` | satisfied |
| `MISSING <requirement>: <what is missing>` | to fix |
| `ACCEPTED <need>: <reason>` | an exception of the user |
| `MISSING stack.toml: lancer repo-init` | no declaration (only line, exit 1) |
| `MISSING <folder>/<requirement>` | the same, for a service of a monorepo |

The requirements, in order: `stack.toml`, `declaration` (a `go.mod` with `cmd/` or `internal/`, a `pyproject.toml` with `src/`, a `Dockerfile`, a `Chart.yaml` or `monorepo_root` must be declared; the reverse is not checked), then the socle: `mise.toml` (tasks `setup`, `lint`, `test`, `check`), `tools` (exact versions, no `latest`, no range), `tasks` (a description each, `MISE.md` equal to `mise generate task-docs`), `arguments` (`env="VAR"` on every `arg` and `flag` of a usage spec), `task files` (a task that runs a command is a file under `mise-tasks/`, one per task, its script in it, header lines `#MISE description=…` and `#USAGE …`; `mise.toml` keeps tools and tasks that only compose others; a task file is tracked by git: `MISSING task files: <task>: move it to mise-tasks/<path>`), `check` (the `check` task takes an argument bound to `CHECK_LEVEL` and a flag bound to `CHECK_PLAN`), `check tasks` (`CHECK_TASKS` is not empty; each task it names exists, declares `sources` and runs a command itself, not a composition of tasks). `shell` (only when a task of the folder is a tracked file; `shellcheck` and `shfmt` are each run by a non-manual hook of the folder's own prek config that selects the task files (`files`, `exclude`, `types`, `always_run`; globs read as prek reads them, regular expressions read by Go's `regexp`, so lookarounds, backreferences, atomic groups, `\Z`, `{,n}` and `&&` are reported as `cannot be read`, never guessed; the audit does not validate the prek configuration): a local `mise run <task>` hook whose task, or a task it composes, has a file that names the command on a non-comment line (textual: `shellcheck --version` counts) and the tool is in `[tools]`, or the upstream hook `shellcheck`/`shfmt`, no pin needed; each monorepo folder is judged on its own: `<service>/shell`; `MISSING shell: <what is missing>`), `adr` (`.adr-dir` and a tracked `NNNN-*.md` in the directory it names), `docs/README.md`, `prek` (a config, prek pinned), `hooks` (every local hook `entry: mise run <task>`; every upstream repository pinned to a fixed `rev`, not `main`, `master`, `HEAD`, `develop`, `trunk`, `latest`, `stable`, `refs/heads/…` or nothing; a moving major tag such as `v1` passes; also judged in each service as `<service>/hooks`), `renovate` (a config and a validating hook), `legacy` (no `[legacy] tasks`, no `Makefile`, `Taskfile.yml`, `justfile` tracked); finally one line per need. A need is `MISSING` when its entry is absent or names no task, the task does not exist, or `CHECK_TASKS` and the hooks do not cover it. At the root, last: `ci`, `dependencies` and `setup` (the `check` task must depend on `setup`, and a monorepo root's `check` too).

Presence is judged on what git tracks: `stack.toml`, the mise and prek configurations, `MISE.md`, `.adr-dir`, `docs/README.md`, the Renovate configuration and the task files must be committed or staged; a file on the disk only is reported as `<file> is not tracked by git`. The audit reads tasks and tools from the configuration mise resolves, and never installs anything or runs a task. It never trusts a repository for you: reading a mise configuration evaluates its templates and `[env]`, so in a fresh clone or worktree read `mise.toml` (and the files it includes) first, then run `mise trust`; until then the audit prints `ERROR: mise does not trust <dir>: read its configuration, then run mise trust` (exit 2) and the guard lets only `chore(tooling)` and `docs` commits through. Your job ends with the list: give it to the user and to `repo-tooling`, which lays the socle (the first merge request is `chore(tooling)`). Rerun the audit after each step until `PASS`.

## What the harness does with the result
- `tooling-status` (session start): `tooling: PASS`, or `tooling: FAIL`, the `MISSING`/`ERROR` lines and one sentence saying that until the audit passes only `chore(tooling)` and `docs` commits pass.
- `tooling-guard` (every `git commit` of a Bash call): while the audit is not `PASS`, only a message starting with `chore(tooling)` or `docs` (scope allowed, `!` allowed) passes; `documentation:`, `chore(tooling-extra):` and `chore:` do not. The message must be readable: `-m "text"`, `-mtext`, `-am "text"`, `--message=text`, or `-m "$(cat <<'EOF' ... EOF)"` (the first line of the body counts). `-F`, an editor, `git commit -C <rev>` alone and a message computed by the shell (`$VAR`, backticks, other substitutions) are refused with the request to pass plain text with `-m`.
- The repository judged is the one of the commit: the `-C <dir>` written before `commit`, from the call's directory followed by a literal `cd <path>` earlier in the command (a `cd` to a variable is not followed). Outside a git repository the commit passes.
- A `chore(tooling)` or `docs` commit is not audited: its verdict cannot change, so the guard answers at once. The whole audit is bounded to 20 seconds (`ERROR: audit timed out`).
- The tools and tasks mise reports count only when the file that defines them is tracked by git; `mise.local.toml` (local by nature) never counts, and the `mise.toml` line says which file was left out.
- Limits, stated plainly: a tracked configuration with uncommitted edits is judged as it is on disk; `shell-guard` does not see a quoted one-word command given to any launcher (`uv run 'bash -c x'`, `xargs 'sh -c x'`, `tmux new '…'`, `git rebase --exec 'sh -c …'`), an interpreter that is not a shell (`python -c`, `node -e`), `make SHELL=…`, `bash <(…)`, `entr -s`, `tmux run-shell`/`if-shell`, `env -a`, `time -f`, nor a launcher missing from the `launchers` table of `harness/internal/domain/shellstring.go`; a bare shell is refused behind a launcher but allowed behind a plain wrapper (`sudo bash`, `env bash`, `nohup bash`, `exec bash`), a known inconsistency; the guard is a seat belt against habit, not a boundary against a determined caller; an option of a launcher missing from its line is read both ways (as taking the next word as its value, and as a flag), and a shell in either reading is refused, at the price of a rare false refusal (`uv run --unknown-flag tool bash -c f`); mise trust is per path, so after `mise trust` a change of the configuration pulled later is evaluated without a new prompt.
- An audit error (exit 2) counts as a failing audit: `chore(tooling)` and `docs` commits pass so that the declaration can be repaired; the others are refused with the error text.

## Limits
- The audit checks presence and wiring, not that the tools work: that is `mise run check`.
- The content of `docs/README.md` and of the decision records is a work of the agent, read by the user; the audit only checks they exist. `repo-tooling` says what to write.
- `stack.toml` is read by the user in the tooling merge request.
