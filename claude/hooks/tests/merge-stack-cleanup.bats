#!/usr/bin/env bats
# Acceptance tests of `harness merge-stack` cleaning up its stack, against a throwaway repository
# with a bare origin and a stand-in forge (fake-forge/gh).
# Criteria: docs/superpowers/specs/2026-12-02-harness-cleanup-design.md (CLN-009, CLN-010).

harness() { "${HARNESS:?set HARNESS to the harness binary}" "$@"; }
g() { git -c user.email=a@b -c user.name=a "$@"; }

# A stack feat/a <- feat/b of two open, green pull requests on main, one worktree each.
setup() {
  export GH_STATE=$BATS_TEST_TMPDIR/forge
  export PATH="$BATS_TEST_DIRNAME/fake-forge:$PATH"
  export HARNESS_POLL_INTERVAL=10ms HARNESS_CHECKS_GRACE=0s HARNESS_CHECKS_TIMEOUT=5s
  mkdir -p "$GH_STATE"
  git init -q --bare -b main "$GH_STATE/origin.git"
  W=$BATS_TEST_TMPDIR/work
  git clone -q "$GH_STATE/origin.git" "$W" 2>/dev/null
  cd "$W"
  g commit -q --allow-empty -m init
  g push -q origin main
  local base=main n=0 prs='[]' b
  for b in a b; do
    n=$((n + 1))
    git switch -q -c "feat/$b"
    echo "$b" >"$b.txt"
    git add "$b.txt"
    g commit -q -m "feat: $b"
    g push -q origin "feat/$b"
    prs=$(jq --argjson n "$n" --arg h "feat/$b" --arg base "$base" --arg sha "$(git rev-parse HEAD)" \
      '. + [{number:$n, url:("https://forge/pr/"+($n|tostring)), headRefName:$h, baseRefName:$base, headRefOid:$sha, state:"OPEN", mergedAt:null, isDraft:false, mergeable:"MERGEABLE", checks:"pass", refuse:false}]' <<<"$prs")
    base=feat/$b
  done
  echo "$prs" >"$GH_STATE/prs.json"
  echo pass >"$GH_STATE/main-checks"
  git switch -q main
  for b in a b; do git worktree add -q "$BATS_TEST_TMPDIR/wt-$b" "feat/$b"; done
}

last_line() { [ "${lines[-1]}" = "$1" ] || { echo "last line: ${lines[-1]}"; return 1; }; }
local_branch() { git rev-parse -q --verify "refs/heads/feat/$1" >/dev/null; }
origin_branch() { git --git-dir "$GH_STATE/origin.git" rev-parse -q --verify "refs/heads/feat/$1" >/dev/null; }
listed() { git worktree list --porcelain | grep -qF "wt-$1"; }

# [CLN-009]
@test "CLN-009 merge-stack tidies the stack it merged" {
  run harness merge-stack 2
  [ "$status" -eq 0 ] || { echo "$output"; return 1; }
  last_line "PASS"
  local b
  for b in a b; do
    if [ -e "$BATS_TEST_TMPDIR/wt-$b" ]; then echo "worktree dir of $b still there"; return 1; fi
    if listed "$b"; then echo "worktree entry of $b still listed"; return 1; fi
    if local_branch "$b"; then echo "local branch feat/$b still there"; return 1; fi
    if origin_branch "$b"; then echo "origin branch feat/$b still there"; return 1; fi
  done
  # positive selector: the default branch is still there
  git --git-dir "$GH_STATE/origin.git" rev-parse -q --verify refs/heads/main >/dev/null
}

# [CLN-010]
@test "CLN-010 a failing merge-stack tidies nothing" {
  echo fail >"$GH_STATE/main-checks"
  run harness merge-stack 2
  [ "$status" -eq 1 ] || { echo "$output"; return 1; }
  [[ "${lines[-1]}" == FAIL* ]] || { echo "last line: ${lines[-1]}"; return 1; }
  local b
  for b in a b; do
    [ -d "$BATS_TEST_TMPDIR/wt-$b" ] || { echo "worktree dir of $b gone"; return 1; }
    listed "$b" || { echo "worktree entry of $b not listed"; return 1; }
    local_branch "$b" || { echo "local branch feat/$b gone"; return 1; }
  done
}

# [CLN-012]
@test "CLN-012 a stack aimed at another branch than the default one is tidied nothing and passes" {
  local b
  for b in dev fix; do
    git switch -q -c "$b" "$([ "$b" = dev ] && echo origin/main || echo dev)"
    echo "$b" >"$b.txt"
    git add "$b.txt"
    g commit -q -m "feat: $b"
    g push -q origin "$b"
  done
  jq -n --arg sha "$(git rev-parse fix)" \
    '[{number:1, url:"https://forge/pr/1", headRefName:"fix", baseRefName:"dev", headRefOid:$sha, state:"OPEN", mergedAt:null, isDraft:false, mergeable:"MERGEABLE", checks:"pass", refuse:false}]' \
    >"$GH_STATE/prs.json"
  git switch -q main
  git worktree add -q "$BATS_TEST_TMPDIR/wt-fix" fix

  run harness merge-stack 1
  [ "$(jq -r '.[] | select(.number == 1) | .state' "$GH_STATE/prs.json")" = MERGED ] || { echo "$output"; return 1; }
  [ -d "$BATS_TEST_TMPDIR/wt-fix" ] || { echo "worktree of fix gone"; return 1; }
  listed fix || { echo "worktree entry of fix not listed"; return 1; }
  git rev-parse -q --verify refs/heads/fix >/dev/null || { echo "local branch fix gone"; return 1; }
  last_line "PASS"
}

# [CLN-013]
@test "CLN-013 a stack branch without a local branch has only its remote branch tidied" {
  git worktree remove --force "$BATS_TEST_TMPDIR/wt-a"
  git branch -q -D feat/a

  run harness merge-stack 2
  [ "$(jq -r '.[] | select(.number == 2) | .state' "$GH_STATE/prs.json")" = MERGED ] || { echo "$output"; return 1; }
  if origin_branch a; then echo "origin branch feat/a still there"; echo "$output"; return 1; fi
  last_line "PASS"
}

# [CLN-015]
@test "CLN-015 merge-stack prints a single verdict, the last line" {
  run harness merge-stack 2
  [ "$status" -eq 0 ] || { echo "$output"; return 1; }
  [ "$(printf '%s\n' "$output" | grep -c '^PASS')" -eq 1 ] || { echo "$output"; return 1; }
  last_line "PASS"
}
