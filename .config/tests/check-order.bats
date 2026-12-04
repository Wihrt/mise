#!/usr/bin/env bats
# Acceptance test of `mise run check`: the order of lint and the tests.
# Criterion RNV-001: docs/superpowers/specs/2026-12-03-renovate-unblock-design.md.
# A throwaway project keeps this repository's check/test/mutation task
# definitions; the leaf tasks are stubs that log when they start and end.

REPO=$(cd "$BATS_TEST_DIRNAME/../.." && pwd)

setup() {
  export HOME="$BATS_TEST_TMPDIR/home"
  export MISE_GLOBAL_CONFIG_FILE="$BATS_TEST_TMPDIR/global.toml" MISE_YES=1 MISE_TRUSTED_CONFIG_PATHS="$BATS_TEST_TMPDIR"
  unset MISE_CONFIG_DIR MISE_ENV
  mkdir -p "$HOME"; : >"$BATS_TEST_TMPDIR/global.toml"
  P="$BATS_TEST_TMPDIR/project"
  LOG="$BATS_TEST_TMPDIR/order.log"
  mkdir -p "$P/.config" "$P/mise-tasks/lint" "$P/mise-tasks/test" "$P/mise-tasks/mutation"
  # Only the task definitions of the repository, not its tools or env.
  awk '/^\[tasks\./{p=1} p' "$REPO/.config/mise.toml" >"$P/.config/mise.toml"
  stub "$P/mise-tasks/setup" setup 0.1
  stub "$P/mise-tasks/lint/_default" lint 2
  stub "$P/mise-tasks/test/one" test:one 0.2
  stub "$P/mise-tasks/test/two" test:two 0.2
  stub "$P/mise-tasks/mutation/one" mutation:one 0.2
}

stub() {
  printf '#!/usr/bin/env bash\necho "%s start" >>"%s"\nsleep %s\necho "%s end" >>"%s"\n' \
    "$2" "$LOG" "$3" "$2" "$LOG" >"$1"
  chmod +x "$1"
}

@test "RNV-001 check starts no test before lint is over, then runs the tests and the mutation" {
  cd "$P"
  run mise run check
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
