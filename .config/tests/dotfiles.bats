#!/usr/bin/env bats
bats_require_minimum_version 1.5.0
# Acceptance tests of the harness deployment: `mise dot apply` on a throwaway
# HOME, with this repository as the global mise config, and `lint:harness`.
# Criteria: docs/superpowers/specs/2026-11-06-harness-in-mise-design.md.

REPO=$(cd "$BATS_TEST_DIRNAME/../.." && pwd)

setup() {
  export HOME=$BATS_TEST_TMPDIR/home
  export MISE_CONFIG_DIR=$REPO
  export MISE_DATA_DIR=$BATS_TEST_TMPDIR/data MISE_CACHE_DIR=$BATS_TEST_TMPDIR/cache MISE_STATE_DIR=$BATS_TEST_TMPDIR/state
  mkdir -p "$HOME"
  # Outside the repository, so that only MISE_CONFIG_DIR decides the config (no parent-directory discovery of another checkout).
  cd "$BATS_TEST_TMPDIR"
  mise trust -q "$REPO/config.toml"
  mise trust -q "$REPO/conf.d/harness.toml"
}

# deployed <target under HOME> <source under the repository>
deployed() { [ "$(realpath "$HOME/$1")" = "$(realpath "$REPO/$2")" ] || { echo "$1 is not $2"; return 1; }; }

# [HAR-001]
@test "HAR-001 on an empty home the harness is laid down as links to the repository" {
  run mise dot apply --yes
  [ "$status" -eq 0 ]
  for f in CLAUDE.md RTK.md settings.json agents; do deployed ".claude/$f" "claude/$f"; done
  for dir in "$REPO"/claude/skills/*/; do
    skill=$(basename "$dir")
    deployed ".claude/skills/$skill" "claude/skills/$skill"
  done
  for f in config.toml filters.toml pipeline.toml pipelines; do deployed ".config/rtk/$f" "rtk/$f"; done
  jq -e . "$HOME/.claude/settings.json" >/dev/null
}

# [HAR-003]
@test "HAR-003 third-party content of ~/.claude and ~/.config/rtk is left alone" {
  mkdir -p "$HOME/.claude/skills/synced/x" "$HOME/.config/rtk/llm-proxy" "$HOME/elsewhere"
  echo synced >"$HOME/.claude/skills/synced/x/SKILL.md"
  ln -s "$HOME/elsewhere" "$HOME/.claude/skills/curl-md"
  echo db >"$HOME/.config/rtk/llm-proxy/rtk-proxy.db"
  run mise dot apply --yes
  [ "$status" -eq 0 ]
  [ "$(cat "$HOME/.claude/skills/synced/x/SKILL.md")" = synced ]
  [ "$(readlink "$HOME/.claude/skills/curl-md")" = "$HOME/elsewhere" ]
  [ "$(cat "$HOME/.config/rtk/llm-proxy/rtk-proxy.db")" = db ]
}

# [HAR-004]
@test "HAR-004 a skill without a deployment entry fails the check" {
  run "${HARNESS:?set HARNESS to the harness binary}" lint claude --root "$REPO"
  [ "$status" -eq 0 ]

  copy=$BATS_TEST_TMPDIR/copy
  mkdir -p "$copy/claude/skills/new-skill" "$copy/rtk" "$copy/conf.d"
  cp "$REPO/config.toml" "$copy/config.toml"
  cp "$REPO/conf.d/harness.toml" "$copy/conf.d/harness.toml"
  run "${HARNESS:?set HARNESS to the harness binary}" lint claude --root "$copy"
  [ "$status" -ne 0 ]
  [[ $output == *"skill without a [dotfiles] entry: new-skill"* ]]
  [[ $output == *"source does not exist: ../claude/CLAUDE.md"* ]]
}

# [MUT-005]
@test "MUT-005 the harness no longer deploys the mutant-writer agent" {
  run mise dot apply --yes
  [ "$status" -eq 0 ]
  [ ! -e "$HOME/.claude/agents/mutant-writer.md" ]
  [ -e "$HOME/.claude/agents/acceptance-writer.md" ]
  [ -e "$HOME/.claude/agents/implementer.md" ]
}

@test "[WTL-005] .claude/worktrees/ is ignored by git after deployment" {
  unset XDG_CONFIG_HOME GIT_CONFIG_GLOBAL
  mkdir -p "$HOME/.config/git"
  echo '**/.claude/settings.local.json' > "$HOME/.config/git/ignore"
  run mise dot apply --yes
  [ "$status" -eq 0 ]
  git init -q "$BATS_TEST_TMPDIR/repo"
  cd "$BATS_TEST_TMPDIR/repo"
  run git check-ignore .claude/worktrees/x/f
  [ "$status" -eq 0 ]
  grep -qxF '**/.claude/settings.local.json' "$HOME/.config/git/ignore"
}

