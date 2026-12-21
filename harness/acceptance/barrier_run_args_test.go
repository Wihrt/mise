package acceptance

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// [OCB-016]
func TestOCB016_CommandArgumentsReachItUnchanged(t *testing.T) {
	_, main, _, policy, env := barrierFixture(t)

	script := filepath.Join(main, "args.sh")
	write(t, script, "#!/bin/sh\nfor a in \"$@\"; do printf '%s\\n' \"$a\"; done\n")
	if err := os.Chmod(script, 0o755); err != nil { //nolint:gosec // G302: the fixture script must be executable
		t.Fatal(err)
	}

	want := []string{"-d", "--settings", "x", "-c", "y", "--max-time", "10", "--version", "--", "z"}
	args := append([]string{"barrier", "run", "--agent", "opencode", "--policy", policy, "--", script}, want...)
	code, out, errOut := runBoth(t, main, env, harness, args...)
	if code != 0 {
		t.Errorf("barrier run exit %d, want 0:\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
	}
	got := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if !slices.Equal(got, want) {
		t.Errorf("command arguments = %q, want %q", got, want)
	}
}
