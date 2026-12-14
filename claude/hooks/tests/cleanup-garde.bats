#!/usr/bin/env bats
# Acceptance tests of the guards of `harness cleanup` on GitHub, against a throwaway repository with a
# bare origin and a stand-in forge (fake-forge/gh).
# Criteria: docs/superpowers/specs/2026-12-02-harness-cleanup-design.md (CLN-003 to CLN-007).

harness() { "${HARNESS:?set HARNESS to the harness binary}" "$@"; }
g() { git -c user.email=a@b -c user.name=a "$@"; }

setup() {
  export GH_STATE=$BATS_TEST_TMPDIR/forge
  export PATH="$BATS_TEST_DIRNAME/fake-forge:$PATH"
  mkdir -p "$GH_STATE"
  git init -q --bare -b main "$GH_STATE/origin.git"
  W=$BATS_TEST_TMPDIR/work
  git clone -q "$GH_STATE/origin.git" "$W" 2>/dev/null
  cd "$W"
  g commit -q --allow-empty -m init
  g push -q origin main
  echo pass >"$GH_STATE/main-checks"
  echo '[]' >"$GH_STATE/prs.json"
}

# branch_with_worktree <branch>: a pushed branch with one commit and a clean worktree.
branch_with_worktree() {
  g switch -q -c "$1" ${2:+"$2"}
  echo "$1" >"${1#*/}.txt"
  git add "${1#*/}.txt"
  g commit -q -m "feat: $1"
  g push -q origin "$1"
  g switch -q main
  git worktree add -q "$BATS_TEST_TMPDIR/wt-${1#*/}" "$1"
}

# add_pr <number> <branch> <state> [merged] [base]: a request of the fake forge whose head is the tip of the branch.
add_pr() {
  jq --argjson n "$1" --arg h "$2" --arg s "$3" --arg sha "$(git rev-parse "$2")" --arg m "${4:-}" --arg b "${5:-main}" \
    '. + [{number:$n, url:("https://forge/pr/"+($n|tostring)), headRefName:$h, baseRefName:$b, headRefOid:$sha, state:$s, mergedAt:(if $m == "" then null else $m end), isDraft:false}]' \
    "$GH_STATE/prs.json" >"$GH_STATE/p" && mv "$GH_STATE/p" "$GH_STATE/prs.json"
}

assert_gone() {
  [ ! -e "$BATS_TEST_TMPDIR/wt-$1" ] || { echo "worktree dir of $1 still there"; return 1; }
  ! git worktree list --porcelain | grep -qF "wt-$1" || { echo "worktree entry of $1 still listed"; return 1; }
  ! git rev-parse -q --verify "refs/heads/feat/$1" >/dev/null || { echo "local branch feat/$1 still there"; return 1; }
  ! git --git-dir "$GH_STATE/origin.git" rev-parse -q --verify "refs/heads/feat/$1" >/dev/null || { echo "origin branch feat/$1 still there"; return 1; }
}

assert_kept() {
  [ -d "$BATS_TEST_TMPDIR/wt-$1" ] || { echo "worktree dir of $1 gone"; return 1; }
  git worktree list --porcelain | grep -qF "wt-$1" || { echo "worktree entry of $1 not listed"; return 1; }
  git rev-parse -q --verify "refs/heads/feat/$1" >/dev/null || { echo "local branch feat/$1 gone"; return 1; }
  git --git-dir "$GH_STATE/origin.git" rev-parse -q --verify "refs/heads/feat/$1" >/dev/null || { echo "origin branch feat/$1 gone"; return 1; }
}

# merged_a: feat/a with a worktree, merged into main (CLN-001 situation).
merged_a() {
  branch_with_worktree feat/a
  g merge -q --no-ff feat/a -m "Merge pull request #1"
  g push -q origin main
  add_pr 1 feat/a MERGED 2026-12-01T10:00:00Z
}

# [CLN-003]
@test "CLN-003 code merged into a branch that did not reach the default branch is kept, and the command fails" {
  branch_with_worktree feat/a
  branch_with_worktree feat/b feat/a
  g merge -q --squash feat/a
  g commit -q -m "feat: a (#1)"
  g push -q origin main
  add_pr 1 feat/a MERGED 2026-12-01T10:00:00Z
  add_pr 2 feat/b MERGED 2026-12-01T11:00:00Z feat/a

  run harness cleanup
  [ "$status" -eq 1 ] || { echo "status $status"; echo "$output"; return 1; }
  assert_kept b
  echo "$output" | grep -E 'NOT LANDED.*#2' >/dev/null || { echo "$output"; return 1; }
}

# [CLN-004]
@test "CLN-004 a remote branch that moved after the merged head is kept" {
  merged_a
  g clone -q "$GH_STATE/origin.git" "$BATS_TEST_TMPDIR/other" 2>/dev/null
  g -C "$BATS_TEST_TMPDIR/other" switch -q feat/a
  g -C "$BATS_TEST_TMPDIR/other" commit -q --allow-empty -m "after the merged head"
  g -C "$BATS_TEST_TMPDIR/other" push -q origin feat/a
  before=$(git --git-dir "$GH_STATE/origin.git" rev-parse refs/heads/feat/a)
  [ "$before" != "$(git rev-parse feat/a)" ] || { echo "remote did not move"; return 1; }

  run harness cleanup
  echo "$output" | grep -E 'KEPT.*feat/a' >/dev/null || { echo "$output"; return 1; }
  [ "$(git --git-dir "$GH_STATE/origin.git" rev-parse -q --verify refs/heads/feat/a)" = "$before" ] || { echo "origin feat/a tip changed or branch gone"; return 1; }
}

# [CLN-005]
@test "CLN-005 a modified worktree is kept" {
  merged_a
  echo changed >>"$BATS_TEST_TMPDIR/wt-a/a.txt"

  run harness cleanup
  [ "$status" -eq 0 ] || { echo "$output"; return 1; }
  assert_kept a
  grep -q changed "$BATS_TEST_TMPDIR/wt-a/a.txt" || { echo "modified file lost"; return 1; }
  echo "$output" | grep -E 'KEPT.*wt-a' >/dev/null || { echo "$output"; return 1; }
}

# [CLN-006]
@test "CLN-006 local commits after the merged head are kept" {
  merged_a
  g -C "$BATS_TEST_TMPDIR/wt-a" commit -q --allow-empty -m "local after merge"
  tip=$(git rev-parse feat/a)

  run harness cleanup
  [ "$(git rev-parse -q --verify refs/heads/feat/a)" = "$tip" ] || { echo "local feat/a gone or moved"; echo "$output"; return 1; }
  [ -d "$BATS_TEST_TMPDIR/wt-a" ] || { echo "worktree gone"; return 1; }
  git worktree list --porcelain | grep -qF "wt-a" || { echo "worktree entry gone"; return 1; }
  echo "$output" | grep -E 'KEPT.*feat/a' >/dev/null || { echo "$output"; return 1; }
}

# [CLN-007]
@test "CLN-007 the worktree where the command runs is kept" {
  merged_a
  cd "$BATS_TEST_TMPDIR/wt-a"

  run harness cleanup
  [ -d "$BATS_TEST_TMPDIR/wt-a" ] || { echo "worktree gone"; echo "$output"; return 1; }
  echo "$output" | grep -E 'KEPT.*wt-a' >/dev/null || { echo "$output"; return 1; }
}
