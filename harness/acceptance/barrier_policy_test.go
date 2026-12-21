package acceptance

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"
)

type barrierSettings struct {
	Network struct {
		AllowedDomains []string `json:"allowedDomains"`
	} `json:"network"`
	Filesystem struct {
		DenyRead   []string `json:"denyRead"`
		AllowRead  []string `json:"allowRead"`
		AllowWrite []string `json:"allowWrite"`
	} `json:"filesystem"`
}

// [OCB-001]
func TestOCB001_ComputedPolicyOpensTheWorkRepositoryAndOnlyIt(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	main := filepath.Join(home, "proj")
	mkdir(t, main)
	run1 := func(dir string, args ...string) {
		t.Helper()
		if code, out := run(t, dir, nil, "git", args...); code != 0 {
			t.Fatalf("git %v: exit %d\n%s", args, code, out)
		}
	}
	run1(main, "init", "-q", "-b", "main")
	write(t, filepath.Join(main, "a.txt"), "a\n")
	run1(main, "add", "-A")
	run1(main, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--no-verify", "-m", "init")
	wt := filepath.Join(main, ".claude", "worktrees", "w")
	run1(main, "worktree", "add", "-q", "-b", "w", wt)

	policy := filepath.Join(home, "policy.toml")
	write(t, policy, "[network]\nhosts = [\"one.example\", \"two.example\"]\n\n[filesystem]\nread = []\nwrite = []\n\n[sockets]\ndocker = false\n")
	env := []string{"HOME=" + home}

	code, out := run(t, wt, env, harness, "barrier", "policy", "--agent", "opencode", "--policy", policy)
	if code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, out)
	}
	var s barrierSettings
	if err := json.Unmarshal([]byte(out), &s); err != nil {
		t.Fatalf("stdout is not settings JSON: %v\n%s", err, out)
	}
	w := s.Filesystem.AllowWrite
	if !slices.Contains(w, wt) {
		t.Errorf("allowWrite %v lacks the worktree root %s", w, wt)
	}
	if !slices.Contains(w, filepath.Join(main, ".git")) {
		t.Errorf("allowWrite %v lacks the common git dir %s", w, filepath.Join(main, ".git"))
	}
	if slices.Contains(w, home) {
		t.Errorf("allowWrite %v contains the home %s", w, home)
	}
	if slices.Contains(w, main) {
		t.Errorf("allowWrite %v contains the main repository root %s", w, main)
	}
	if !slices.Contains(s.Filesystem.DenyRead, home) {
		t.Errorf("denyRead %v lacks the home %s", s.Filesystem.DenyRead, home)
	}
	got := slices.Clone(s.Network.AllowedDomains)
	slices.Sort(got)
	if !slices.Equal(got, []string{"one.example", "two.example"}) {
		t.Errorf("allowedDomains = %v, want the policy hosts", got)
	}

	// Outside a git repository.
	outside, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	code, out = run(t, outside, env, harness, "barrier", "policy", "--agent", "opencode", "--policy", policy)
	if code == 0 || out != "" {
		t.Errorf("outside a repository: exit %d, stdout %q; want a failure and no settings", code, out)
	}
}
