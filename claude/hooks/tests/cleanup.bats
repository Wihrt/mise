#!/usr/bin/env bats
# Acceptance tests of `harness cleanup` on GitHub, against a throwaway repository with a
# bare origin and a stand-in forge (fake-forge/gh).
# Criteria: docs/superpowers/specs/2026-12-02-harness-cleanup-design.md (CLN-001, CLN-002, CLN-008).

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
  g switch -q -c "$1"
  echo "$1" >"${1#*/}.txt"
  git add "${1#*/}.txt"
  g commit -q -m "feat: $1"
  g push -q origin "$1"
  g switch -q main
  git worktree add -q "$BATS_TEST_TMPDIR/wt-${1#*/}" "$1"
}

# add_pr <number> <branch> <state> [merged]: a request of the fake forge whose head is the tip of the branch.
add_pr() {
  jq --argjson n "$1" --arg h "$2" --arg s "$3" --arg sha "$(git rev-parse "$2")" --arg m "${4:-}" \
    '. + [{number:$n, url:("https://forge/pr/"+($n|tostring)), headRefName:$h, baseRefName:"main", headRefOid:$sha, state:$s, mergedAt:(if $m == "" then null else $m end), isDraft:false}]' \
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

# [CLN-001]
@test "CLN-001 a pull request merged into the default branch is cleaned up entirely" {
  branch_with_worktree feat/a
  g merge -q --no-ff feat/a -m "Merge pull request #1"
  g push -q origin main
  add_pr 1 feat/a MERGED 2026-12-01T10:00:00Z

  run harness cleanup
  [ "$status" -eq 0 ] || { echo "$output"; return 1; }
  assert_gone a
}

# [CLN-002]
@test "CLN-002 a pull request merged by squash is recognised" {
  branch_with_worktree feat/a
  g merge -q --squash feat/a
  g commit -q -m "feat: a (#1)"
  g push -q origin main
  if git merge-base --is-ancestor feat/a main; then echo "feat/a is an ancestor of main: not a squash"; return 1; fi
  add_pr 1 feat/a MERGED 2026-12-01T10:00:00Z

  run harness cleanup
  [ "$status" -eq 0 ] || { echo "$output"; return 1; }
  assert_gone a
}

# [CLN-008]
@test "CLN-008 a branch without a merged pull request is left alone" {
  branch_with_worktree feat/c
  branch_with_worktree feat/d
  add_pr 2 feat/c OPEN

  run harness cleanup
  [ "$status" -eq 0 ] || { echo "$output"; return 1; }
  assert_kept c
  assert_kept d
}

# [CLN-014]
@test "CLN-014 an orphan worktree does not block the cleanup" {
  branch_with_worktree feat/a
  g merge -q --no-ff feat/a -m "Merge pull request #1"
  g push -q origin main
  add_pr 1 feat/a MERGED 2026-12-01T10:00:00Z
  branch_with_worktree feat/o
  rm -rf "$BATS_TEST_TMPDIR/wt-o"
  # positive selector: the orphan is listed prunable
  git worktree list --porcelain | grep -q '^prunable' || { echo "no prunable worktree"; return 1; }

  run harness cleanup
  [ "$status" -eq 0 ] || { echo "$output"; return 1; }
  assert_gone a
}
