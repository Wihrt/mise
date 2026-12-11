#!/usr/bin/env bats
# Acceptance tests of the tests run from a git hook (pre-push): the git
# variables a hook receives must not reach the real repository.
# Criteria HOOK-001 and HOOK-002: docs/superpowers/plans/2026-12-04-tests-sous-hook-git.md.

setup() {
  # Never touch the real repository, even when this file itself runs from a hook.
  unset $(git rev-parse --local-env-vars)
  REPO=$(cd "$BATS_TEST_DIRNAME/../../.." && pwd)
}

# [HOOK-001]
@test "HOOK-001 test:dotfiles run with the environment of a pre-push hook leaves the repository alone" {
  clone=$BATS_TEST_TMPDIR/repo
  git clone -q "$REPO" "$clone"
  git -C "$clone" worktree add -q .claude/worktrees/w
  wt=$clone/.claude/worktrees/w
  head=$(git -C "$wt" rev-parse HEAD)
  before=$(git -C "$wt" status --short)

  export MISE_CONFIG_DIR=$clone
  export MISE_CACHE_DIR=$BATS_TEST_TMPDIR/cache MISE_STATE_DIR=$BATS_TEST_TMPDIR/state
  mise trust -q "$clone/config.toml"
  mise trust -q "$clone/.config/mise.toml"
  mise trust -q "$wt/config.toml"

  cd "$wt"
  export GIT_DIR=$clone/.git/worktrees/w
  run mise run test:dotfiles
  unset GIT_DIR
  echo "$output"
  [ "$status" -eq 0 ]
  [ "$(git -C "$clone" config core.bare)" = false ]
  [ "$(git -C "$wt" rev-parse HEAD)" = "$head" ]
  [ "$(git -C "$wt" status --short)" = "$before" ]
}

# [HOOK-002]
@test "HOOK-002 a test task without the unset line fails lint:harness and names the file" {
  copy=$BATS_TEST_TMPDIR/copy
  mkdir -p "$copy/mise-tasks/test" "$copy/mise-tasks/mutation"
  cp "$REPO/config.toml" "$copy/config.toml"
  cp -r "$REPO/claude" "$copy/claude"
  cp -r "$REPO/rtk" "$copy/rtk"
  cp -r "$REPO/harness" "$copy/harness" 2>/dev/null || true
  printf '#!/usr/bin/env bash\nset -euo pipefail\necho run\n' >"$copy/mise-tasks/test/bare"
  chmod +x "$copy/mise-tasks/test/bare"

  run "${HARNESS:?set HARNESS to the harness binary}" lint claude --root "$copy"
  [ "$status" -ne 0 ]
  [[ $output == *"mise-tasks/test/bare"* ]]

  printf '#!/usr/bin/env bash\nset -euo pipefail\nunset $(git rev-parse --local-env-vars)\necho run\n' >"$copy/mise-tasks/test/bare"
  run "${HARNESS:?set HARNESS to the harness binary}" lint claude --root "$copy"
  [[ $output != *"mise-tasks/test/bare"* ]]
}
