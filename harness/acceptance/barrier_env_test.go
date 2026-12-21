package acceptance

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// [OCB-023]
func TestOCB023_PolicyEnvReachesTheCommand(t *testing.T) {
	home, main, _, policy, env := barrierFixture(t)
	write(t, policy, "[network]\nhosts = []\n\n[filesystem]\nread = []\nwrite = [\"~/cache\"]\n\n[sockets]\ndocker = false\n\n"+
		"[env]\nGOCACHE = \"~/cache/go-build\"\nGOMODCACHE = \"~/cache/go-mod\"\n")

	script := filepath.Join(main, "env.sh")
	write(t, script, strings.Join([]string{
		`mkdir -p "$GOCACHE" "$GOMODCACHE"`,
		`echo ok > "$GOCACHE/f"`,
		`echo ok > "$GOMODCACHE/f"`,
		`echo gocache="$GOCACHE"`,
		`echo gomodcache="$GOMODCACHE"`,
		``,
	}, "\n"))

	code, out := run(t, main, env, harness, "barrier", "run", "--agent", "opencode", "--policy", policy, "--", "/bin/sh", script)
	if code != 0 {
		t.Fatalf("barrier run exit %d, want 0:\n%s", code, out)
	}
	if got, want := fieldOf(out, "gocache="), filepath.Join(home, "cache", "go-build"); got != want {
		t.Errorf("GOCACHE = %q, want %q", got, want)
	}
	if got, want := fieldOf(out, "gomodcache="), filepath.Join(home, "cache", "go-mod"); got != want {
		t.Errorf("GOMODCACHE = %q, want %q", got, want)
	}
	for _, d := range []string{"go-build", "go-mod"} {
		if !exists(filepath.Join(home, "cache", d, "f")) {
			t.Errorf("the file created in %s does not exist on the host", d)
		}
	}
}

// [OCB-023]
func TestOCB023_ShippedPolicyKeepsTheHostGoCachesClosed(t *testing.T) {
	home, _, wt, _, env := barrierFixture(t)
	shipped := filepath.Join(repoRoot(t), "barrier", "policy.toml")

	code, out := run(t, wt, env, harness, "barrier", "policy", "--agent", "opencode", "--policy", shipped)
	if code != 0 {
		t.Fatalf("barrier policy exit %d, want 0:\n%s", code, out)
	}
	var s barrierSettings
	if err := json.Unmarshal([]byte(out), &s); err != nil {
		t.Fatalf("stdout is not settings JSON: %v\n%s", err, out)
	}
	w := s.Filesystem.AllowWrite
	if len(w) == 0 {
		t.Fatalf("allowWrite is empty")
	}
	for _, p := range []string{filepath.Join(home, "go", "pkg", "mod"), filepath.Join(home, ".cache", "go-build")} {
		if slices.Contains(w, p) {
			t.Errorf("allowWrite %v lists the host Go cache %s", w, p)
		}
	}
}
