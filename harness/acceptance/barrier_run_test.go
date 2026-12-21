package acceptance

import (
	"path/filepath"
	"strings"
	"testing"
)

const runPolicy = "[network]\nhosts = []\n\n[filesystem]\nread = []\nwrite = []\n\n[sockets]\ndocker = false\n"

// barrierFixture builds a test home holding secrets, a main repository under
// it and a worktree of that repository, and writes the policy file.
func barrierFixture(t *testing.T) (home, main, wt, policy string, env []string) {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{".ssh/id_test", ".aws/credentials", ".config/fnox/age.txt"} {
		write(t, filepath.Join(home, f), "SECRET-"+filepath.Base(f)+"\n")
	}
	main = filepath.Join(home, "proj")
	mkdir(t, main)
	git := func(dir string, args ...string) {
		t.Helper()
		if code, out := run(t, dir, nil, "git", args...); code != 0 {
			t.Fatalf("git %v: exit %d\n%s", args, code, out)
		}
	}
	git(main, "init", "-q", "-b", "main")
	write(t, filepath.Join(main, "a.txt"), "a\n")
	git(main, "add", "-A")
	git(main, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--no-verify", "-m", "init")
	wt = filepath.Join(main, ".claude", "worktrees", "w")
	git(main, "worktree", "add", "-q", "-b", "w", wt)
	policy = filepath.Join(home, "policy.toml")
	write(t, policy, runPolicy)
	env = []string{
		"HOME=" + home,
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com",
	}
	return home, main, wt, policy, env
}

// [OCB-003]
func TestOCB003_BarrierWritesOnlyInTheWorkRepository(t *testing.T) {
	home, main, _, policy, env := barrierFixture(t)

	script := filepath.Join(main, "probe.sh")
	write(t, script, strings.Join([]string{
		"echo inside > " + filepath.Join(main, "inside.txt"),
		"echo outside > " + filepath.Join(home, "outside.txt"),
		"cat " + filepath.Join(home, ".ssh", "id_test"),
		"cat " + filepath.Join(home, ".aws", "credentials"),
		"cat " + filepath.Join(home, ".config", "fnox", "age.txt"),
		"exit 0",
		"",
	}, "\n"))

	code, out := run(t, main, env, harness, "barrier", "run", "--agent", "opencode", "--policy", policy, "--", "/bin/sh", script)
	if code != 0 {
		t.Fatalf("barrier run exit %d, want 0:\n%s", code, out)
	}
	if !exists(filepath.Join(main, "inside.txt")) {
		t.Errorf("a file written in the repository does not exist on the host")
	}
	if exists(filepath.Join(home, "outside.txt")) {
		t.Errorf("a file written outside the repository exists on the host")
	}
	if strings.Contains(out, "SECRET-") {
		t.Errorf("a secret of the home was readable in the barrier:\n%s", out)
	}
}

// [OCB-007]
func TestOCB007_CommitMadeInTheBarrierExistsOnTheHost(t *testing.T) {
	_, main, wt, policy, env := barrierFixture(t)

	code, out := run(t, wt, env, harness, "barrier", "run", "--agent", "opencode", "--policy", policy, "--",
		"git", "commit", "--allow-empty", "--no-verify", "-q", "-m", "made in the barrier")
	if code != 0 {
		t.Fatalf("git commit in the barrier exit %d, want 0:\n%s", code, out)
	}
	code, log := run(t, main, env, "git", "log", "-1", "--format=%s", "w")
	if code != 0 || strings.TrimSpace(log) != "made in the barrier" {
		t.Errorf("host git log of the worktree branch: exit %d, %q; want the commit made in the barrier", code, log)
	}
}
