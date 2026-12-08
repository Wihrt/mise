package acceptance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Slug prek-monorepo: GRM-005. A monorepo of the templates (prek 0.6.1) with two services passes `mise run check`.
func TestGRM005_MonorepoCheckWithPrek(t *testing.T) {
	dir, code, out := monorepoCheckIn(t, monoGoUnit, monoPyUnit)
	if code != 0 {
		t.Errorf("check failed (exit %d):\n%s", code, out)
	}
	if strings.Contains(out, "prek-install.lock") {
		t.Errorf("output mentions prek-install.lock:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git", "hooks", "pre-commit")); err != nil {
		t.Errorf("pre-commit hook not installed: %v\n%s", err, out)
	}
}
