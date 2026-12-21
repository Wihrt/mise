#!/usr/bin/env bats
# Acceptance tests of the OpenCode workstation: the shell and the mise configuration this repository
# deploys on a throwaway HOME (`mise dot apply`, as dotfiles.bats does).
# Criteria: docs/superpowers/specs/2026-12-21-opencode-sous-barriere-design.md.

bats_require_minimum_version 1.5.0

REPO=$(cd "$BATS_TEST_DIRNAME/../.." && pwd)

# Same fixture as dotfiles.bats: this repository is the global mise config, HOME and the mise
# directories are throwaway. $1 is the directory holding the mise data, cache and state.
workstation() {
  export HOME=$BATS_TEST_TMPDIR/home
  export MISE_CONFIG_DIR=$REPO
  export MISE_DATA_DIR=$1/data MISE_CACHE_DIR=$1/cache MISE_STATE_DIR=$1/state
  mkdir -p "$HOME"
  # Outside any repository, so that only MISE_CONFIG_DIR decides the config.
  cd "$BATS_TEST_TMPDIR"
  mise trust -q "$REPO/config.toml"
  mise trust -q "$REPO/conf.d/harness.toml"
}

# [OCB-012]
@test "OCB-012 opencode typed in the workstation shell goes through harness barrier run" {
  workstation "$BATS_TEST_TMPDIR"
  mise dot apply --yes

  # The shell the workstation starts is an interactive bash reading the deployed ~/.bashrc.
  # ~/.bashrc prepends ~/.local/bin to PATH: the spies live there, first on PATH.
  # `mise` is stubbed because ~/.bashrc evaluates `mise exec fnox -- fnox activate bash`,
  # which would download fnox into the throwaway data directory.
  mkdir -p "$HOME/.local/bin"
  printf '#!/bin/sh\nexit 0\n' >"$HOME/.local/bin/mise"
  printf '#!/bin/sh\nprintf "%%s\\n" "$*" >>"%s"\n' "$BATS_TEST_TMPDIR/harness.calls" >"$HOME/.local/bin/harness"
  printf '#!/bin/sh\nprintf "%%s\\n" "$*" >>"%s"\n' "$BATS_TEST_TMPDIR/opencode.calls" >"$HOME/.local/bin/opencode"
  chmod +x "$HOME/.local/bin/"{mise,harness,opencode}

  run bash -i <<<'opencode run bonjour'

  [ -f "$BATS_TEST_TMPDIR/harness.calls" ] || { echo "harness was not called; shell output: $output"; return 1; }
  [ "$(wc -l <"$BATS_TEST_TMPDIR/harness.calls")" -eq 1 ]
  call=$(cat "$BATS_TEST_TMPDIR/harness.calls")
  [[ $call == "barrier run --agent opencode"* ]] || { echo "harness called with: $call"; return 1; }
  [[ $call == *"opencode run bonjour" ]] || { echo "harness called with: $call"; return 1; }
  [ ! -e "$BATS_TEST_TMPDIR/opencode.calls" ]
}

setup_file() {
  # One install for the file: the tools are downloaded once, into a data directory shared by the tests.
  export OCB_MISE_DIRS=$BATS_FILE_TMPDIR
}

# [OCB-013]
@test "OCB-013 opencode, srt, socat, rg and node resolve to an installed binary through mise" {
  HOME=$BATS_TEST_TMPDIR/home
  workstation "$OCB_MISE_DIRS"
  # Install what the configuration declares for these tools (a tool it does not declare is not resolved afterwards).
  tools=$(mise ls --json 2>/dev/null | jq -r 'to_entries[] | select(any(.value[]; .source != null)) | .key' |
    grep -E '(^|[:/])(opencode|srt|sandbox-runtime|socat|ripgrep|node)$' || true)
  # shellcheck disable=SC2086
  [ -z "$tools" ] || mise install $tools >&3 2>&1
  for cmd in opencode srt socat rg node; do
    run --separate-stderr mise which "$cmd"
    [ "$status" -eq 0 ] || { echo "mise cannot resolve $cmd: $stderr"; return 1; }
    [ -x "$output" ] || { echo "$cmd resolves to $output, which is not an executable file"; return 1; }
  done
}
