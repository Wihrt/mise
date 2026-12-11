#!/usr/bin/env bats
# Acceptance test of `harness hook agent-guard implementer` facing the check proof file.
# Criterion: docs/superpowers/specs/2026-12-08-preuve-de-check-design.md (CHK-006).
load helpers

setup() {
  REPO=$BATS_TEST_TMPDIR/repo
  mkdir -p "$REPO/.tdd"
}

refusal() { # <json> -> prints the hook output, fails unless it is a deny
  local out
  out=$("${HARNESS:?set HARNESS to the harness binary}" hook agent-guard implementer <<<"$1")
  jq -e '.hookSpecificOutput.permissionDecision == "deny"' >/dev/null <<<"$out" || { echo "not refused: $out"; return 1; }
  printf '%s' "$out"
}

# [CHK-006]
@test "CHK-006 an implementer cannot write the check proof, and the refusal names harness check run" {
  run refusal "$(file_json Write "$REPO/.tdd/check-proof.json" "$REPO")"
  [ "$status" -eq 0 ] || { echo "$output"; return 1; }
  [[ "$output" == *"harness check run"* ]] || { echo "refusal does not cite harness check run: $output"; return 1; }

  run refusal "$(bash_json "echo '{}' > .tdd/check-proof.json" "$REPO")"
  [ "$status" -eq 0 ] || { echo "$output"; return 1; }
  [[ "$output" == *"harness check run"* ]] || { echo "refusal does not cite harness check run: $output"; return 1; }
}
