package acceptance

import (
	"path/filepath"
	"strings"
	"testing"
)

// worktreeRepo is a repository with a linked worktree under <clone>/.claude/worktrees/<name>.
func worktreeRepo(t *testing.T) (clone, worktree string) {
	t.Helper()
	r := newRepo(t)
	r.commit(files{"README.md": "x\n"}, "chore: init")
	worktree = filepath.Join(r.dir, ".claude", "worktrees", "feat")
	r.sh("git", "worktree", "add", "-q", "-b", "feat", worktree)
	return r.dir, worktree
}

// [HFP-001]
func TestHFP001_ACommitAfterACdToAWorktreePasses(t *testing.T) {
	clone, worktree := worktreeRepo(t)

	code, out, errOut := hookRun(t, clone, "require-worktree", bashInput(t, clone, `cd `+worktree+` && git commit -m "fix: x"`))

	if got := decision(code, out); got != "allow" {
		t.Errorf("decision = %s, want allow\nstdout: %s\nstderr: %s", got, out, errOut)
	}
}

// [HFP-002]
func TestHFP002_ACommitAfterACdToTheCloneIsStillRefused(t *testing.T) {
	clone, worktree := worktreeRepo(t)

	code, out, errOut := hookRun(t, worktree, "require-worktree", bashInput(t, worktree, `cd `+clone+` && git commit -m "fix: x"`))

	if got := decision(code, out); got != "deny" {
		t.Fatalf("decision = %s, want deny\nstdout: %s\nstderr: %s", got, out, errOut)
	}
	if !strings.Contains(out+errOut, clone) {
		t.Errorf("the refusal does not name the main clone %s:\n%s%s", clone, out, errOut)
	}
}
