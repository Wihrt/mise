#!/usr/bin/env bats
# Acceptance test of `harness merge-stack` run again on a stack that is already merged,
# against a throwaway repository with a bare origin and a stand-in forge (fake-forge/gh).
# Criteria: docs/superpowers/specs/2026-12-08-fusion-sans-casse-design.md (FSC-003).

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

# #1 (a -> main) and #2 (b -> a) are both merged on the forge.
# [FSC-003]
@test "FSC-003 merge-stack on an already merged stack passes with nothing to merge" {
  jq 'map(.state = "MERGED" | .mergedAt = "2026-12-02T10:00:00Z")' "$GH_STATE/prs.json" >"$GH_STATE/prs.tmp"
  mv "$GH_STATE/prs.tmp" "$GH_STATE/prs.json"
  run harness merge-stack 2
  [ "$status" -eq 0 ] || { echo "$output"; return 1; }
  [[ $output == *"ALREADY MERGED #2"* ]] || { echo "$output"; return 1; }
  [[ $output != *"NOT OPEN"* ]] || { echo "$output"; return 1; }
  [[ $output != *"OUTDATED"* ]] || { echo "$output"; return 1; }
  [ "${lines[-1]}" = "PASS nothing to merge" ] || { echo "last line: ${lines[-1]}"; return 1; }
}
