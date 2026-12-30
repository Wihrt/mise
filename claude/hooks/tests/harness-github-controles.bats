#!/usr/bin/env bats
# Acceptance tests of the verdict `harness merge-stack` draws from the check runs and commit statuses
# of a GitHub pull request, against a throwaway repository and a stand-in forge (fake-forge/gh).
# Criteria: docs/superpowers/specs/2026-12-28-harness-github-rest-design.md.

harness() { "${HARNESS:?set HARNESS to the harness binary}" "$@"; }
g() { git -c user.email=a@b -c user.name=a "$@"; }

# A stack a <- b <- c of three open, green pull requests on main.
setup() {
  export GH_STATE=$BATS_TEST_TMPDIR/forge
  export PATH="$BATS_TEST_DIRNAME/fake-forge:$PATH"
  export HARNESS_POLL_INTERVAL=10ms HARNESS_CHECKS_GRACE=0s HARNESS_CHECKS_TIMEOUT=5s
  mkdir -p "$GH_STATE"
  git init -q --bare -b main "$GH_STATE/origin.git"
  W=$BATS_TEST_TMPDIR/work
  git clone -q "$GH_STATE/origin.git" "$W" 2>/dev/null
  cd "$W" || return 1
  g commit -q --allow-empty -m init
  g push -q origin main
  local base=main n=0 prs='[]' b
  for b in a b c; do
    n=$((n + 1))
    git switch -q -c "$b"
    echo "$b" >"$b.txt"
    git add "$b.txt"
    g commit -q -m "feat: $b"
    g push -q origin "$b"
    prs=$(jq --argjson n "$n" --arg h "$b" --arg base "$base" --arg sha "$(git rev-parse HEAD)" \
      '. + [{number:$n, url:("https://forge/pr/"+($n|tostring)), headRefName:$h, baseRefName:$base, headRefOid:$sha, state:"OPEN", mergedAt:null, isDraft:false, mergeable:"MERGEABLE", checks:"pass", refuse:false}]' <<<"$prs")
    base=$b
  done
  echo "$prs" >"$GH_STATE/prs.json"
  echo pass >"$GH_STATE/main-checks"
  MAIN_BEFORE=$(git rev-parse origin/main)
}

set_pr() { jq --argjson n "$1" "map(if .number == \$n then $2 else . end)" "$GH_STATE/prs.json" >"$GH_STATE/p" && mv "$GH_STATE/p" "$GH_STATE/prs.json"; }
states() { jq -r '[.[].state] | join(" ")' "$GH_STATE/prs.json"; }
origin_main() { git --git-dir "$GH_STATE/origin.git" rev-parse "main$1"; }
has_line() { grep -qF -- "$1" <<<"$output" || {
  echo "missing: $1"
  echo "$output"; return 1
}; }
none_merged() {
  [ "$(states)" = "OPEN OPEN OPEN" ] || {
    echo "states: $(states)"
    echo "$output"; return 1
  }
  [ "$(origin_main '')" = "$MAIN_BEFORE" ] || {
    echo "main has moved"
    echo "$output"; return 1
  }
}

# run_of <name> <app> <conclusion> <started_at>: one completed check run.
run_of() { jq -cn --arg n "$1" --arg a "$2" --arg c "$3" --arg t "$4" '{name:$n, app:$a, status:"completed", conclusion:$c, started_at:$t}'; }

# [RST-003]
@test "RST-003 a cancelled check replayed to success does not block the stack" {
  # the five runs of Wihrt/software-factory #11, commit 2cef167
  local runs
  runs=$(jq -cs . <<<"$(
    run_of check github-actions cancelled 2026-12-25T18:09:15Z
    run_of check github-actions success 2026-12-25T18:12:44Z
    run_of publish github-actions cancelled 2026-12-25T18:09:16Z
    run_of publish github-actions skipped 2026-12-25T18:38:31Z
    run_of 'GitGuardian Security Checks' gitguardian success 2026-12-25T18:09:14Z
  )")
  set_pr 2 ".runs = $runs"
  run harness merge-stack --dry-run 3
  [ "${lines[-1]}" = "PASS nothing merged (dry run)" ] || {
    echo "$output"; return 1
  }
}

# [RST-004]
@test "RST-004 a commit status in failure blocks the stack" {
  set_pr 2 '.statuses = [{context:"ci/external", state:"failure"}]'
  run harness merge-stack 3
  has_line "CHECKS FAIL #2"
  none_merged
}

# [RST-009]
@test "RST-009 a cancelled check without a later run blocks the stack" {
  set_pr 2 ".runs = [$(run_of check github-actions cancelled 2026-12-25T18:09:15Z)]"
  run harness merge-stack 3
  has_line "CHECKS FAIL #2"
  none_merged
}

# [RST-009]
@test "RST-009 a failed check followed by a successful one of the same name blocks the stack" {
  set_pr 2 ".runs = [$(run_of check github-actions failure 2026-12-25T18:09:15Z), $(run_of check github-actions success 2026-12-25T18:12:44Z)]"
  run harness merge-stack 3
  has_line "CHECKS FAIL #2"
  none_merged
}

# [RST-010]
@test "RST-010 a successful check of another event does not replace a cancelled one" {
  local cancelled dispatched
  cancelled=$(run_of check github-actions cancelled 2026-12-25T18:09:15Z | jq -c '.event = "pull_request"')
  dispatched=$(run_of check github-actions success 2026-12-25T18:12:44Z | jq -c '.event = "workflow_dispatch"')
  set_pr 2 ".runs = [$cancelled, $dispatched]"
  run harness merge-stack 3
  has_line "CHECKS FAIL #2"
  none_merged
}
