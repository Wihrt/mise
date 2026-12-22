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

func TestSubjects(t *testing.T) {
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q", "-b", "main")
	gitIn(t, dir, "commit", "-q", "--allow-empty", "-m", "base")
	r := NewRepo()
	if got, err := r.Subjects(dir, "HEAD"); err != nil || len(got) != 0 {
		t.Errorf("Subjects = %v, %v; want none", got, err)
	}
	gitIn(t, dir, "commit", "-q", "--allow-empty", "-m", "feat(a): one")
	gitIn(t, dir, "commit", "-q", "--allow-empty", "-m", "fix(b): two")
	got, err := r.Subjects(dir, "HEAD~2")
	if err != nil || len(got) != 2 || got[0] != "fix(b): two" || got[1] != "feat(a): one" {
		t.Errorf("Subjects = %v, %v", got, err)
	}
	if _, err := r.Subjects(dir, "nope"); err == nil {
		t.Error("want an error for an unknown base")
	}
}

func TestLastSubject(t *testing.T) {
	dir := t.TempDir()
	r := NewRepo()
	if _, err := r.LastSubject(dir); err == nil {
		t.Error("want an error without a commit")
	}
	gitIn(t, dir, "init", "-q", "-b", "main")
	gitIn(t, dir, "commit", "-q", "--allow-empty", "-m", "feat(a): one")
	gitIn(t, dir, "commit", "-q", "--allow-empty", "-m", "fix(b): two")
	if got, err := r.LastSubject(dir); err != nil || got != "fix(b): two" {
		t.Errorf("LastSubject = %q, %v", got, err)
	}
}

func TestReadState(t *testing.T) {
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q", "-b", "main")
	r := NewRepo()
	if _, err := r.ReadState(dir, "factory-current"); err == nil {
		t.Error("want an error for an absent file")
	}
	if err := r.WriteState(dir, "factory-current", "\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ReadState(dir, "factory-current"); err == nil {
		t.Error("want an error for an empty file")
	}
	if err := r.WriteState(dir, "factory-current", "alpha\n"); err != nil {
		t.Fatal(err)
	}
	if got, err := r.ReadState(dir, "factory-current"); err != nil || got != "alpha" {
		t.Errorf("ReadState = %q, %v", got, err)
	}
	if _, err := r.ReadState(t.TempDir(), "factory-current"); err == nil {
		t.Error("want an error outside a repository")
	}
}

func TestCommits(t *testing.T) {
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q", "-b", "main")
	gitIn(t, dir, "commit", "-q", "--allow-empty", "-m", "base")
	r := NewRepo()
	if got, err := r.Commits(dir, "HEAD"); err != nil || len(got) != 0 {
		t.Errorf("Commits = %v, %v; want none", got, err)
	}
	base := headSha(t, dir)
	gitIn(t, dir, "commit", "-q", "--allow-empty", "-m", "test(a): acceptance")
	first := headSha(t, dir)
	gitIn(t, dir, "commit", "-q", "--allow-empty", "-m", "feat(a): one")
	got, err := r.Commits(dir, base)
	if err != nil || len(got) != 2 || got[0].Sha != first || got[0].Parent != base || got[0].Subject != "test(a): acceptance" ||
		got[1].Parent != first || got[1].Subject != "feat(a): one" {
		t.Errorf("Commits = %v, %v", got, err)
	}
	if _, err := r.Commits(dir, "nope"); err == nil {
		t.Error("want an error for an unknown base")
	}
}

func TestReadStateOrEmpty(t *testing.T) {
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q", "-b", "main")
	r := NewRepo()
	if got, err := r.ReadStateOrEmpty(dir, "factory-feedback"); err != nil || got != "" {
		t.Errorf("absent file = %q, %v; want empty", got, err)
	}
	if err := r.WriteState(dir, "factory-feedback", "ecart\nREVUE KO\n"); err != nil {
		t.Fatal(err)
	}
	if got, err := r.ReadStateOrEmpty(dir, "factory-feedback"); err != nil || got != "ecart\nREVUE KO\n" {
		t.Errorf("ReadStateOrEmpty = %q, %v", got, err)
	}
	if _, err := r.ReadStateOrEmpty(t.TempDir(), "factory-feedback"); err == nil {
		t.Error("want an error outside a repository")
	}
}

func headSha(t *testing.T, dir string) string {
	t.Helper()
	out, err := exec.CommandContext(context.Background(), "git", "-C", dir, "rev-parse", "HEAD").Output() //nolint:gosec // G204: fixed test arguments
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}
