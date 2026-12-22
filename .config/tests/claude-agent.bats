#!/usr/bin/env bats
# Unit tests of the `claude` function of shell/claude-agent.bash, with stub `fnox` and `claude`.

bats_require_minimum_version 1.5.0
REPO=$(cd "$BATS_TEST_DIRNAME/../.." && pwd)

setup() {
  STUBS=$BATS_TEST_TMPDIR/stubs
  SECRETS=$BATS_TEST_TMPDIR/secrets
  mkdir -p "$STUBS" "$SECRETS"
  cat >"$STUBS/fnox" <<STUB
#!/usr/bin/env bash
[ -f "$SECRETS/\$2" ] || exit 1
cat "$SECRETS/\$2"
STUB
  cat >"$STUBS/claude" <<'STUB'
#!/usr/bin/env bash
echo "GH_TOKEN=${GH_TOKEN-<unset>}"
for a in "$@"; do echo "arg=[$a]"; done
STUB
  chmod +x "$STUBS/fnox" "$STUBS/claude"
}

@test "fnox absent from PATH: claude still starts, both warnings on stderr" {
  rm "$STUBS/fnox"
  run --separate-stderr env PATH="$STUBS:$(dirname "$(command -v bash)"):/usr/bin:/bin" bash -c 'source "$1"; claude' _ "$REPO/shell/claude-agent.bash"
  [ "$status" -eq 0 ]
  [[ "$output" == *"GH_TOKEN=<unset>"* ]]
  [[ "$stderr" == *"AGENT_GITHUB_TOKEN absent"* ]]
  [[ "$stderr" == *"AGENT_GITLAB_TOKEN absent"* ]]
}

@test "arguments with spaces reach claude intact" {
  echo -n x >"$SECRETS/AGENT_GITHUB_TOKEN"
  run --separate-stderr env PATH="$STUBS:$PATH" bash -c 'source "$1"; claude -p "a b"' _ "$REPO/shell/claude-agent.bash"
  [[ "$output" == *"arg=[-p]"* ]]
  [[ "$output" == *"arg=[a b]"* ]]
  [[ "$output" == *"GH_TOKEN=x"* ]]
}

@test "the token reaches claude through its environment, never its arguments" {
  echo -n sekret >"$SECRETS/AGENT_GITHUB_TOKEN"
  cat >"$STUBS/claude" <<'STUB'
#!/usr/bin/env bash
echo "ARGS=$*"
echo "ENV_HAS_TOKEN=$([ "$GH_TOKEN" = sekret ] && echo yes || echo no)"
STUB
  run --separate-stderr env PATH="$STUBS:$PATH" bash -c 'source "$1"; claude -p "a b"; echo "after=${GH_TOKEN-<unset>}"' _ "$REPO/shell/claude-agent.bash"
  [[ "$output" == *"ARGS=-p a b"* ]]
  [[ "$output" != *"ARGS="*sekret* ]]
  [[ "$output" == *"ENV_HAS_TOKEN=yes"* ]]
  [[ "$output" == *"after=<unset>"* ]]
}

@test "claude leaves the mise variables of its environment as they are" {
  cat >"$STUBS/claude" <<'STUB'
#!/usr/bin/env bash
echo "data=${MISE_DATA_DIR-<unset>} cache=${MISE_CACHE_DIR-<unset>} shared=${MISE_SHARED_INSTALL_DIRS-<unset>}"
STUB
  run env HOME=/h MISE_DATA_DIR=mine MISE_CACHE_DIR=mine2 MISE_SHARED_INSTALL_DIRS=mine3 PATH="$STUBS:$PATH" bash -c 'source "$1"; claude' _ "$REPO/shell/claude-agent.bash"
  [[ "$output" == *"data=mine cache=mine2 shared=mine3"* ]]
  run env -u MISE_DATA_DIR -u MISE_CACHE_DIR -u MISE_SHARED_INSTALL_DIRS HOME=/h PATH="$STUBS:$PATH" bash -c 'source "$1"; claude' _ "$REPO/shell/claude-agent.bash"
  [[ "$output" == *"data=<unset> cache=<unset> shared=<unset>"* ]]
}
