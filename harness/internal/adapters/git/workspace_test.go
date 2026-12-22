package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func execGit(args ...string) (string, error) {
	out, err := exec.CommandContext(context.Background(), "git", args...).CombinedOutput() //nolint:gosec // G204: fixed test arguments
	return string(out), err
}

// workspaceRepo makes a clone of a bare origin with one commit on main.
func workspaceRepo(t *testing.T) (*Workspace, string) {
	t.Helper()
	base := t.TempDir()
	run := func(dir string, args ...string) {
		t.Helper()
		all := append([]string{"-c", "user.email=a@b", "-c", "user.name=a", "-C", dir}, args...)
		if out, err := execGit(all...); err != nil {
			t.Fatalf("git %v: %s: %v", args, out, err)
		}
	}
	origin := filepath.Join(base, "origin.git")
	run(base, "init", "-q", "--bare", "-b", "main", origin)
	work := filepath.Join(base, "work")
	run(base, "clone", "-q", origin, work)
	run(work, "commit", "-q", "--allow-empty", "-m", "init")
	run(work, "push", "-q", "origin", "main")
	return NewWorkspace(work, deviceNamed("")), base
}

func TestWorktreesParsesPathsBranchesAndDirt(t *testing.T) {
	w, base := workspaceRepo(t)
	spaced := filepath.Join(base, "a tree")
	clean := filepath.Join(base, "clean")
	if out, err := execGit("-C", w.dir, "worktree", "add", "-q", "-b", "feat/a", spaced); err != nil {
		t.Fatal(string(out), err)
	}
	if out, err := execGit("-C", w.dir, "worktree", "add", "-q", "-b", "feat/b", clean); err != nil {
		t.Fatal(string(out), err)
	}
	if err := os.WriteFile(filepath.Join(spaced, "x"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	trees, err := w.Worktrees()
	if err != nil {
		t.Fatal(err)
	}
	if len(trees) != 3 {
		t.Fatalf("trees %+v", trees)
	}
	for i, want := range []struct {
		path, branch string
		main, dirty  bool
	}{{w.dir, "main", true, false}, {spaced, "feat/a", false, true}, {clean, "feat/b", false, false}} {
		got := trees[i]
		if got.Path != want.path || got.Branch != want.branch || got.Main != want.main || got.Dirty != want.dirty {
			t.Errorf("tree %d = %+v, want %+v", i, got, want)
		}
	}
}

func TestBranchesRemoteAndDeletions(t *testing.T) {
	w, base := workspaceRepo(t)
	for _, args := range [][]string{
		{"branch", "feat/a"}, {"push", "-q", "origin", "feat/a"}, {"fetch", "-q", "origin"},
	} {
		if out, err := execGit(append([]string{"-C", w.dir}, args...)...); err != nil {
			t.Fatal(string(out), err)
		}
	}
	branches, err := w.Branches()
	if err != nil || len(branches) != 2 || branches[0] != "feat/a" || branches[1] != "main" {
		t.Fatalf("branches %v, %v", branches, err)
	}
	sha, ok, err := w.Remote("feat/a")
	if err != nil || !ok || len(sha) != 40 {
		t.Fatalf("remote %q %v %v", sha, ok, err)
	}
	if _, ok, err := w.Remote("feat/none"); err != nil || ok {
		t.Fatalf("absent remote: %v %v", ok, err)
	}
	if err := w.DeleteRemote("feat/a"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := w.Remote("feat/a"); ok {
		t.Error("remote branch still there")
	}
	if err := w.DeleteBranch("feat/a"); err != nil {
		t.Fatal(err)
	}
	if branches, _ := w.Branches(); len(branches) != 1 {
		t.Errorf("branches after delete: %v", branches)
	}
	tree := filepath.Join(base, "t")
	if out, err := execGit("-C", w.dir, "worktree", "add", "-q", "-b", "b", tree); err != nil {
		t.Fatal(string(out), err)
	}
	if err := os.WriteFile(filepath.Join(tree, "x"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := w.RemoveWorktree(tree); err == nil {
		t.Error("a worktree with an untracked file was removed")
	}
	if err := os.Remove(filepath.Join(tree, "x")); err != nil {
		t.Fatal(err)
	}
	if err := w.RemoveWorktree(tree); err != nil {
		t.Fatal(err)
	}
}

func TestFetchForgetsBranchesOriginDropped(t *testing.T) {
	w, base := workspaceRepo(t)
	for _, args := range [][]string{{"branch", "feat/a"}, {"push", "-q", "origin", "feat/a"}} {
		if out, err := execGit(append([]string{"-C", w.dir}, args...)...); err != nil {
			t.Fatal(string(out), err)
		}
	}
	if out, err := execGit("-C", filepath.Join(base, "origin.git"), "branch", "-D", "feat/a"); err != nil {
		t.Fatal(string(out), err)
	}
	if err := w.Fetch(); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := w.Remote("feat/a"); ok {
		t.Error("stale remote-tracking branch kept")
	}
}

func TestTipIsTheCommitOfALocalBranch(t *testing.T) {
	w, _ := workspaceRepo(t)
	want, err := execGit("-C", w.dir, "rev-parse", "main")
	if err != nil {
		t.Fatal(string(want), err)
	}
	got, err := w.Tip("main")
	if err != nil || got != strings.TrimSpace(string(want)) {
		t.Fatalf("got %q, %v; want %q", got, err, want)
	}
	if _, err := w.Tip("nope"); err == nil {
		t.Fatal("a missing branch has no tip")
	}
}

// deviceNamed is a file-type port whose only character device is the file of that name.
type deviceNamed string

func (d deviceNamed) IsCharDevice(path string) bool { return filepath.Base(path) == string(d) }

func TestWorktreesDeviceOnlyTreeIsClean(t *testing.T) {
	w, base := workspaceRepo(t)
	tree := filepath.Join(base, "decoys")
	if out, err := execGit("-C", w.dir, "worktree", "add", "-q", "-b", "feat/d", tree); err != nil {
		t.Fatal(string(out), err)
	}
	if err := os.WriteFile(filepath.Join(tree, ".mcp.json"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	w.types = deviceNamed(".mcp.json")
	trees, err := w.Worktrees()
	if err != nil {
		t.Fatal(err)
	}
	for _, tr := range trees {
		if tr.Path == tree && tr.Dirty {
			t.Fatal("a tree holding only a decoy is clean")
		}
	}
	if err := os.WriteFile(filepath.Join(tree, "note.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	trees, _ = w.Worktrees()
	for _, tr := range trees {
		if tr.Path == tree && !tr.Dirty {
			t.Fatal("a real untracked file makes the tree dirty")
		}
	}
}
