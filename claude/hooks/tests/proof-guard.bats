#!/usr/bin/env bats
# Acceptance test of `harness hook proof-guard` facing the check proof file.
# Criteria: docs/superpowers/specs/2026-12-21-cadre-autour-de-superpowers-design.md (PRG-001, PRG-002).
load helpers

setup() {
  REPO=$BATS_TEST_TMPDIR/repo
  mkdir -p "$REPO/.tdd"
}

hook() { "${HARNESS:?set HARNESS to the harness binary}" hook proof-guard; }

refusal() { # <json> -> prints the hook output, fails unless it is a deny
  local out
  out=$(hook <<<"$1") || { echo "hook failed: $out"; return 1; }
  jq -e '.hookSpecificOutput.permissionDecision == "deny"' >/dev/null <<<"$out" || { echo "not refused: $out"; return 1; }
  printf '%s' "$out"
}

# [PRG-001]
@test "PRG-001 the check proof is not written by hand, and the refusal names harness check run" {
  run refusal "$(file_json Write "$REPO/.tdd/check-proof.json" "$REPO")"
  [ "$status" -eq 0 ] || { echo "$output"; return 1; }
  [[ "$output" == *"harness check run"* ]] || { echo "refusal does not cite harness check run: $output"; return 1; }

  run refusal "$(bash_json "echo '{}' > .tdd/check-proof.json" "$REPO")"
  [ "$status" -eq 0 ] || { echo "$output"; return 1; }
  [[ "$output" == *"harness check run"* ]] || { echo "refusal does not cite harness check run: $output"; return 1; }
}

# [PRG-002] paired with the refused proof write, so that "not refused" cannot pass on a hook that allows everything
@test "PRG-002 a write to .tdd/junit.xml is not refused" {
  run refusal "$(file_json Write "$REPO/.tdd/check-proof.json" "$REPO")"
  [ "$status" -eq 0 ] || { echo "$output"; return 1; }

  got=$(decide hook <<<"$(file_json Write "$REPO/.tdd/junit.xml" "$REPO")")
  [ "$got" = allow ] || { echo "expected allow, got $got"; return 1; }
}
