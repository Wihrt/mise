#!/usr/bin/env bats
# `mise run check` reads the exit code of `harness gate tests` and never parses its output: a fake harness stands for
# the gate, in a throwaway project that keeps this repository's check task file.

REPO=$(cd "$BATS_TEST_DIRNAME/../.." && pwd)

setup() {
  export HOME="$BATS_TEST_TMPDIR/home"
  export MISE_GLOBAL_CONFIG_FILE="$BATS_TEST_TMPDIR/global.toml" MISE_YES=1 MISE_TRUSTED_CONFIG_PATHS="$BATS_TEST_TMPDIR"
  unset MISE_CONFIG_DIR MISE_ENV CHECK_REPORT_DIR CHECK_JUNIT GITHUB_ACTIONS GITHUB_STEP_SUMMARY GITLAB_CI
  mkdir -p "$HOME"; : >"$BATS_TEST_TMPDIR/global.toml"
  P="$BATS_TEST_TMPDIR/project"
  mkdir -p "$P/.config" "$P/mise-tasks/lint" "$P/mise-tasks/test"
  { printf '[env]\nCHECK_TASKS = "test:one"\n\n'; awk '/^\[tasks\./{p=1} p' "$REPO/.config/mise.toml"; } >"$P/.config/mise.toml"
  cp "$REPO/mise-tasks/check" "$P/mise-tasks/check"
  for t in setup lint/_default; do printf '#!/usr/bin/env bash\ntrue\n' >"$P/mise-tasks/$t"; chmod +x "$P/mise-tasks/$t"; done
  printf '#!/usr/bin/env bash\n#MISE sources=["change.txt"]\ntrue\n' >"$P/mise-tasks/test/one"
  chmod +x "$P/mise-tasks/test/one"
  # The fake harness: `gate tests` exits with $GATE_EXIT and prints a line, the summary does nothing.
  printf '#!/usr/bin/env bash\n[ "$1 $2" != "gate tests" ] || [ "$3" = --help ] || { echo "gate said $GATE_EXIT"; exit "$GATE_EXIT"; }\n' >"$BATS_TEST_TMPDIR/harness"
  chmod +x "$BATS_TEST_TMPDIR/harness"
  mkdir -p "$BATS_TEST_TMPDIR/bin"
  printf '#!/usr/bin/env bash\ntrue\n' >"$BATS_TEST_TMPDIR/bin/prek" # normal runs prek on the commits
  chmod +x "$BATS_TEST_TMPDIR/bin/prek"
  export PATH="$BATS_TEST_TMPDIR/bin:$PATH"
  export CHECK_HARNESS="$BATS_TEST_TMPDIR/harness"
}

@test "a gate that exits 0 keeps the status of a pass that succeeded" {
  cd "$P"
  GATE_EXIT=0 run mise run check full
  [ "$status" -eq 0 ]
}

@test "a gate that exits 1 fails a pass that succeeded" {
  cd "$P"
  GATE_EXIT=1 run mise run check full
  [ "$status" -ne 0 ]
  [[ "$output" == *"gate said 1"* ]]
}

@test "a gate that exits 2 fails full with the reason and only warns normal" {
  cd "$P"
  GATE_EXIT=2 run mise run check full
  [ "$status" -ne 0 ]
  [[ "$output" == *"check: no gate on the tests: $CHECK_HARNESS gate tests failed (exit 2)"* ]]
  git init -q . && git add -A && git -c user.name=t -c user.email=t@t commit -qm base
  echo x >change.txt && git add -A && git -c user.name=t -c user.email=t@t commit -qm change
  GATE_EXIT=2 CHECK_BASE=HEAD~1 run mise run check normal
  [ "$status" -eq 0 ]
  [[ "$output" == *"check: no gate on the tests"* ]]
}

@test "a harness that exits 1 on every call is no refusal of the gate" {
  cd "$P"
  # It passes `local dirty` and `criteria`, which run before the suites and would stop the pass before the gate (RES-030).
  printf '#!/usr/bin/env bash\n[ "$1" != local ] && [ "$1" != criteria ] || exit 0\necho "broken shim" >&2\nexit 1\n' >"$BATS_TEST_TMPDIR/harness"
  run mise run check full
  [ "$status" -ne 0 ]
  [[ "$output" == *"no gate on the tests"* ]]
  git init -q . && git add -A && git -c user.name=t -c user.email=t@t commit -qm base
  echo x >change.txt && git add -A && git -c user.name=t -c user.email=t@t commit -qm change
  CHECK_BASE=HEAD~1 run mise run check normal
  [ "$status" -eq 0 ]
  [[ "$output" == *"no gate on the tests"* ]]
}
