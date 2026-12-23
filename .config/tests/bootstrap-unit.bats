#!/usr/bin/env bats
# Unit test of `tasks/bootstrap`: rtk delegation key absent under both names.

bats_require_minimum_version 1.5.0

REPO=$(cd "$BATS_TEST_DIRNAME/../.." && pwd)

setup_file() {
  FNOX_DIR=$(dirname "$(cd "$REPO" && mise which fnox 2>/dev/null)")
  AGE_DIR=$(dirname "$(cd "$REPO" && mise which age-keygen 2>/dev/null)")
  export FNOX_DIR AGE_DIR
}

@test "both key names absent and no terminal: pas de terminal message, nothing written" {
  export HOME=$BATS_TEST_TMPDIR/home
  unset XDG_CONFIG_HOME XDG_DATA_HOME
  mkdir -p "$HOME" "$BATS_TEST_TMPDIR/fake"
  for cmd in docker rtk claude go sudo; do
    printf '#!/bin/sh\nexit 0\n' >"$BATS_TEST_TMPDIR/fake/$cmd"
  done
  printf '#!/bin/sh\nprintf "octo\\t1\\tOcto Cat\\toctocat@example.com\\n"\n' >"$BATS_TEST_TMPDIR/fake/gh"
  chmod +x "$BATS_TEST_TMPDIR"/fake/*
  export PATH="$BATS_TEST_TMPDIR/fake:$FNOX_DIR:$AGE_DIR:$PATH"

  install -d -m 700 "$HOME/.config/fnox"
  age-keygen -o "$HOME/.config/fnox/age.txt" 2>/dev/null
  cat >"$HOME/.config/fnox/config.toml" <<TOML
default_provider = "age"

[providers.age]
type = "age"
recipients = ["$(age-keygen -y "$HOME/.config/fnox/age.txt")"]
TOML
  printf '%s' 'ghp-token' | fnox set --global GITHUB_TOKEN --provider age

  run --separate-stderr setsid -w "$REPO/tasks/bootstrap" </dev/null
  [[ $stderr == *"RTK_ANTHROPIC_API_KEY non configuré"* ]]

  # Stdout only: fnox reports an absent secret on stderr.
  [ -z "$(fnox get RTK_ANTHROPIC_API_KEY 2>/dev/null)" ]
  [ -z "$(fnox get ANTHROPIC_API_KEY 2>/dev/null)" ]
}

# Bootstrap run without terminal; fnox is wrapped to log every `set`.
run_bootstrap_without_terminal() {
  export HOME=$BATS_TEST_TMPDIR/home
  unset XDG_CONFIG_HOME XDG_DATA_HOME
  mkdir -p "$HOME" "$BATS_TEST_TMPDIR/fake"
  for cmd in docker rtk claude go sudo; do
    printf '#!/bin/sh\nexit 0\n' >"$BATS_TEST_TMPDIR/fake/$cmd"
  done
  printf '#!/bin/sh\nprintf "octo\\t1\\tOcto Cat\\toctocat@example.com\\n"\n' >"$BATS_TEST_TMPDIR/fake/gh"
  printf '#!/bin/sh\n[ "$1" = set ] && echo "$*" >>"%s/sets.log"\nexec "%s/fnox" "$@"\n' "$BATS_TEST_TMPDIR" "$FNOX_DIR" >"$BATS_TEST_TMPDIR/fake/fnox"
  chmod +x "$BATS_TEST_TMPDIR"/fake/*
  export PATH="$BATS_TEST_TMPDIR/fake:$FNOX_DIR:$AGE_DIR:$PATH"

  install -d -m 700 "$HOME/.config/fnox"
  age-keygen -o "$HOME/.config/fnox/age.txt" 2>/dev/null
  cat >"$HOME/.config/fnox/config.toml" <<TOML
default_provider = "age"

[providers.age]
type = "age"
recipients = ["$(age-keygen -y "$HOME/.config/fnox/age.txt")"]
TOML
  printf '%s' 'ghp-token' | fnox set --global GITHUB_TOKEN --provider age
  printf '%s' 'rtk-key' | fnox set --global RTK_ANTHROPIC_API_KEY --provider age
  [[ $1 != preset ]] || printf '%s' 'present' | fnox set --global AGENT_GITHUB_TOKEN --provider age
  : >"$BATS_TEST_TMPDIR/sets.log"

  run --separate-stderr setsid -w "$REPO/tasks/bootstrap" </dev/null
}

@test "agent tokens, no terminal: no prompt, nothing written, bootstrap succeeds" {
  run_bootstrap_without_terminal absent
  [ "$status" -eq 0 ]
  [[ $stderr != *AGENT_* ]]
  ! grep -q AGENT_ "$BATS_TEST_TMPDIR/sets.log"
  [ -z "$(fnox get AGENT_GITHUB_TOKEN 2>/dev/null)" ]
  [ -z "$(fnox get AGENT_GITLAB_TOKEN 2>/dev/null)" ]
}

@test "agent token already set: nothing written for it, value kept" {
  run_bootstrap_without_terminal preset
  [ "$status" -eq 0 ]
  ! grep -q AGENT_GITHUB_TOKEN "$BATS_TEST_TMPDIR/sets.log"
  [ "$(fnox get AGENT_GITHUB_TOKEN)" = present ]
}
