#!/usr/bin/env bats
# Acceptance tests of the agent tokens given to `claude` by the shell block of
# config.toml, with stub `fnox` and `claude` executables.
# Criteria: docs/superpowers/specs/2026-12-18-sandbox-du-shell-design.md.

bats_require_minimum_version 1.5.0
REPO=$(cd "$BATS_TEST_DIRNAME/../.." && pwd)

setup() {
  export HOME=$BATS_TEST_TMPDIR/home
  export MISE_CONFIG_DIR=$REPO
  export MISE_DATA_DIR=$BATS_TEST_TMPDIR/data MISE_CACHE_DIR=$BATS_TEST_TMPDIR/cache MISE_STATE_DIR=$BATS_TEST_TMPDIR/state
  mkdir -p "$HOME"
  cd "$BATS_TEST_TMPDIR"
  mise trust -q "$REPO/config.toml"
  mise trust -q "$REPO/conf.d/harness.toml"
  mise dot apply --yes >/dev/null 2>&1

  STUBS=$BATS_TEST_TMPDIR/stubs
  SECRETS=$BATS_TEST_TMPDIR/secrets
  mkdir -p "$STUBS" "$SECRETS"
  # fnox stub: `fnox get NAME` prints $SECRETS/NAME, fails when absent; anything else is a no-op.
  cat >"$STUBS/fnox" <<STUB
#!/usr/bin/env bash
if [ "\$1" = get ]; then
  [ -f "$SECRETS/\$2" ] || exit 1
  cat "$SECRETS/\$2"
fi
exit 0
STUB
  # claude stub: prints the two variables it receives.
  cat >"$STUBS/claude" <<'STUB'
#!/usr/bin/env bash
echo "GH_TOKEN=${GH_TOKEN-<unset>}"
echo "GITLAB_ACCESS_TOKEN=${GITLAB_ACCESS_TOKEN-<unset>}"
echo "MISE_DATA_DIR=${MISE_DATA_DIR-<unset>}"
echo "MISE_CACHE_DIR=${MISE_CACHE_DIR-<unset>}"
echo "MISE_SHARED_INSTALL_DIRS=${MISE_SHARED_INSTALL_DIRS-<unset>}"
exit 0
STUB
  chmod +x "$STUBS/fnox" "$STUBS/claude"
}

# run_claude: interactive bash on the deployed ~/.bashrc, stubs first on PATH, runs claude then reports the shell's own variables.
run_claude() {
  run --separate-stderr env -u GH_TOKEN -u GITLAB_ACCESS_TOKEN bash --rcfile "$HOME/.bashrc" -i <<SCRIPT
export PATH="$STUBS:\$PATH"
export GITHUB_TOKEN=fort
claude
echo "SHELL_GH_TOKEN=\${GH_TOKEN-<unset>}"
echo "SHELL_GITLAB_ACCESS_TOKEN=\${GITLAB_ACCESS_TOKEN-<unset>}"
echo "SHELL_MISE_DATA_DIR=\${MISE_DATA_DIR-<unset>}"
echo "SHELL_MISE_CACHE_DIR=\${MISE_CACHE_DIR-<unset>}"
echo "SHELL_MISE_SHARED_INSTALL_DIRS=\${MISE_SHARED_INSTALL_DIRS-<unset>}"
exit 0
SCRIPT
}

# [SBX-006]
@test "SBX-006 claude receives both agent tokens when both secrets exist" {
  echo -n faible-gh >"$SECRETS/AGENT_GITHUB_TOKEN"
  echo -n faible-gl >"$SECRETS/AGENT_GITLAB_TOKEN"
  run_claude
  [[ "$output" == *"GH_TOKEN=faible-gh"* ]]
  [[ "$output" == *"GITLAB_ACCESS_TOKEN=faible-gl"* ]]
  [[ "$output" == *"SHELL_GH_TOKEN=<unset>"* ]]
  [[ "$output" == *"SHELL_GITLAB_ACCESS_TOKEN=<unset>"* ]]
}

# [SBX-006]
@test "SBX-006 claude receives only the GitHub token when the GitLab secret is missing" {
  echo -n faible-gh >"$SECRETS/AGENT_GITHUB_TOKEN"
  run_claude
  [[ "$output" == *"GH_TOKEN=faible-gh"* ]]
  [[ "$output" == *"GITLAB_ACCESS_TOKEN=<unset>"* ]]
  [[ "$stderr" == *"AGENT_GITLAB_TOKEN absent"* ]]
  [[ "$output" == *"SHELL_GH_TOKEN=<unset>"* ]]
  [[ "$output" == *"SHELL_GITLAB_ACCESS_TOKEN=<unset>"* ]]
}

# [SBX-006]
@test "SBX-006 claude starts without either token when both secrets are missing" {
  run_claude
  [[ "$output" == *$'\nGH_TOKEN=<unset>'* || "$output" == "GH_TOKEN=<unset>"* ]]
  [[ "$output" == *"GITLAB_ACCESS_TOKEN=<unset>"* ]]
  [[ "$stderr" == *"AGENT_GITHUB_TOKEN absent"* ]]
  [[ "$stderr" == *"AGENT_GITLAB_TOKEN absent"* ]]
  [[ "$output" == *"SHELL_GH_TOKEN=<unset>"* ]]
  [[ "$output" == *"SHELL_GITLAB_ACCESS_TOKEN=<unset>"* ]]
}

# [SBX-010]
@test "SBX-010 claude gets its own mise directories and the shell keeps its values" {
  # Starting state set by the test, whatever the launching environment holds.
  export MISE_DATA_DIR=$BATS_TEST_TMPDIR/start-data MISE_CACHE_DIR=$BATS_TEST_TMPDIR/start-cache
  export MISE_SHARED_INSTALL_DIRS=$BATS_TEST_TMPDIR/start-installs
  run_claude
  [[ "$output" == *$'\nMISE_DATA_DIR='"$HOME/.local/share/mise-agent"$'\n'* ]]
  [[ "$output" == *$'\nMISE_CACHE_DIR='"$HOME/.cache/mise-agent"$'\n'* ]]
  [[ "$output" == *$'\nMISE_SHARED_INSTALL_DIRS='"$HOME/.local/share/mise/installs"$'\n'* ]]
  [[ "$output" == *$'\nSHELL_MISE_DATA_DIR='"$MISE_DATA_DIR"$'\n'* ]]
  [[ "$output" == *$'\nSHELL_MISE_CACHE_DIR='"$MISE_CACHE_DIR"$'\n'* ]]
  [[ "$output" == *$'\nSHELL_MISE_SHARED_INSTALL_DIRS='"$MISE_SHARED_INSTALL_DIRS"* ]]
}

# [SBX-005]
@test "SBX-005 harmless decoys are ignored by git, .mcp.json is not" {
  unset XDG_CONFIG_HOME GIT_CONFIG_GLOBAL
  git init -q "$BATS_TEST_TMPDIR/repo"
  cd "$BATS_TEST_TMPDIR/repo"
  touch .bashrc .zshrc .gitconfig .ripgreprc .mcp.json
  mkdir .vscode
  touch .vscode/settings.json
  run git status --short
  [ "$status" -eq 0 ]
  [[ "$output" == *".mcp.json"* ]]
  [[ "$output" != *".bashrc"* ]]
  [[ "$output" != *".zshrc"* ]]
  [[ "$output" != *".gitconfig"* ]]
  [[ "$output" != *".ripgreprc"* ]]
  [[ "$output" != *".vscode"* ]]
}
