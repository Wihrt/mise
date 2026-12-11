#!/usr/bin/env bats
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
}

# deployed <target under HOME> <source under the repository>
deployed() { [ "$(realpath "$HOME/$1")" = "$(realpath "$REPO/$2")" ] || { echo "$1 is not $2"; return 1; }; }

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

@test "HAR-004 a skill without a deployment entry fails the check" {
  run "${HARNESS:?set HARNESS to the harness binary}" lint claude --root "$REPO"
  [ "$status" -eq 0 ]

  copy=$BATS_TEST_TMPDIR/copy
  mkdir -p "$copy/claude/skills/new-skill" "$copy/rtk"
  cp "$REPO/config.toml" "$copy/config.toml"
  run "${HARNESS:?set HARNESS to the harness binary}" lint claude --root "$copy"
  [ "$status" -ne 0 ]
  [[ $output == *"skill without a [dotfiles] entry: new-skill"* ]]
  [[ $output == *"source does not exist: claude/CLAUDE.md"* ]]
}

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

# Agent profile (config.agent.toml, MISE_ENV=agent): the overrides a container or a sandbox that runs Claude Code gets.
# Real case: cloud session of 2026-12-10, where a proxy in front of the API cannot be used and no terminal answers the bootstrap task.

@test "AGT-001 under the agent profile the settings are the agent ones and rtk is not laid down" {
  mise trust -q "$REPO/config.agent.toml"
  MISE_ENV=agent run mise dot apply --yes
  [ "$status" -eq 0 ]
  deployed ".claude/settings.json" "claude/settings.agent.json"
  deployed ".claude/CLAUDE.md" "claude/CLAUDE.md"
  deployed ".claude/agents" "claude/agents"
  for dir in "$REPO"/claude/skills/*/; do
    skill=$(basename "$dir")
    deployed ".claude/skills/$skill" "claude/skills/$skill"
  done
  [ ! -e "$HOME/.claude/RTK.md" ]
  [ ! -e "$HOME/.config/rtk" ]
  ! grep -q "fnox activate" "$HOME/.bashrc"
}

@test "AGT-002 without the profile the deployment is the workstation one" {
  mise trust -q "$REPO/config.agent.toml"
  run mise dot apply --yes
  [ "$status" -eq 0 ]
  deployed ".claude/settings.json" "claude/settings.json"
  grep -q "fnox activate" "$HOME/.bashrc"
}

@test "AGT-003 the agent settings hold every harness hook of the workstation, and nothing of rtk" {
  hooks='[.hooks | to_entries[] | .key as $event | .value[] | {event: $event, matcher: (.matcher // ""), hooks: .hooks} | select(.hooks[0].command | test("/harness hook "))] | sort_by(.event, .hooks[0].command)'
  [ "$(jq -S "$hooks" "$REPO/claude/settings.agent.json")" = "$(jq -S "$hooks" "$REPO/claude/settings.json")" ]
  [ "$(jq -S .permissions.deny "$REPO/claude/settings.agent.json")" = "$(jq -S .permissions.deny "$REPO/claude/settings.json")" ]
  run jq -e '[.. | strings | select(test("rtk"))] | length == 0' "$REPO/claude/settings.agent.json"
  [ "$status" -eq 0 ]
  run jq -e '.env | has("ANTHROPIC_BASE_URL") | not' "$REPO/claude/settings.agent.json"
  [ "$status" -eq 0 ]
}

@test "AGT-004 the agent profile installs neither rtk nor fnox" {
  mise trust -q "$REPO/config.agent.toml"
  run mise ls --json
  [ "$status" -eq 0 ]
  echo "$output" | jq -e 'has("github:rtk-ai/rtk") or has("rtk")' >/dev/null
  MISE_ENV=agent run mise ls --json
  [ "$status" -eq 0 ]
  echo "$output" | jq -e '[keys[] | select(test("rtk|fnox"))] | length == 0' >/dev/null
  echo "$output" | jq -e 'has("claude") and has("prek") and has("go")' >/dev/null
}
