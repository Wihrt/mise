#!/usr/bin/env bats
# Unit test of the sandbox decoy ignores: a file already tracked under an
# ignored folder stays tracked and visible.

REPO=$(cd "$BATS_TEST_DIRNAME/../.." && pwd)

setup() {
  export HOME=$BATS_TEST_TMPDIR/home
  export MISE_CONFIG_DIR=$REPO
  export MISE_DATA_DIR=$BATS_TEST_TMPDIR/data MISE_CACHE_DIR=$BATS_TEST_TMPDIR/cache MISE_STATE_DIR=$BATS_TEST_TMPDIR/state
  mkdir -p "$HOME"
  cd "$BATS_TEST_TMPDIR"
  mise trust -q "$REPO/config.toml"
  mise trust -q "$REPO/conf.d/harness.toml"
}

@test "a tracked file under an ignored folder stays tracked and shows its changes" {
  mise dot apply --yes >/dev/null 2>&1
  unset XDG_CONFIG_HOME GIT_CONFIG_GLOBAL
  git init -q repo
  cd repo
  mkdir .vscode
  echo '{}' >.vscode/settings.json
  git add -f .vscode/settings.json
  git -c user.name=t -c user.email=t@t commit -qm init
  echo '{"a":1}' >.vscode/settings.json
  run git ls-files
  [[ "$output" == *".vscode/settings.json"* ]]
  run git status --short
  [[ "$output" == *".vscode/settings.json"* ]]
}
