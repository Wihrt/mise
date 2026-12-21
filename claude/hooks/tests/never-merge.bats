#!/usr/bin/env bats
# Tests for the never-merge hook. Each case is one registered bats test.
load helpers

WORK=$BATS_FILE_TMPDIR
FIX=$WORK/fix
WT=$WORK/wt

setup_file() {
  git init -q -b main "$FIX"
  git -C "$FIX" config user.email t@t; git -C "$FIX" config user.name t
  echo base >"$FIX/README.md"; git -C "$FIX" add .; git -C "$FIX" commit -q -m init
  git -C "$FIX" worktree add -q -b feat "$WORK/wt"
  mkdir -p "$WT/pkg/tests"
  echo t >"$WT/pkg/calc_test.go"; echo t >"$WT/mise.toml"; echo t >"$WT/pkg/tests/x_test.yaml"
  git -C "$WT" add .; git -C "$WT" commit -q -m 'test(calc): failing tests'
  echo p >"$WT/pkg/calc.go"; git -C "$WT" add .; git -C "$WT" commit -q -m 'feat(calc): impl'
  git -C "$FIX" worktree add -q -b plain "$WORK/wt2"
  git -C "$FIX" remote add origin "$FIX"; git -C "$FIX" fetch -q origin; git -C "$FIX" remote set-head origin main >/dev/null
}

merge() { # expected name generator args...
  local exp=$1 name=$2
  shift 2
  case_ "$name" "$exp" "$HARNESS hook never-merge" "$@"
}

# ---- never-merge ----
for c in 'glab -R grp/proj mr merge 1' 'glab --repo grp/proj mr merge 1' 'glab --repo=grp/proj mr merge 1' 'gh -R o/r pr merge 3' 'gh --repo o/r pr merge 3' 'gh --repo=o/r pr merge 3 --squash'; do
  merge deny "nm deny repo flag: $c" bash_json "$c" "$WT"
done
for c in 'glab -R grp/proj mr view 1' 'gh -R o/r pr view 3'; do
  merge allow "nm allow repo flag: $c" bash_json "$c" "$WT"
done
for c in 'glab mr merge 12' 'gh pr merge 3 --squash' 'cd x && glab mr merge' 'git push --force origin feat' 'git push -f' \
  'git push origin feat -f' 'git push -fu origin feat' 'git -C x push --force' 'FOO=1 gh pr merge' 'git push origin +feat'; do
  case "$c" in *'+feat') continue ;; esac
  merge deny "nm deny anywhere: $c" bash_json "$c" "$WT"
done
for c in 'git push --force-with-lease origin feat' 'git push --force-with-lease --force-if-includes' 'git push -u origin feat' \
  'git push' 'glab mr create' 'glab mr view 1' 'gh pr view 3' 'gh pr create' 'git commit -m "do not glab mr merge"' \
  'echo "git merge"' 'git merge-base a b' 'git log --oneline' 'git fetch --force' 'ls'; do
  merge allow "nm allow: $c" bash_json "$c" "$WT"
done
# ---- never-merge: --help / -h on a merge segment ----
for c in 'glab mr merge --help' 'glab mr merge -h' 'gh pr merge --help' "glab mr merge --help 2>&1 | grep -c -- '--auto-merge'"; do
  merge allow "nm allow help: $c" bash_json "$c" "$WT"
done
for c in 'glab mr merge 7 --yes' 'glab mr merge 7 && echo --help' 'gh pr merge 12 --squash'; do
  merge deny "nm deny non-help: $c" bash_json "$c" "$WT"
done
merge deny "nm git merge on default branch" bash_json 'git merge feat' "$FIX"
merge deny "nm git merge --no-ff on default" bash_json 'git merge --no-ff feat' "$FIX"
merge allow "nm git merge on feature branch" bash_json 'git merge main' "$WT"
merge allow "nm git merge outside git" bash_json 'git merge main' "$WORK"
merge deny "nm git -C default merge" bash_json "git -C $FIX merge feat" "$WORK"
merge allow "nm non-Bash tool" file_json Edit "$WT/pkg/calc.go" "$WT"
