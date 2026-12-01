package acceptance

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// trustEnv is the environment of a user whose mise has never been told to trust the repository: no
// MISE_TRUSTED_CONFIG_PATHS, no MISE_YES, and a state directory of its own, where mise keeps its trust records.
func trustEnv(state string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "MISE_TRUSTED_CONFIG_PATHS=") || strings.HasPrefix(kv, "MISE_YES=") || strings.HasPrefix(kv, "MISE_STATE_DIR=") {
			continue
		}
		env = append(env, kv)
	}
	return append(env, "MISE_STATE_DIR="+state)
}

// runTrust runs a command in dir with trustEnv and the input on its standard input.
func runTrust(t *testing.T, dir, state, input string, name string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), name, args...) //nolint:gosec // G204: the tests choose the command
	var out, errOut bytes.Buffer
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr, cmd.Env = dir, strings.NewReader(input), &out, &errOut, trustEnv(state)
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0, out.String(), errOut.String()
	case errors.As(err, &exit):
		return exit.ExitCode(), out.String(), errOut.String()
	default:
		t.Fatalf("%s %v: %v", name, args, err)
		return 0, "", ""
	}
}

// trustRecords lists what mise recorded as trusted or ignored in its state directory.
func trustRecords(t *testing.T, state string) []string {
	t.Helper()
	var found []string
	for _, sub := range []string{"trusted-configs", "ignored-configs"} {
		entries, err := os.ReadDir(filepath.Join(state, sub))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		for _, e := range entries {
			found = append(found, filepath.Join(sub, e.Name()))
		}
	}
	return found
}

// untrustedRepo is a tooled "go" repository, committed, whose mise.toml has an [env] entry that creates the
// returned marker file when mise evaluates it. The marker is removed after the fixture is built.
func untrustedRepo(t *testing.T) (dir, marker string) {
	t.Helper()
	dir = tooledRepo(t, "go")
	marker = filepath.Join(filepath.Dir(dir), "marker")
	mutate(t, dir, func(dir string) {
		editMise(t, dir, "[tasks.setup]", "[env]\nMARK = \"{{ exec(command='touch "+marker+"') }}\"\n\n[tasks.setup]")
	})
	if err := os.RemoveAll(marker); err != nil {
		t.Fatal(err)
	}
	return dir, marker
}

func TestOUT015_TheAuditDoesNotTrustTheRepositoryForTheUser(t *testing.T) {
	dir, marker := untrustedRepo(t)
	state := t.TempDir()
	hookIn := func(event string) string {
		if event == "SessionStart" {
			return `{"hook_event_name":"SessionStart","cwd":"` + dir + `"}`
		}
		return bashInput(t, dir, event)
	}
	untouched := func(t *testing.T) {
		t.Helper()
		if exists(marker) {
			t.Errorf("mise evaluated the [env] of the repository: %s exists", marker)
			_ = os.Remove(marker) // so that the next check judges its own run
		}
		if recs := trustRecords(t, state); len(recs) > 0 {
			t.Errorf("a trust was recorded in the state of mise: %v", recs)
		}
	}
	errorLine := func(t *testing.T, out string) {
		t.Helper()
		found := false
		for _, l := range lines(out) {
			found = found || (strings.HasPrefix(l, "ERROR") && strings.Contains(l, "mise trust") && strings.Contains(l, dir))
		}
		if !found {
			t.Errorf("no ERROR line names %s and mise trust:\n%s", dir, out)
		}
	}

	t.Run("audit", func(t *testing.T) {
		code, out, errOut := runTrust(t, dir, state, "", harness, "local", "tooling", "--repo", dir)
		if code != 2 {
			t.Errorf("exit %d, want 2:\n%s%s", code, out, errOut)
		}
		errorLine(t, out+errOut)
		untouched(t)
	})
	t.Run("tooling-guard", func(t *testing.T) {
		for command, want := range map[string]string{`git commit -m "feat: x"`: "deny", `git commit -m "docs: x"`: "allow"} {
			code, out, errOut := runTrust(t, dir, state, hookIn(command), harness, "hook", "tooling-guard")
			if got := decision(code, out); got != want {
				t.Errorf("%s: decision %q, want %q:\n%s%s", command, got, want, out, errOut)
			}
			untouched(t)
		}
	})
	t.Run("tooling-status", func(t *testing.T) {
		code, out, errOut := runTrust(t, dir, state, hookIn("SessionStart"), harness, "hook", "tooling-status")
		if code != 0 {
			t.Errorf("exit %d, want 0:\n%s%s", code, out, errOut)
		}
		errorLine(t, out+errOut)
		untouched(t)
	})
	t.Run("once the user trusts the repository the audit evaluates it", func(t *testing.T) {
		if code, out, errOut := runTrust(t, dir, state, "", "mise", "trust", dir); code != 0 {
			t.Fatalf("mise trust: exit %d\n%s%s", code, out, errOut)
		}
		code, out, errOut := runTrust(t, dir, state, "", harness, "local", "tooling", "--repo", dir)
		if strings.Contains(out+errOut, "ERROR") {
			t.Errorf("the audit still reports an error:\n%s%s", out, errOut)
		}
		ends(t, code, out, 0, "PASS")
	})
}
