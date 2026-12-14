#!/usr/bin/env bats
# Acceptance tests of the rtk delegation key kept by `tasks/bootstrap`.
# Criteria: docs/superpowers/specs/2026-12-14-rtk-sans-proxy-design.md.

REPO=$(cd "$BATS_TEST_DIRNAME/../.." && pwd)

setup_file() {
  # Resolved here, with the real mise environment.
  FNOX_DIR=$(dirname "$(cd "$REPO" && mise which fnox 2>/dev/null)")
  AGE_DIR=$(dirname "$(cd "$REPO" && mise which age-keygen 2>/dev/null)")
  export FNOX_DIR AGE_DIR
}

# [RCT-002]
@test "RCT-002 the bootstrap moves the delegation key to its rtk name without a prompt" {
  export HOME=$BATS_TEST_TMPDIR/home
  unset XDG_CONFIG_HOME XDG_DATA_HOME
  mkdir -p "$HOME" "$BATS_TEST_TMPDIR/fake"
  # Every external command the bootstrap calls besides fnox and age-keygen is faked.
  for cmd in docker rtk claude go sudo; do
    printf '#!/bin/sh\nexit 0\n' >"$BATS_TEST_TMPDIR/fake/$cmd"
  done
  printf '#!/bin/sh\nprintf "octo\\t1\\tOcto Cat\\toctocat@example.com\\n"\n' >"$BATS_TEST_TMPDIR/fake/gh"
  chmod +x "$BATS_TEST_TMPDIR"/fake/*
  export PATH="$BATS_TEST_TMPDIR/fake:$FNOX_DIR:$AGE_DIR:$PATH"

  # Workstation state: age key, fnox config, the two old-name secrets.
  install -d -m 700 "$HOME/.config/fnox"
  age-keygen -o "$HOME/.config/fnox/age.txt" 2>/dev/null
  cat >"$HOME/.config/fnox/config.toml" <<TOML
default_provider = "age"

[providers.age]
type = "age"
recipients = ["$(age-keygen -y "$HOME/.config/fnox/age.txt")"]
TOML
  printf '%s' 'sk-ant-value-42' | fnox set --global ANTHROPIC_API_KEY --provider age
  printf '%s' 'ghp-token' | fnox set --global GITHUB_TOKEN --provider age

  # No terminal: stdin is /dev/null and setsid drops the controlling terminal.
  run setsid -w "$REPO/tasks/bootstrap" </dev/null

  run fnox get RTK_ANTHROPIC_API_KEY
  [ "$status" -eq 0 ]
  [ "$output" = "sk-ant-value-42" ]

  # stdout only: fnox reports an absent secret on stderr, which `run` would merge.
  [ -z "$(fnox get ANTHROPIC_API_KEY 2>/dev/null)" ]
}

# [RCT-003]
@test "RCT-003 every Anthropic upstream of the rtk pipelines reads the key the bootstrap stores for rtk" {
  # The bootstrap's rtk-delegation secret: the ensure_secret call whose description names rtk.
  name=$(sed -nE 's/^ensure_secret ([A-Z0-9_]+) ".*rtk.*"$/\1/p' "$REPO/tasks/bootstrap")
  [ -n "$name" ]
  [ "$(wc -l <<<"$name")" -eq 1 ]
  [ "$name" != ANTHROPIC_API_KEY ]

  run python3 -I - "$REPO" "$name" <<'PY'
import sys, tomllib, pathlib
repo, name = pathlib.Path(sys.argv[1]), sys.argv[2]
files = [repo / "rtk/pipeline.toml", *sorted((repo / "rtk/pipelines").rglob("*.toml"))]
seen = 0
for f in files:
    for key, up in tomllib.loads(f.read_text()).get("upstream", {}).items():
        if up.get("provider") == "anthropic":
            seen += 1
            assert up.get("api_key_env") == name, f"{f}: upstream.{key} api_key_env={up.get('api_key_env')!r}, want {name!r}"
assert seen, "no Anthropic upstream found"
PY
  echo "$output"
  [ "$status" -eq 0 ]
}
