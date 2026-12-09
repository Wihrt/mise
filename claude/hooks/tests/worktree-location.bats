#!/usr/bin/env bats
# Acceptance tests WTL-001..004: require-worktree and the location of linked worktrees.
load helpers

# out <json>: raw hook output
out() { "${HARNESS:?set HARNESS to the harness binary}" hook require-worktree <<<"$1"; }
verdict() { decide printf '%s' "$1"; }
reason() { jq -r '.hookSpecificOutput.permissionDecisionReason // ""' <<<"$1"; }

setup_file() {
  W=$BATS_FILE_TMPDIR
  # with origin: a misplaced worktree (beside the clone) and a well-placed one
  git init -q -b main "$W/main"
  git -C "$W/main" -c user.email=a@b -c user.name=a commit -q --allow-empty -m init
  git init -q --bare "$W/origin.git"
  git -C "$W/main" remote add origin "$W/origin.git"
  git -C "$W/main" worktree add -q "$W/misplaced" -b misplaced
  mkdir -p "$W/main/.claude/worktrees"
  git -C "$W/main" worktree add -q "$W/main/.claude/worktrees/good" -b good
  # without origin: a worktree beside the clone
  git init -q -b main "$W/solo"
  git -C "$W/solo" -c user.email=a@b -c user.name=a commit -q --allow-empty -m init
  git -C "$W/solo" worktree add -q "$W/solo-wt" -b solo-wt
}

@test "[WTL-001] edit in a misplaced worktree is denied with the expected path and a git worktree add command" {
  W=$BATS_FILE_TMPDIR
  for tool in Edit Write NotebookEdit; do
    o=$(out "$(file_json "$tool" "$W/misplaced/f.txt" "$W/misplaced")")
    [ "$(verdict "$o")" = deny ] || { echo "$tool: $o"; return 1; }
    r=$(reason "$o")
    [[ "$r" == *"$W/main/.claude/worktrees/"* ]] || { echo "$tool: $r"; return 1; }
    [[ "$r" == *"git worktree add"* ]] || { echo "$tool: $r"; return 1; }
  done
}

@test "[WTL-002] git commit in a misplaced worktree is denied, from it and via git -C" {
  W=$BATS_FILE_TMPDIR
  for j in "$(bash_json "git commit -m x" "$W/misplaced")" "$(bash_json "git -C $W/misplaced commit -m x" "$W/main")"; do
    o=$(out "$j")
    [ "$(verdict "$o")" = deny ] || { echo "$j: $o"; return 1; }
    [[ "$(reason "$o")" == *"$W/main/.claude/worktrees/"* ]] || { echo "$j: $o"; return 1; }
  done
}

@test "[WTL-003] edit and commit are allowed in a worktree under .claude/worktrees" {
  W=$BATS_FILE_TMPDIR/main/.claude/worktrees/good
  [ "$(verdict "$(out "$(file_json Edit "$W/f.txt" "$W")")")" = allow ]
  [ "$(verdict "$(out "$(bash_json "git commit -m x" "$W")")")" = allow ]
}

@test "[WTL-004] without origin, edit and commit are allowed in a worktree beside the clone" {
  W=$BATS_FILE_TMPDIR/solo-wt
  [ "$(verdict "$(out "$(file_json Edit "$W/f.txt" "$W")")")" = allow ]
  [ "$(verdict "$(out "$(bash_json "git commit -m x" "$W")")")" = allow ]
}

@test "[WTL-006] the refusal proposes git worktree move of the misplaced worktree into the main checkout" {
  W=$BATS_FILE_TMPDIR
  o=$(out "$(file_json Edit "$W/misplaced/f.txt" "$W/misplaced")")
  [ "$(verdict "$o")" = deny ] || { echo "$o"; return 1; }
  r=$(reason "$o")
  [[ "$r" == *"git worktree move $W/misplaced $W/main/.claude/worktrees/misplaced"* ]] || { echo "$r"; return 1; }
}