# Harness alone and workstation: conf.d/harness.toml lays the harness down by itself, config.toml adds the workstation.
# Criteria: claude/docs/specs/2026-12-11-harnais-socle-poste-par-dessus-design.md.

# harness_only: a mise config folder that holds the harness part and nothing of the workstation.
harness_only() {
  export MISE_CONFIG_DIR=$BATS_TEST_TMPDIR/harness-only
  mkdir -p "$MISE_CONFIG_DIR"
  cp -R "$REPO/conf.d" "$REPO/claude" "$MISE_CONFIG_DIR/"
  mise trust -q "$MISE_CONFIG_DIR/conf.d/harness.toml"
}

harness_hooks='[.hooks | to_entries[] | .key as $event | .value[] | {event: $event, matcher: (.matcher // ""), hooks: .hooks} | select(.hooks[0].command | test("/harness hook "))] | sort_by(.event, .hooks[0].command)'

# [SEP-001]
@test "SEP-001 the harness part is laid down alone" {
  harness_only
  run mise dot apply --yes
  [ "$status" -eq 0 ]
  [ "$(jq "$harness_hooks | length" "$HOME/.claude/settings.json")" -gt 0 ]
  jq -e '(.env // {}) | has("ANTHROPIC_BASE_URL") | not' "$HOME/.claude/settings.json" >/dev/null
  for dir in "$REPO"/claude/skills/*/; do
    [ -f "$HOME/.claude/skills/$(basename "$dir")/SKILL.md" ]
  done
  [ -f "$HOME/.claude/CLAUDE.md" ]
  [ -d "$HOME/.claude/agents" ]
  [ ! -e "$HOME/.claude/RTK.md" ]
  [ ! -e "$HOME/.config/rtk" ]
  run --separate-stderr mise config ls --json
  [ "$status" -eq 0 ]
  # Every tool declared by a loaded file is declared by conf.d/harness.toml, and there is at least one.
  echo "$output" | jq -e '([.[] | .tools[]] | length) > 0 and ([.[] | select(.tools | length > 0) | .path | endswith("conf.d/harness.toml")] | all)' >/dev/null
}

# [SEP-002]
@test "SEP-002 the workstation keeps what it had" {
  run mise dot apply --yes
  [ "$status" -eq 0 ]
  deployed ".claude/settings.json" "claude/settings.json"
  deployed ".claude/RTK.md" "claude/RTK.md"
  deployed ".config/rtk/config.toml" "rtk/config.toml"
  for dir in "$REPO"/claude/skills/*/; do
    skill=$(basename "$dir")
    deployed ".claude/skills/$skill" "claude/skills/$skill"
  done
  run --separate-stderr mise config ls --json
  [ "$status" -eq 0 ]
  workstation=$output
  harness_only
  run --separate-stderr mise config ls --json
  [ "$status" -eq 0 ]
  # Every tool of the harness part is still a tool of the workstation, next to those of config.toml.
  [ "$(jq -n --argjson w "$workstation" --argjson h "$output" '([$h[].tools[]]) - ([$w[].tools[]]) | length')" -eq 0 ]
  echo "$workstation" | jq -e '[.[] | select(.path | endswith("/config.toml")) | .tools | length] | any(. > 0)' >/dev/null
}

# [RCT-001]
@test "RCT-001 the workstation does not redirect Claude's API and runs rtk around tool calls" {
  run mise dot apply --yes
  [ "$status" -eq 0 ]
  jq -e '(.env // {}) | has("ANTHROPIC_BASE_URL") | not' "$HOME/.claude/settings.json" >/dev/null
  # runs_rtk <event> <tool>: some entry of the event runs `rtk hook claude` for that tool name.
  runs_rtk() {
    jq -e --arg e "$1" --arg t "$2" '[.hooks[$e][]? | select(.matcher as $m | $t | test("^(" + $m + ")$")) | .hooks[] | select(.command == "rtk hook claude")] | length > 0' "$HOME/.claude/settings.json" >/dev/null
  }
  for tool in Bash Read; do runs_rtk PreToolUse "$tool" || { echo "no rtk hook before $tool"; return 1; }; done
  for tool in Bash Grep WebFetch; do runs_rtk PostToolUse "$tool" || { echo "no rtk hook after $tool"; return 1; }; done
}

# [SEP-003]
@test "SEP-003 both settings hold the same guards" {
  [ "$(jq -S "$harness_hooks" "$REPO/claude/settings.harness.json")" = "$(jq -S "$harness_hooks" "$REPO/claude/settings.json")" ]
  [ "$(jq -S .permissions.deny "$REPO/claude/settings.harness.json")" = "$(jq -S .permissions.deny "$REPO/claude/settings.json")" ]
  run jq -e '[.. | strings | select(test("rtk"))] | length == 0' "$REPO/claude/settings.harness.json"
  [ "$status" -eq 0 ]
  run jq -e '(.env // {}) | has("ANTHROPIC_BASE_URL") | not' "$REPO/claude/settings.harness.json"
  [ "$status" -eq 0 ]
}
