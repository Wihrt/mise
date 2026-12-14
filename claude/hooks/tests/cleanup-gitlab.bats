#!/usr/bin/env bats
# Acceptance tests of `harness cleanup` on GitLab, against a throwaway repository whose origin is
# on forge.example.test and a stand-in forge (fake-forge/glab).
# Criteria: docs/superpowers/specs/2026-12-02-harness-cleanup-design.md (CLN-011).

harness() { "${HARNESS:?set HARNESS to the harness binary}" "$@"; }
g() { git -c user.email=a@b -c user.name=a "$@"; }

setup() {
  export GL_STATE=$BATS_TEST_TMPDIR/forge
  export PATH="$BATS_TEST_DIRNAME/fake-forge:$PATH"
  export GIT_SSH_COMMAND="$BATS_TEST_DIRNAME/fake-forge/ssh-wrapper/ssh"
  export CLAUDE_LOCAL_DIR=$BATS_TEST_TMPDIR/local
  mkdir -p "$GL_STATE" "$CLAUDE_LOCAL_DIR"
  printf 'forge.example.test glab\n' >"$CLAUDE_LOCAL_DIR/forges"
  : >"$GL_STATE/calls.jsonl"
  git init -q --bare -b main "$GL_STATE/origin.git"
  W=$BATS_TEST_TMPDIR/work
  git clone -q "$GL_STATE/origin.git" "$W" 2>/dev/null
  cd "$W"
  g commit -q --allow-empty -m init
  g push -q origin main
  echo pass >"$GL_STATE/main-checks"
  echo '[]' >"$GL_STATE/mrs.json"
}

# [CLN-011]
@test "CLN-011 on GitLab, a source branch already deleted from origin is not an error" {
  g switch -q -c feat/a
  echo a >a.txt
  git add a.txt
  g commit -q -m "feat: feat/a"
  g push -q origin feat/a
  g switch -q main
  git worktree add -q "$BATS_TEST_TMPDIR/wt-a" feat/a
  g merge -q --no-ff feat/a -m "Merge branch feat/a"
  g push -q origin main
  jq --arg sha "$(git rev-parse feat/a)" \
    '. + [{iid:1, web_url:"https://forge.example.test/grp/proj/-/merge_requests/1", source_branch:"feat/a", target_branch:"main", sha:$sha, state:"merged", merged_at:"2026-12-01T10:00:00Z", draft:false}]' \
    "$GL_STATE/mrs.json" >"$GL_STATE/p" && mv "$GL_STATE/p" "$GL_STATE/mrs.json"
  # What merge-stack does on GitLab: the source branch is removed from origin.
  git --git-dir "$GL_STATE/origin.git" update-ref -d refs/heads/feat/a
  git remote set-url origin git@forge.example.test:grp/proj.git

  run harness cleanup
  [ "$status" -eq 0 ] || { echo "$output"; return 1; }
  [ ! -e "$BATS_TEST_TMPDIR/wt-a" ] || { echo "worktree dir of feat/a still there"; return 1; }
  if git worktree list --porcelain | grep -qF "wt-a"; then echo "worktree entry still listed"; return 1; fi
  if git rev-parse -q --verify refs/heads/feat/a >/dev/null; then echo "local branch feat/a still there"; return 1; fi
  git rev-parse -q --verify refs/heads/main >/dev/null || { echo "main vanished"; return 1; }
}
