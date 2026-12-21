package acceptance

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
)

// fabroServerFixture copies the files of the repository the mount task needs into a temporary git repository (with one
// commit, Fabro clones it) and returns its path and the environment of every command: an empty home, mise's own folders
// kept on the real ones, no token.
func fabroServerFixture(t *testing.T) (string, []string) {
	t.Helper()
	root := fabroRoot(t)
	dir := t.TempDir()
	for _, rel := range []string{".config/mise.toml", "mise-tasks/fabro/server", ".fabro"} {
		fabroCopy(t, root, dir, rel)
	}
	realHome, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	fallback := func(name, def string) string {
		if v := os.Getenv(name); v != "" {
			return v
		}
		return filepath.Join(realHome, def)
	}
	env := []string{
		"HOME=" + t.TempDir(),
		"MISE_DATA_DIR=" + fallback("MISE_DATA_DIR", ".local/share/mise"),
		"MISE_CACHE_DIR=" + fallback("MISE_CACHE_DIR", ".cache/mise"),
		"MISE_STATE_DIR=" + fallback("MISE_STATE_DIR", ".local/state/mise"),
		"MISE_TRUSTED_CONFIG_PATHS=" + dir,
		"MISE_YES=1",
		"FABRO_TELEMETRY=off",
		"FABRO_NO_UPGRADE_CHECK=1",
		"GITHUB_TOKEN=", "GH_TOKEN=", "SESSION_SECRET=", "FABRO_DEV_TOKEN=",
	}
	git := func(args ...string) {
		t.Helper()
		full := append([]string{"-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}, args...)
		if code, out := run(t, dir, env, "git", full...); code != 0 {
			t.Fatalf("git %v: exit %d\n%s", args, code, out)
		}
	}
	git("init", "-q", "-b", "main")
	git("add", "-A")
	git("commit", "-q", "-m", "init")
	// t.Context() is already cancelled when the cleanups run: the stop needs a command of its own.
	t.Cleanup(func() {
		stop := exec.CommandContext(context.Background(), "mise", "exec", "--", "fabro", "server", "stop") //nolint:gosec // G204: fixed command
		stop.Dir, stop.Env = dir, append(os.Environ(), env...)
		_ = stop.Run()
	})
	return dir, env
}

var fabroRunLine = regexp.MustCompile(`(?m)^\s*Run:\s*(\S+)`)
var fabroULID = regexp.MustCompile(`\b[0-9A-Z]{26}\b`)

// fabroRunHello sets the dummy provider key, runs the hello workflow and returns the run id taken from the `Run:` line
// (else the first token that looks like a ULID).
func fabroRunHello(t *testing.T, dir string, env []string) string {
	t.Helper()
	if code, out, e := runBoth(t, dir, env, "mise", "exec", "--", "fabro", "secret", "set", "ANTHROPIC_API_KEY", "factice"); code != 0 {
		t.Fatalf("fabro secret set: exit %d\n%s%s", code, out, e)
	}
	code, out, e := runBoth(t, dir, env, "mise", "exec", "--", "fabro", "run", "hello", "--environment", "local")
	all := out + e
	if code != 0 || !regexp.MustCompile(`Status:\s+SUCCEEDED`).MatchString(all) {
		t.Fatalf("fabro run hello: exit %d, want a run that ends with Status: SUCCEEDED:\n%s", code, all)
	}
	if m := fabroRunLine.FindStringSubmatch(all); m != nil {
		return m[1]
	}
	if id := fabroULID.FindString(all); id != "" {
		return id
	}
	t.Fatalf("no run id in the output of fabro run:\n%s", all)
	return ""
}

// [FAB-002]
func TestFAB002_TheMountedServerRunsAWorkflowWithoutGitHubToken(t *testing.T) {
	dir, env := fabroServerFixture(t)
	if code, out, e := runBoth(t, dir, env, "mise", "run", "fabro:server"); code != 0 {
		t.Fatalf("fabro:server: exit %d, want 0:\n%s%s", code, out, e)
	}
	// The run ends in success: fabroRunHello fails unless the exit code is 0 and the output says Status: SUCCEEDED.
	fabroRunHello(t, dir, env)
}

// [FAB-003]
func TestFAB003_RunningTheMountAgainKeepsTheAccess(t *testing.T) {
	dir, env := fabroServerFixture(t)
	if code, out, e := runBoth(t, dir, env, "mise", "run", "fabro:server"); code != 0 {
		t.Fatalf("fabro:server: exit %d, want 0:\n%s%s", code, out, e)
	}
	id := fabroRunHello(t, dir, env)
	if code, out, e := runBoth(t, dir, env, "mise", "run", "fabro:server"); code != 0 {
		t.Fatalf("fabro:server, second run: exit %d, want 0:\n%s%s", code, out, e)
	}
	if code, out, e := runBoth(t, dir, env, "mise", "exec", "--", "fabro", "inspect", id); code != 0 {
		t.Errorf("fabro inspect %s: exit %d, want 0:\n%s%s", id, code, out, e)
	}
}
