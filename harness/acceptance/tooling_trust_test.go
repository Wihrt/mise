package acceptance

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// trustEnvKeep lists the variables the child processes of the trust test inherit. It is an allowlist because
// mise holds every configuration as trusted on a CI runner (it looks at CI, GITHUB_ACTIONS, GITLAB_CI and the
// like): removing two names would leave the precondition of the test, a repository mise does not know, to
// the machine the test runs on. Only what the binary and mise need stays: the search path, the home, the
// temporary directory, the locale, the Go build caches, the places mise keeps its tools, and the proxy and
// certificate variables of a sandbox.
var trustEnvKeep = []string{
	"PATH", "HOME", "TMPDIR", "LANG", "LC_ALL", "GOPATH", "GOCACHE", "GOMODCACHE", "GOFLAGS", "GOROOT",
	"MISE_DATA_DIR", "MISE_CACHE_DIR", "MISE_CONFIG_DIR", "MISE_CEILING_PATHS",
	"HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "no_proxy",
	"SSL_CERT_FILE", "SSL_CERT_DIR", "CURL_CA_BUNDLE", "REQUESTS_CA_BUNDLE", "NODE_EXTRA_CA_CERTS", "GIT_SSL_CAINFO",
}

// trustEnv is the environment of a user whose mise has never been told to trust the repository, on a machine
// that is not a CI runner: the variables of trustEnvKeep and a state directory of its own, where mise keeps its
// trust records; extra is added last.
func trustEnv(state string, extra ...string) []string {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if slices.Contains(trustEnvKeep, name) || strings.HasPrefix(name, "LC_") {
			env = append(env, kv)
		}
	}
	return append(append(env, "MISE_STATE_DIR="+state), extra...)
}

// runTrust runs a command in dir with trustEnv and the input on its standard input.
func runTrust(t *testing.T, dir, state, input string, name string, args ...string) (int, string, string) {
	t.Helper()
	return runTrustEnv(t, dir, state, nil, input, name, args...)
}

// runTrustEnv is runTrust with extra variables in the environment of the command.
func runTrustEnv(t *testing.T, dir, state string, extra []string, input, name string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), name, args...) //nolint:gosec // G204: the tests choose the command
	var out, errOut bytes.Buffer
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr, cmd.Env = dir, strings.NewReader(input), &out, &errOut, trustEnv(state, extra...)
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
		editMise(t, dir, "[tasks.test]", "[env]\nMARK = \"{{ exec(command='touch "+marker+"') }}\"\n\n[tasks.test]")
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
	t.Run("on a CI runner mise holds the repository as safe", func(t *testing.T) {
		// Written down as mise behaves (2026.11.10): on a CI runner mise holds the repository as safe, and
		// the audit then reads the configuration without an error. If mise changes, this test says so.
		code, out, errOut := runTrustEnv(t, dir, state, []string{"CI=true"}, "", harness, "local", "tooling", "--repo", dir)
		if strings.Contains(out+errOut, "ERROR") {
			t.Errorf("the audit reports an error on a CI runner:\n%s%s", out, errOut)
		}
		ends(t, code, out, 0, "PASS")
		_ = os.Remove(marker)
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
