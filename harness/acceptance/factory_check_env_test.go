package acceptance

import (
	"path/filepath"
	"strings"
	"testing"
)

// [FAB-021] the `check` task run by `factory:check` does not receive FABRO_CONFIG, the server's configuration.
func TestFAB021_CheckDoesNotInheritFabroConfig(t *testing.T) {
	r := newRepo(t)
	fabroCopy(t, fabroRoot(t), r.dir, "mise-tasks/factory/check")
	r.commit(files{
		"mise.toml":        "[settings]\noffline = true\n",
		"mise-tasks/check": "#!/usr/bin/env bash\nset -euo pipefail\nprintf '%s' \"${FABRO_CONFIG-ABSENT}\" > seen.txt\n",
		"README.md":        "base",
	}, "chore: base")
	r.sh("git", "config", "factory.base", r.sh("git", "rev-parse", "HEAD"))

	code, out, errOut := runBoth(t, r.dir, []string{"FABRO_CONFIG=/some/path/settings.toml"}, "mise", "run", "factory:check")
	if code != 0 {
		t.Errorf("factory:check: exit %d, want 0:\n%s%s", code, out, errOut)
	}
	seen := filepath.Join(r.dir, "seen.txt")
	if !exists(seen) {
		t.Fatalf("the check task did not run:\n%s%s", out, errOut)
	}
	if got := strings.TrimSpace(read(t, seen)); got != "ABSENT" {
		t.Errorf("the check task saw FABRO_CONFIG=%q, want it absent", got)
	}
}
