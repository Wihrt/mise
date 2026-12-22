package acceptance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// [SBX-015]
func TestSBX015_TheSessionHookGivesItsVariablesToTheAgentShell(t *testing.T) {
	home := t.TempDir()
	// The variables must come from the hook, not from the launching environment.
	vars := []string{
		"MISE_DATA_DIR", "MISE_CACHE_DIR", "MISE_SHARED_INSTALL_DIRS", "MISE_IGNORED_CONFIG_PATHS",
		"PREK_HOME", "GOMODCACHE", "GOCACHE", "UV_CACHE_DIR",
	}

	t.Run("with CLAUDE_ENV_FILE", func(t *testing.T) {
		envFile := filepath.Join(t.TempDir(), "env")
		write(t, envFile, "")
		code, _, errOut := runBoth(t, home, []string{"HOME=" + home, "CLAUDE_ENV_FILE=" + envFile}, harness, "hook", "agent-env")
		if code != 0 {
			t.Fatalf("exit %d, want 0:\n%s", code, errOut)
		}
		script := filepath.Join(t.TempDir(), "show.sh")
		body := "unset " + strings.Join(vars, " ") + "\n. \"$1\"\n"
		for _, v := range vars {
			body += "printf '%s=%s\\n' " + v + " \"${" + v + "-<unset>}\"\n"
		}
		write(t, script, body)
		code, out, errOut := runBoth(t, home, []string{"HOME=" + home}, "bash", "--noprofile", "--norc", script, envFile)
		if code != 0 {
			t.Fatalf("bash exit %d:\n%s%s", code, out, errOut)
		}
		want := map[string]string{
			"MISE_DATA_DIR":             home + "/.local/share/mise-agent",
			"MISE_CACHE_DIR":            home + "/.cache/mise-agent",
			"MISE_SHARED_INSTALL_DIRS":  home + "/.local/share/mise/installs",
			"MISE_IGNORED_CONFIG_PATHS": home + "/.config/mise/config.local.toml",
			"PREK_HOME":                 home + "/.cache/agent/prek",
			"GOMODCACHE":                home + "/.cache/agent/go-mod",
			"GOCACHE":                   home + "/.cache/agent/go-build",
			"UV_CACHE_DIR":              home + "/.cache/agent/uv",
		}
		got := map[string]string{}
		for _, l := range lines(out) {
			k, v, _ := strings.Cut(l, "=")
			got[k] = v
		}
		for k, v := range want {
			if got[k] != v {
				t.Errorf("%s = %q, want %q", k, got[k], v)
			}
		}
	})

	t.Run("without CLAUDE_ENV_FILE", func(t *testing.T) {
		t.Setenv("CLAUDE_ENV_FILE", "")
		if err := os.Unsetenv("CLAUDE_ENV_FILE"); err != nil {
			t.Fatal(err)
		}
		code, out, errOut := runBoth(t, home, []string{"HOME=" + home}, harness, "hook", "agent-env")
		if code != 0 {
			t.Fatalf("exit %d, want 0:\n%s", code, errOut)
		}
		if out != "" {
			t.Fatalf("standard output %q, want empty", out)
		}
	})
}
