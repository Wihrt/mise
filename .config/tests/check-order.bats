#!/usr/bin/env bats
# Acceptance test of `mise run quality-gate`: the order of lint and the tests.
# Criterion RNV-001: docs/superpowers/specs/2026-12-03-renovate-unblock-design.md.
# A throwaway project keeps this repository's quality-gate task file and its test/mutation task
# definitions; the suites named by CHECK_TASKS and lint are stubs that log when they start and end.

REPO=$(cd "$BATS_TEST_DIRNAME/../.." && pwd)

setup() {
  export HOME="$BATS_TEST_TMPDIR/home"
  export MISE_GLOBAL_CONFIG_FILE="$BATS_TEST_TMPDIR/global.toml" MISE_YES=1 MISE_TRUSTED_CONFIG_PATHS="$BATS_TEST_TMPDIR"
  unset MISE_CONFIG_DIR MISE_ENV CHECK_REPORT_DIR CHECK_JUNIT CHECK_QG GITHUB_ACTIONS GITHUB_STEP_SUMMARY GITLAB_CI # a real pass runs this test: its folder is not the fixture's
  mkdir -p "$HOME"; : >"$BATS_TEST_TMPDIR/global.toml"
  unset $(git rev-parse --local-env-vars) # a git hook exports its own repository: the fixture has its own
  P="$BATS_TEST_TMPDIR/project"
  LOG="$BATS_TEST_TMPDIR/order.log"
  mkdir -p "$P/.config" "$P/mise-tasks/lint" "$P/mise-tasks/test" "$P/mise-tasks/mutation"
  # Only the task definitions of the repository, not its tools or env; the suites are the stubs below.
  { printf '[env]\nCHECK_TASKS = "test:one test:two mutation:one"\n\n'; awk '/^\[tasks\./{p=1} p' "$REPO/.config/mise.toml"; } >"$P/.config/mise.toml"
  cp "$REPO/mise-tasks/quality-gate" "$P/mise-tasks/quality-gate"
  printf '.tdd/\n' >"$P/.gitignore"
  stub "$P/mise-tasks/setup" setup 0.1
  stub "$P/mise-tasks/lint/_default" lint 2
  stub "$P/mise-tasks/test/one" test:one 0.2
  junit_stub "$P/mise-tasks/test/one" test:one
  stub "$P/mise-tasks/test/two" test:two 0.2
  junit_stub "$P/mise-tasks/test/two" test:two
  stub "$P/mise-tasks/mutation/one" mutation:one 0.2
  # quality-gate wants the verdict of every mutation suite.
  printf '"$QG" gate verdict --pass "no mutant survived"\n' >>"$P/mise-tasks/mutation/one"
}

stub() {
  printf '#!/usr/bin/env bash\necho "%s start" >>"%s"\nsleep %s\necho "%s end" >>"%s"\n' \
    "$2" "$LOG" "$3" "$2" "$LOG" >"$1"
  chmod +x "$1"
}

# A suite named test:* of a pass of the gate must leave a one-test JUnit file in the report folder.
junit_stub() {
  printf 'mkdir -p "$CHECK_REPORT_DIR"\nprintf %%s %s >"$CHECK_REPORT_DIR/%s.xml"\n' \
    "'<testsuite tests=\"1\"><testcase name=\"t\" classname=\"c\"/></testsuite>'" "${2//:/-}" >>"$1"
}

# [RNV-001]
@test "RNV-001 quality-gate starts no test before lint is over, then runs the tests and the mutation" {
  cd "$P"
  export CHECK_QG="$QG" # quality-gate is qg run
  git init -q . # qg run judges commits, and refuses a tree that is not clean
  # qg refuses a base git does not know: one commit holds the project, and it is the base.
  git add -A && git -c user.name=t -c user.email=t@t -c commit.gpgsign=false commit -qm base
  export CHECK_BASE=HEAD
  run mise run quality-gate
  [ "$status" -eq 0 ]
  lint_end=$(grep -n '^lint end$' "$LOG" | cut -d: -f1)
  [ -n "$lint_end" ]
  starts=$(grep -n '^test:.* start$' "$LOG" | cut -d: -f1)
  [ -n "$starts" ]
  for n in $starts; do [ "$n" -gt "$lint_end" ]; done
  grep -q '^test:one end$' "$LOG"
  grep -q '^test:two end$' "$LOG"
  grep -q '^mutation:one end$' "$LOG"
}
