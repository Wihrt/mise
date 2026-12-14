#!/usr/bin/env bats
# Acceptance tests of the rtk hooks of the workstation: `rtk hook claude` fed
# with Claude Code hook JSON, on a throwaway HOME laid down by `mise dot apply`.
# Criteria: docs/superpowers/specs/2026-12-14-rtk-sans-proxy-design.md.

REPO=$(cd "$BATS_TEST_DIRNAME/../.." && pwd)

setup_file() {
  # Resolved here, with the real mise environment: setup() points MISE_DATA_DIR at an empty directory.
  RTK=$(cd "$REPO" && mise which rtk)
  export RTK
}

setup() {
  export HOME=$BATS_TEST_TMPDIR/home
  export XDG_CONFIG_HOME=$HOME/.config XDG_DATA_HOME=$HOME/.local/share
  export MISE_CONFIG_DIR=$REPO
  export MISE_DATA_DIR=$BATS_TEST_TMPDIR/data MISE_CACHE_DIR=$BATS_TEST_TMPDIR/cache MISE_STATE_DIR=$BATS_TEST_TMPDIR/state
  mkdir -p "$HOME"
  cd "$BATS_TEST_TMPDIR"
  mise trust -q "$REPO/config.toml"
  mise trust -q "$REPO/conf.d/harness.toml"
  mise dot apply --yes >/dev/null 2>&1
}

# read_hook <file>: PreToolUse Read of a whole file, as Claude Code sends it.
read_hook() {
  jq -nc --arg f "$1" '{hook_event_name:"PreToolUse", tool_name:"Read", tool_input:{file_path:$f}}' | "$RTK" hook claude
}

# [RCT-004]
@test "RCT-004 a whole-file read of an image is not refused, one of a long source file is" {
  # PNG signature then 400 newline-bearing lines: over 350 lines, so only its extension can spare it.
  { printf '\x89PNG\r\n\x1a\n'; for i in $(seq 1 400); do printf '\x00\x01\x02\n'; done; } >"$BATS_TEST_TMPDIR/pic.png"
  { echo "package big"; for i in $(seq 1 400); do echo "var v$i = $i"; done; } >"$BATS_TEST_TMPDIR/big.go"

  run read_hook "$BATS_TEST_TMPDIR/big.go"
  [ "$status" -eq 0 ]
  [ "$(jq -r '.hookSpecificOutput.permissionDecision' <<<"$output")" = deny ]

  run read_hook "$BATS_TEST_TMPDIR/pic.png"
  [ "$status" -eq 0 ]
  [ "$(jq -r '.hookSpecificOutput.permissionDecision // "none"' <<<"$output")" != deny ]
}

# [RCT-005]
@test "RCT-005 a long command output comes back condensed and recoverable with rtk recall" {
  original=$(seq 1 1000)
  out=$(jq -nc --arg o "$original" '{hook_event_name:"PostToolUse", tool_name:"Bash", tool_input:{command:"seq 1 1000"},
    tool_response:{stdout:$o, stderr:"", interrupted:false, isImage:false}}' | "$RTK" hook claude)

  returned=$(jq -r '.hookSpecificOutput.updatedToolOutput.stdout // empty' <<<"$out")
  [ -n "$returned" ]
  [ "${#returned}" -lt "${#original}" ]
  [ "$(head -n1 <<<"$returned")" = 1 ]
  grep -qx 1000 <<<"$returned"

  # the reference the output indicates: the hash of `rtk recall <hash>`
  hash=$(grep -o 'rtk recall [0-9a-f]\{6,\}' <<<"$returned" | head -n1 | awk '{print $3}')
  [ -n "$hash" ]
  run "$RTK" recall --full "$hash"
  [ "$status" -eq 0 ]
  [ "$output" = "$original" ]
}
