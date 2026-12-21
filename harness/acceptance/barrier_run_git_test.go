package acceptance

import (
	"path/filepath"
	"strings"
	"testing"
)

// [OCB-015]
func TestOCB015_GitInTheBarrierSeesOnlyRepositoryFiles(t *testing.T) {
	_, _, wt, policy, env := barrierFixture(t)
	barrier := []string{"barrier", "run", "--agent", "opencode", "--policy", policy, "--"}

	code, out := run(t, wt, env, harness, append(barrier, "git", "status", "--porcelain")...)
	if code != 0 {
		t.Fatalf("git status in the barrier exit %d, want 0:\n%s", code, out)
	}
	if strings.TrimSpace(out) != "" {
		t.Errorf("git status --porcelain in the barrier on an unmodified repository printed:\n%s", out)
	}

	write(t, filepath.Join(wt, "created.txt"), "new\n")
	code, out = run(t, wt, env, harness, append(barrier, "git", "add", "-A")...)
	if code != 0 {
		t.Errorf("git add -A in the barrier exit %d, want 0:\n%s", code, out)
	}

	code, staged := run(t, wt, env, "git", "diff", "--cached", "--name-only")
	if code != 0 {
		t.Fatalf("host git diff --cached exit %d:\n%s", code, staged)
	}
	if got := strings.TrimSpace(staged); got != "created.txt" {
		t.Errorf("staged files = %q, want only created.txt", got)
	}
}
