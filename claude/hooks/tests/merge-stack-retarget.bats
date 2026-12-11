#!/usr/bin/env bats
# Acceptance tests of `harness merge-stack` leaving open pull requests based on the stack alone,
# against a throwaway repository with a bare origin and a stand-in forge (fake-forge/gh).
# The fake refuses to edit a pull request whose base branch no longer exists (as GitHub closes it),
# so a retarget made after the deletion of the branch fails.
# Criteria: docs/superpowers/specs/2026-12-08-fusion-sans-casse-design.md (FSC-001, FSC-002).

harness() { "${HARNESS:?set HARNESS to the harness binary}" "$@"; }
g() { git -c user.email=a@b -c user.name=a "$@"; }

# #1 (a -> main), ready to merge; #2 (b -> a), open and outside the stack.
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
  git switch -q main
}

last_line() { [ "${lines[-1]}" = "$1" ] || { echo "last line: ${lines[-1]}"; return 1; }; }
origin_branch() { git --git-dir "$GH_STATE/origin.git" rev-parse -q --verify "refs/heads/$1" >/dev/null; }

# [FSC-001]
@test "FSC-001 merge-stack retargets an open pull request based on the merged branch before deleting it" {
  run harness merge-stack 1
  [ "$status" -eq 0 ] || { echo "$output"; return 1; }
  [[ $output == *"RETARGETED #2 -> main"* ]] || { echo "$output"; return 1; }
  [ "$(jq -r '.[] | select(.number == 2) | .baseRefName' "$GH_STATE/prs.json")" = main ]
  if origin_branch a; then echo "origin branch a still there"; return 1; fi
  # positive selector: the other branch is untouched, so the check above can fail
  origin_branch b
  last_line "PASS"
}

# [FSC-002]
@test "FSC-002 a refused retarget keeps the remote branch" {
  export GH_FAKE_EDIT_FAIL=1
  run harness merge-stack 1
  origin_branch a || { echo "$output"; return 1; }
  [[ $output == *"KEPT remote a"* ]] || { echo "$output"; return 1; }
}
