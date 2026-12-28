#!/usr/bin/env bats
# Acceptance tests of `harness` talking to GitHub through its REST API only, against a throwaway
# repository and a stand-in forge (fake-forge/gh) that refuses anything but `gh api`.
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
  TOP_TREE=$(git rev-parse 'c^{tree}')
  MAIN_BEFORE=$(git rev-parse origin/main)
}

set_pr() { jq --argjson n "$1" "map(if .number == \$n then $2 else . end)" "$GH_STATE/prs.json" >"$GH_STATE/p" && mv "$GH_STATE/p" "$GH_STATE/prs.json"; }
states() { jq -r '[.[].state] | join(" ")' "$GH_STATE/prs.json"; }
origin_main() { git --git-dir "$GH_STATE/origin.git" rev-parse "main$1"; }
has_line() { grep -qF -- "$1" <<<"$output" || {
  echo "missing: $1"
  echo "$output"; return 1
}; }
all_merged() { [ "$(states)" = "MERGED MERGED MERGED" ] || {
  echo "states: $(states)"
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

# [RST-001]
@test "RST-001 a GitHub stack is merged without GraphQL" {
  run harness merge-stack 3
  [ "$status" -eq 0 ] || {
    echo "$output"; return 1
  }
  all_merged
  [ "$(origin_main '^{tree}')" = "$TOP_TREE" ]
  [ "${lines[-1]}" = "PASS" ] || {
    echo "last line: ${lines[-1]}"; return 1
  }
}

# [RST-002]
@test "RST-002 cleanup tidies a merged branch without GraphQL" {
  g switch -q -c feat/done main
  echo "done" >done.txt
  git add done.txt
  g commit -q -m "feat: done"
  g push -q origin feat/done
  local sha
  sha=$(git rev-parse HEAD)
  g switch -q main
  g merge -q --no-ff feat/done -m "Merge pull request #4"
  g push -q origin main
  jq -n --arg sha "$sha" \
    '[{number:4, url:"https://forge/pr/4", headRefName:"feat/done", baseRefName:"main", headRefOid:$sha, state:"MERGED", mergedAt:"2026-12-01T10:00:00Z", isDraft:false}]' \
    >"$GH_STATE/prs.json"
  # positive selectors: both branches exist before the command
  git rev-parse -q --verify refs/heads/feat/done >/dev/null
  git --git-dir "$GH_STATE/origin.git" rev-parse -q --verify refs/heads/feat/done >/dev/null

  run harness cleanup
  if git rev-parse -q --verify refs/heads/feat/done >/dev/null; then
    echo "local branch still there"
    echo "$output"; return 1
  fi
  if git --git-dir "$GH_STATE/origin.git" rev-parse -q --verify refs/heads/feat/done >/dev/null; then
    echo "origin branch still there"
    echo "$output"; return 1
  fi
}

# [RST-005]
@test "RST-005 a running check that ends in success is waited for, then the stack is merged" {
  set_pr 2 '.pending_reads = 3'
  run harness merge-stack 3
  all_merged
}

# [RST-005]
@test "RST-005 a running check that ends in failure stops the stack" {
  set_pr 2 '.pending_reads = 3 | .checks = "fail"'
  run harness merge-stack 3
  has_line "CHECKS FAIL #2"
  none_merged
}

# [RST-005]
@test "RST-005 a check still running at the timeout leaves the stack unmerged" {
  export HARNESS_CHECKS_TIMEOUT=1s
  set_pr 2 '.pending_reads = 1000000'
  run harness merge-stack 3
  has_line "CHECKS UNKNOWN #2"
  none_merged
}

# [RST-006]
@test "RST-006 the URL of another repository is refused" {
  run harness merge-stack https://github.com/someone/elsewhere/pull/3
  [[ "${lines[-1]}" == FAIL* ]] || {
    echo "last line: ${lines[-1]}"; return 1
  }
  [[ "${lines[-1]}" == *"not a pull request of this clone"* ]] || {
    echo "last line: ${lines[-1]}"; return 1
  }
  none_merged
}

# [RST-007]
@test "RST-007 a branch that moved after its check is not merged" {
  set_pr 1 '.push_after_checks = true'
  local before
  before=$(git --git-dir "$GH_STATE/origin.git" rev-parse refs/heads/a)
  run harness merge-stack 3
  # positive selector: the commit did land on the branch of #1
  [ "$(git --git-dir "$GH_STATE/origin.git" rev-parse refs/heads/a)" != "$before" ] || {
    echo "branch a did not move"
    echo "$output"; return 1
  }
  has_line "STOPPED #1"
  none_merged
}

# [RST-008]
@test "RST-008 a pull request blocked by the branch rules is not merged, even by an administrator" {
  set_pr 1 '.mergeable_state = "blocked"'
  run harness merge-stack 3
  has_line "STOPPED #1"
  none_merged
}

# [RST-008]
@test "RST-008 a pull request behind its base is not merged, even by an administrator" {
  set_pr 1 '.mergeable_state = "behind"'
  run harness merge-stack 3
  has_line "STOPPED #1"
  none_merged
}
