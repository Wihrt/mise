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
