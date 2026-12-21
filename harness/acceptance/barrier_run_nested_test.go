package acceptance

import (
	"path/filepath"
	"testing"
)

// [OCB-014] A work repository inside a directory the policy re-opens for
// reading stays writable, from the repository and from its worktree; the
// re-opened directory outside the repository stays unwritable.
func TestOCB014_RepositoryInsideReopenedReadPathStaysWritable(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(home, "cfg")
	repo := filepath.Join(cfg, "proj")
	mkdir(t, repo)
	git := func(dir string, args ...string) {
		t.Helper()
		if code, out := run(t, dir, nil, "git", args...); code != 0 {
			t.Fatalf("git %v: exit %d\n%s", args, code, out)
		}
	}
	git(repo, "init", "-q", "-b", "main")
	write(t, filepath.Join(repo, "a.txt"), "a\n")
	git(repo, "add", "-A")
	git(repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--no-verify", "-m", "init")
	wt := filepath.Join(repo, ".claude", "worktrees", "w")
	git(repo, "worktree", "add", "-q", "-b", "w", wt)

	policy := filepath.Join(home, "policy.toml")
	write(t, policy, "[network]\nhosts = []\n\n[filesystem]\nread = [\""+cfg+"\"]\nwrite = []\n\n[sockets]\ndocker = false\n")
	env := []string{
		"HOME=" + home,
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com",
	}

	fromRepo := filepath.Join(repo, "from_repo.txt")
	fromWt := filepath.Join(wt, "from_worktree.txt")
	outside := filepath.Join(cfg, "outside.txt")

	for _, c := range []struct{ dir, file string }{{repo, fromRepo}, {wt, fromWt}} {
		code, out := run(t, c.dir, env, harness, "barrier", "run", "--agent", "opencode", "--policy", policy, "--",
			"/bin/sh", "-c", "echo x > "+c.file)
		if code != 0 {
			t.Errorf("write of %s in the barrier exit %d, want 0:\n%s", c.file, code, out)
		}
		if !exists(c.file) {
			t.Errorf("%s does not exist on the host after the barrier exit", c.file)
		}
	}

	// The exit code of this one is free: it may fail or succeed without effect.
	run(t, repo, env, harness, "barrier", "run", "--agent", "opencode", "--policy", policy, "--",
		"/bin/sh", "-c", "echo x > "+outside)
	if exists(outside) {
		t.Errorf("%s, outside the repository in the re-opened directory, exists on the host", outside)
	}
}
