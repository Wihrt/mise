package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestToplevel(t *testing.T) {
	repo, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	initCmd := exec.CommandContext(context.Background(), "git", "-C", repo, "init", "-q") //nolint:gosec // G204: fixed test arguments
	if out, err := initCmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	sub := filepath.Join(repo, "a", "b")
	if err := os.MkdirAll(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{repo, sub} {
		if top, ok := NewRepo().Toplevel(dir); !ok || top != repo {
			t.Errorf("Toplevel(%s) = %q, %v; want %q", dir, top, ok, repo)
		}
	}
	if top, ok := NewRepo().Toplevel(filepath.Join(repo, "missing")); ok || top != "" {
		t.Errorf("a missing directory is no repository: %q, %v", top, ok)
	}
}

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	full := append([]string{"-C", dir, "-c", "user.email=a@b", "-c", "user.name=a"}, args...)
	if out, err := exec.CommandContext(context.Background(), "git", full...).CombinedOutput(); err != nil { //nolint:gosec // G204: fixed test arguments
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestWorktreeHome(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mainDir := filepath.Join(root, "main")
	gitIn(t, root, "init", "-q", "-b", "main", mainDir)
	gitIn(t, mainDir, "commit", "-q", "--allow-empty", "-m", "init")
	home := filepath.Join(mainDir, ".claude", "worktrees")
	if err := os.MkdirAll(home, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(mainDir, ".claude", "worktrees-old"), 0o750); err != nil {
		t.Fatal(err)
	}
	beside := filepath.Join(root, "beside")
	good := filepath.Join(home, "x")
	old := filepath.Join(mainDir, ".claude", "worktrees-old", "x")
	gitIn(t, mainDir, "worktree", "add", "-q", beside, "-b", "beside")
	gitIn(t, mainDir, "worktree", "add", "-q", good, "-b", "good")
	gitIn(t, mainDir, "worktree", "add", "-q", old, "-b", "old")
	link := filepath.Join(root, "link")
	if err := os.Symlink(mainDir, link); err != nil {
		t.Fatal(err)
	}

	if h, _, bad := NewRepo().WorktreeHome(beside); bad || h != "" {
		t.Errorf("no origin: got %q, %v", h, bad)
	}
	gitIn(t, mainDir, "remote", "add", "origin", filepath.Join(root, "origin.git"))

	tests := []struct {
		name string
		dir  string
		home string
		root string
		bad  bool
	}{
		{"beside the clone", beside, home, beside, true},
		{"under the home", good, home, good, false},
		{"under a sibling of the home", old, home, old, true},
		{"main checkout", mainDir, "", "", false},
		{"outside git", root, "", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if h, r, bad := NewRepo().WorktreeHome(tt.dir); h != tt.home || r != tt.root || bad != tt.bad {
				t.Errorf("WorktreeHome(%s) = %q, %q, %v; want %q, %q, %v", tt.dir, h, r, bad, tt.home, tt.root, tt.bad)
			}
		})
	}
	if h, _, bad := NewRepo().WorktreeHome(filepath.Join(link, ".claude", "worktrees", "x")); h != home || bad {
		t.Errorf("through a symlink: got %q, %v", h, bad)
	}
}

func TestChangedFiles(t *testing.T) {
	repo := t.TempDir()
	gitIn(t, repo, "init", "-q", "-b", "main")
	if err := os.MkdirAll(filepath.Join(repo, "sub"), 0o750); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"a.txt", "sub/b.txt"} {
		if err := os.WriteFile(filepath.Join(repo, f), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	gitIn(t, repo, "add", "a.txt")
	gitIn(t, repo, "commit", "-q", "-m", "base")
	gitIn(t, repo, "tag", "base")
	gitIn(t, repo, "add", "sub/b.txt")
	gitIn(t, repo, "commit", "-q", "-m", "change")
	got, err := NewRepo().ChangedFiles(filepath.Join(repo, "sub"), "base")
	if err != nil || len(got) != 1 || got[0] != "b.txt" {
		t.Errorf("ChangedFiles = %v, %v; want [b.txt] relative to the directory", got, err)
	}
}

func TestChangedFilesRejectsNonAncestor(t *testing.T) {
	repo := t.TempDir()
	gitIn(t, repo, "init", "-q", "-b", "main")
	gitIn(t, repo, "commit", "-q", "--allow-empty", "-m", "base")
	gitIn(t, repo, "checkout", "-q", "-b", "other")
	gitIn(t, repo, "commit", "-q", "--allow-empty", "-m", "other")
	gitIn(t, repo, "checkout", "-q", "main")
	gitIn(t, repo, "commit", "-q", "--allow-empty", "-m", "main")
	if _, err := NewRepo().ChangedFiles(repo, "other"); err == nil {
		t.Error("want an error for a base that is not an ancestor")
	}
	if _, err := NewRepo().ChangedFiles(repo, "unknown"); err == nil {
		t.Error("want an error for an unknown base")
	}
}

func TestTrackedFiles(t *testing.T) {
	repo := t.TempDir()
	gitIn(t, repo, "init", "-q", "-b", "main")
	if err := os.MkdirAll(filepath.Join(repo, "sub"), 0o750); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"a.txt", "sub/b c.txt", "untracked.txt"} {
		if err := os.WriteFile(filepath.Join(repo, f), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	gitIn(t, repo, "add", "a.txt", "sub/b c.txt")
	got, err := NewRepo().TrackedFiles(repo)
	if err != nil || len(got) != 2 || got[0] != "a.txt" || got[1] != "sub/b c.txt" {
		t.Errorf("TrackedFiles = %q, %v; want [a.txt sub/b c.txt]", got, err)
	}
	got, err = NewRepo().TrackedFiles(filepath.Join(repo, "sub"))
	if err != nil || len(got) != 1 || got[0] != "b c.txt" {
		t.Errorf("TrackedFiles(sub) = %q, %v; want [b c.txt] relative to the directory", got, err)
	}
}

func TestTrackedFilesOutsideARepository(t *testing.T) {
	if _, err := NewRepo().TrackedFiles(t.TempDir()); err == nil {
		t.Error("want an error outside a git repository")
	}
}

func TestRunnerIgnoresReplaceRefs(t *testing.T) {
	dir := t.TempDir()
	r := NewRunner()
	git := func(args ...string) string {
		t.Helper()
		code, out := r.Run(dir, append([]string{"-c", "user.name=a", "-c", "user.email=a@b", "-c", "commit.gpgsign=false"}, args...)...)
		if code != 0 {
			t.Fatalf("git %v: exit %d", args, code)
		}
		return strings.TrimSpace(out)
	}
	git("init", "-q")
	git("commit", "-q", "--allow-empty", "-m", "first")
	first := git("rev-parse", "HEAD")
	git("commit", "-q", "--allow-empty", "-m", "second")
	git("replace", first, "HEAD")
	if got := git("log", "-1", "--format=%s", first); got != "first" {
		t.Errorf("subject %q: the replacement was read", got)
	}
}

// What a test can write under .git after the commits are frozen rewrites no history and runs no hook.
func TestRunnerReadsHistoryAsStored(t *testing.T) {
	// A GIT_CONFIG of the caller is kept.
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "user.name")
	t.Setenv("GIT_CONFIG_VALUE_0", "kept")
	dir := t.TempDir()
	r := NewRunner()
	git := func(args ...string) string {
		t.Helper()
		code, out := r.Run(dir, append([]string{"-c", "user.email=a@b", "-c", "commit.gpgsign=false"}, args...)...)
		if code != 0 {
			t.Fatalf("git %v: exit %d", args, code)
		}
		return strings.TrimSpace(out)
	}
	git("init", "-q")
	git("commit", "-q", "--allow-empty", "-m", "first")
	first := git("rev-parse", "HEAD")
	git("commit", "-q", "--allow-empty", "-m", "second")
	git("commit", "-q", "--allow-empty", "-m", "third")
	head := git("rev-parse", "HEAD")
	if got := git("log", "-1", "--format=%an"); got != "kept" {
		t.Errorf("author %q", got)
	}
	for name, want := range map[string]string{"core.commitGraph": "false", "core.fsmonitor": "false", "core.hooksPath": "/dev/null"} {
		if got := git("config", "--get", name); got != want {
			t.Errorf("%s = %q", name, got)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "info", "grafts"), []byte(head+" "+first+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := git("rev-list", "--count", first+".."+head); got != "2" {
		t.Errorf("%s commits: the graft was read", got)
	}
}
