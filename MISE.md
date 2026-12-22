## `archon:file`

- **Usage:** `archon:file`

Archon: what the human reads at the arbitration (task, state, instruction, last failed output)

## `archon:gate`

- **Usage:** `archon:gate`

Archon: run a command, keep its output for the next agent when it fails

## `archon:prepare`

Archon: store the spec and the base of the run in the worktree's own git config, set it up, audit the tooling


- **Usage:** `archon:prepare <spec> <target>`

### Arguments
- **`<spec>`** — path of the approved spec
- **`<target>`** — branch the first merge request of the stack goes to

## `archon:verify`

- **Usage:** `archon:verify`

Archon: after an implementation pass, record PENDING, RED or GREEN (exit 1 on RED: the agent is called again)

## `build:harness`

- **Usage:** `build:harness`

Build the harness and qg binaries the tests and the tasks run

## `build:release`

Build the release archives of harness and qg into a folder


- **Usage:** `build:release <version> <dir>`

### Arguments
- **`<version>`** — Release tag, v&lt;X.Y.Z>

  **Environment Variable:** `RELEASE_VERSION`
- **`<dir>`** — Output folder, emptied first

  **Environment Variable:** `RELEASE_DIR`

## `check`

Check the change: lite (prek on the index), normal (the suites the diff touches), full (every suite)


- Depends: setup

- **Usage:** `check [--plan] [level]`

### Arguments
- **`[level]`**

  **Choices:** `lite`, `normal`, `full`

  **Default:** `normal`

  **Environment Variable:** `CHECK_LEVEL`

### Flags
- **`--plan`** — say what the level would run, and why, without running it

  **Environment Variable:** `CHECK_PLAN`

## `docs:mise`

- **Usage:** `docs:mise`

Regenerate MISE.md, the documentation of the mise tasks

## `fabro:server`

- **Usage:** `fabro:server`

Mount a local Fabro server for the current user (dev-token, no GitHub token), start it and log the CLI in

## `factory:check`

- **Usage:** `factory:check`

Factory: check the change since the base of the run

## `factory:criteria`

- **Usage:** `factory:criteria`

Factory: the criteria of the spec are all planned (qg criteria), and the plan is readable

## `factory:delivered`

- **Usage:** `factory:delivered`

Factory: check the agent delivered something beyond the acceptance tests (exit 1 when not)

## `factory:diagram`

- **Usage:** `factory:diagram`

Factory: the diagram of the spec holds for harness since the base

## `factory:feedback`

- **Usage:** `factory:feedback`

Factory: print the instruction kept for the agents (NONE when there is none)

## `factory:instruct`

- **Usage:** `factory:instruct`

Factory: keep the gate's text as the instruction when it starts with the letter given (exit 1 otherwise)

## `factory:next`

- **Usage:** `factory:next`

Factory: name the first task of the plan not yet delivered (exit 1 when none remains)

## `factory:plan-done`

- **Usage:** `factory:plan-done`

Factory: the plan has no task left (exit 0 when all are delivered)

## `factory:prepare`

Factory: store the spec and the base of the run, set the clone up, audit the tooling


- **Usage:** `factory:prepare <spec>`

### Arguments
- **`<spec>`** — path of the approved spec, the goal of the run

  **Environment Variable:** `FACTORY_SPEC`

## `factory:publish`

- **Usage:** `factory:publish`

Factory: push HEAD to origin as factory/&lt;spec name>

## `factory:publish-stack`

- **Usage:** `factory:publish-stack`

Factory: push one branch per task of the plan and open their merge requests, each on the one below

## `factory:review-budget`

- **Usage:** `factory:review-budget`

Factory: say whether the current task may still be refused by the review (exit 1 when not)

## `factory:review-clean`

- **Usage:** `factory:review-clean`

Factory: the review wrote nothing (same tree as before, clean working tree)

## `factory:review-mark`

- **Usage:** `factory:review-mark`

Factory: remember the tree of HEAD before the review

## `factory:review-verdict`

- **Usage:** `factory:review-verdict`

Factory: read the task review's answer on stdin (exit 1 when refused)

## `factory:task-base`

- **Usage:** `factory:task-base`

Factory: the commit before the acceptance tests of the current task

## `fmt`

- **Usage:** `fmt`

Format the code (replace with the stack formatter)

## `fmt:shell`

- **Usage:** `fmt:shell`

Format the mise task files, their libraries and the hook scripts with shfmt (the shfmt git hook; the style is in .editorconfig)

## `hook:commit-msg`

Check a commit message with cocogitto (commit-msg hook only)


- **Usage:** `hook:commit-msg <file>`

### Arguments
- **`<file>`**

  **Environment Variable:** `COMMIT_MSG_FILE`

## `lint`

- **Usage:** `lint`

Run every prek hook on the whole tree

## `lint:archon`

- **Usage:** `lint:archon`

Validate every Archon workflow of .archon/workflows (an ignored key fails too)

## `lint:catalog`

- Depends: build:harness

- **Usage:** `lint:catalog`

Check the tool catalogue against the skills (qg local catalog)

## `lint:ci`

- **Usage:** `lint:ci`

Lint the GitHub Actions workflows

## `lint:editorconfig`

- **Usage:** `lint:editorconfig`

Check files against .editorconfig

## `lint:fabro`

- **Usage:** `lint:fabro`

Validate every Fabro workflow of .fabro/workflows

## `lint:go`

- **Usage:** `lint:go`

Lint the harness (layers included) and check go.mod is tidy

## `lint:harness`

- Depends: build:harness

- **Usage:** `lint:harness`

Check that every skill is deployed by [dotfiles] and every source exists

## `lint:mise-docs`

- **Usage:** `lint:mise-docs`

Check that MISE.md is what mise generate task-docs prints

## `lint:secrets`

- **Usage:** `lint:secrets`

Scan the tree for secrets

## `lint:shell`

- **Usage:** `lint:shell`

Shellcheck the mise task files, their libraries and the other shell scripts (the shellcheck git hook)

## `lint:typos`

- **Usage:** `lint:typos`

Spell-check the tree

## `lint:unicode`

- Depends: build:harness

- **Usage:** `lint:unicode`

Refuse invisible Unicode characters in claude/ and docs/

## `mutation`

- Depends: mutation:*

- **Usage:** `mutation`

Run every mutation:* task

## `mutation:go`

- Depends: build:harness

- **Usage:** `mutation:go`

Mutate the Go files changed since CHECK_BASE, or everything with MUTATION_FULL=1; the verdict is qg gate mutation

## `setup`

- Depends: build:harness

- **Usage:** `setup`

Install the git hooks and build the harness the summary of check runs

## `test`

- Depends: test:*

- **Usage:** `test`

Run every test:* task

## `test:dotfiles`

- Depends: build:harness

- **Usage:** `test:dotfiles`

Deploy the harness in a throwaway HOME and check the links

## `test:go`

- **Usage:** `test:go`

Run the harness tests: unit tests, and acceptance tests that run the built binary (harness/acceptance)

## `test:hooks`

- Depends: build:harness

- **Usage:** `test:hooks`

Run the hook bats tests against the harness binary
