package acceptance

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// gitAtLeast reports whether the installed git is at least major.minor.
func gitAtLeast(t *testing.T, major, minor int) bool {
	t.Helper()
	raw, err := exec.CommandContext(t.Context(), "git", "version").Output()
	if err != nil {
		t.Fatalf("git version: %v", err)
	}
	m := regexp.MustCompile(`(\d+)\.(\d+)`).FindStringSubmatch(string(raw))
	if m == nil {
		t.Fatalf("cannot parse git version: %q", raw)
	}
	maj, _ := strconv.Atoi(m[1])
	min, _ := strconv.Atoi(m[2])
	return maj > major || (maj == major && min >= minor)
}

// [GRM-005]
// Slug prek-monorepo: GRM-005. A monorepo of the templates (prek 0.6.1) with two services passes `mise run check`.
func TestGRM005_MonorepoCheckWithPrek(t *testing.T) {
	dir, code, out := monorepoCheckIn(t, monoGoUnit, monoPyUnit)
	if code != 0 {
		t.Errorf("check failed (exit %d):\n%s", code, out)
	}
	if strings.Contains(out, "prek-install.lock") {
		t.Errorf("output mentions prek-install.lock:\n%s", out)
	}
	if gitAtLeast(t, 2, 54) {
		cmd := exec.CommandContext(t.Context(), "git", "hook", "list", "pre-commit")
		cmd.Dir = dir
		listed, err := cmd.CombinedOutput()
		if err != nil || strings.TrimSpace(string(listed)) == "" {
			t.Errorf("pre-commit hook not listed by git hook list (err %v): %s\n%s", err, listed, out)
		}
	} else if _, err := os.Stat(filepath.Join(dir, ".git", "hooks", "pre-commit")); err != nil {
		t.Errorf("pre-commit hook not installed: %v\n%s", err, out)
	}
}
