package acceptance

import (
	"encoding/json"
	"strings"
	"testing"
)

// sbxLint lints a conforming repository whose settings sandbox block is
// changed by mutate, and returns the exit code and the output.
func sbxLint(t *testing.T, mutate func(sandbox map[string]any)) (int, string) {
	t.Helper()
	var settings map[string]any
	if err := json.Unmarshal([]byte(lntSettings("never-merge")), &settings); err != nil {
		t.Fatal(err)
	}
	mutate(settings["sandbox"].(map[string]any))
	b, err := json.Marshal(settings)
	if err != nil {
		t.Fatal(err)
	}
	dir := lntBuild(t, merge(lntRepo(), files{"claude/settings.json": string(b)}))
	return run(t, dir, nil, harness, "lint", "claude", "--root", dir)
}

func sbxCredentials(sandbox map[string]any) map[string]any {
	return sandbox["credentials"].(map[string]any)
}

// sbxRemove drops the entry whose key field equals value from a credentials list.
func sbxRemove(sandbox map[string]any, list, key, value string) {
	creds := sbxCredentials(sandbox)
	var kept []any
	for _, e := range creds[list].([]any) {
		if e.(map[string]any)[key] != value {
			kept = append(kept, e)
		}
	}
	creds[list] = kept
}

func sbxSetMode(t *testing.T, sandbox map[string]any, list, key, value, mode string) {
	t.Helper()
	found := false
	for _, e := range sbxCredentials(sandbox)[list].([]any) {
		if m := e.(map[string]any); m[key] == value {
			m["mode"], found = mode, true
		}
	}
	if !found {
		t.Fatalf("fixture has no %s %s", list, value)
	}
}

// [SBX-001]
func TestSBX001_ConformingSandboxSettingsPass(t *testing.T) {
	code, out := sbxLint(t, func(map[string]any) {})
	if code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, out)
	}
	if strings.Contains(out, "sandbox") {
		t.Fatalf("a problem names sandbox:\n%s", out)
	}
}

// [SBX-002]
func TestSBX002_ADisabledOrBypassableSandboxFails(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(map[string]any)
		key    string
	}{
		{"enabled false", func(s map[string]any) { s["enabled"] = false }, "enabled"},
		{"failIfUnavailable false", func(s map[string]any) { s["failIfUnavailable"] = false }, "failIfUnavailable"},
		{"allowUnsandboxedCommands true", func(s map[string]any) { s["allowUnsandboxedCommands"] = true }, "allowUnsandboxedCommands"},
		{"sandbox block removed", nil, "sandbox"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			mutate := c.mutate
			if mutate == nil {
				mutate = func(s map[string]any) { clear(s) }
			}
			code, out := sbxLint(t, mutate)
			if code == 0 {
				t.Fatalf("exit 0, want non-zero:\n%s", out)
			}
			if !hasLine(out, "lint:claude: claude/settings.json", c.key) {
				t.Fatalf("no line naming claude/settings.json and %q:\n%s", c.key, out)
			}
		})
	}
}

// [SBX-003]
func TestSBX003_AStrongCredentialLeftToTheShellFails(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*testing.T, map[string]any)
		entry  string
	}{
		{"GITHUB_TOKEN removed", func(_ *testing.T, s map[string]any) { sbxRemove(s, "envVars", "name", "GITHUB_TOKEN") }, "GITHUB_TOKEN"},
		{"~/.kube removed", func(_ *testing.T, s map[string]any) { sbxRemove(s, "files", "path", "~/.kube") }, "~/.kube"},
		{"VAULT_TOKEN masked", func(t *testing.T, s map[string]any) { sbxSetMode(t, s, "envVars", "name", "VAULT_TOKEN", "mask") }, "VAULT_TOKEN"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, out := sbxLint(t, func(s map[string]any) { c.mutate(t, s) })
			if code == 0 {
				t.Fatalf("exit 0, want non-zero:\n%s", out)
			}
			if !hasLine(out, "lint:claude: claude/settings.json", c.entry) {
				t.Fatalf("no line naming claude/settings.json and %q:\n%s", c.entry, out)
			}
		})
	}
}

// [SBX-004]
func TestSBX004_TheAgentTokensAreNotRemovedFromTheShell(t *testing.T) {
	for _, name := range []string{"GH_TOKEN", "GITLAB_ACCESS_TOKEN"} {
		t.Run(name, func(t *testing.T) {
			code, out := sbxLint(t, func(s map[string]any) {
				creds := sbxCredentials(s)
				creds["envVars"] = append(creds["envVars"].([]any), map[string]any{"name": name, "mode": "deny"})
			})
			if code == 0 {
				t.Fatalf("exit 0, want non-zero:\n%s", out)
			}
			if !hasLine(out, "lint:claude: claude/settings.json", name) {
				t.Fatalf("no line naming claude/settings.json and %q:\n%s", name, out)
			}
		})
	}
}

// [SBX-011]
func TestSBX011_UserMiseToolsAreNotWritableUnderSandbox(t *testing.T) {
	for _, path := range []string{"~/.local/share/mise", "~/.local/state/mise"} {
		t.Run(path, func(t *testing.T) {
			code, out := sbxLint(t, func(s map[string]any) {
				s["filesystem"] = map[string]any{"allowWrite": []any{path}}
			})
			if code == 0 {
				t.Fatalf("exit 0, want non-zero:\n%s", out)
			}
			if !hasLine(out, "lint:claude: claude/settings.json", path) {
				t.Fatalf("no line naming claude/settings.json and %q:\n%s", path, out)
			}
		})
	}
}

// [SBX-013]
func TestSBX013_NoWritablePathCoversTheUserTools(t *testing.T) {
	for _, path := range []string{
		"~/.local/share/mise/installs",
		"~/.local/share",
		"~",
		"/home/quelquun/.local/share/mise",
		"~/.local/state/mise/trusted-configs",
		"/",
		"/home",
	} {
		t.Run(path, func(t *testing.T) {
			code, out := sbxLint(t, func(s map[string]any) {
				fs := s["filesystem"].(map[string]any)
				fs["allowWrite"] = append(fs["allowWrite"].([]any), path)
			})
			if code == 0 {
				t.Fatalf("exit 0, want non-zero:\n%s", out)
			}
			if !hasLine(out, "lint:claude: claude/settings.json", "allowWrite") {
				t.Fatalf("no line naming claude/settings.json and allowWrite:\n%s", out)
			}
		})
	}
	t.Run("conforming block alone", func(t *testing.T) {
		code, out := sbxLint(t, func(map[string]any) {})
		if code != 0 {
			t.Fatalf("exit %d, want 0:\n%s", code, out)
		}
	})
}

// [SBX-014]
func TestSBX014_StrongCredentialFoldersAreRemovedFromTheShell(t *testing.T) {
	for _, path := range []string{
		"~/.config/fnox", "~/.ssh", "~/.aws", "~/.netrc",
		"~/.docker/config.json", "~/.claude/.credentials.json",
	} {
		t.Run(path, func(t *testing.T) {
			code, out := sbxLint(t, func(s map[string]any) { sbxRemove(s, "files", "path", path) })
			if code == 0 {
				t.Fatalf("exit 0, want non-zero:\n%s", out)
			}
			if !hasLine(out, "lint:claude: claude/settings.json", path) {
				t.Fatalf("no line naming claude/settings.json and %q:\n%s", path, out)
			}
		})
	}
}

// [SBX-016]
func TestSBX016_UserCachesAreNotWritableUnderSandbox(t *testing.T) {
	for _, path := range []string{"~/.cache/prek", "~/.cache/go-build", "~/go/pkg/mod", "~/.cache/uv", "~/.cache"} {
		t.Run(path, func(t *testing.T) {
			code, out := sbxLint(t, func(s map[string]any) {
				fs := s["filesystem"].(map[string]any)
				fs["allowWrite"] = append(fs["allowWrite"].([]any), path)
			})
			if code == 0 {
				t.Fatalf("exit 0, want non-zero:\n%s", out)
			}
			if !hasLine(out, "lint:claude: claude/settings.json", "allowWrite") {
				t.Fatalf("no line naming claude/settings.json and allowWrite:\n%s", out)
			}
		})
	}
	t.Run("conforming block alone", func(t *testing.T) {
		code, out := sbxLint(t, func(map[string]any) {})
		if code != 0 {
			t.Fatalf("exit %d, want 0:\n%s", code, out)
		}
	})
}

// [SBX-017]
func TestSBX017_TheRtkKeyAndTheEnvHookAreRequired(t *testing.T) {
	lint := func(t *testing.T, mutate func(settings map[string]any)) (int, string) {
		t.Helper()
		var settings map[string]any
		if err := json.Unmarshal([]byte(lntSettings("never-merge")), &settings); err != nil {
			t.Fatal(err)
		}
		mutate(settings)
		b, err := json.Marshal(settings)
		if err != nil {
			t.Fatal(err)
		}
		dir := lntBuild(t, merge(lntRepo(), files{"claude/settings.json": string(b)}))
		return run(t, dir, nil, harness, "lint", "claude", "--root", dir)
	}
	t.Run("RTK_ANTHROPIC_API_KEY removed", func(t *testing.T) {
		code, out := lint(t, func(s map[string]any) {
			sbxRemove(s["sandbox"].(map[string]any), "envVars", "name", "RTK_ANTHROPIC_API_KEY")
		})
		if code == 0 {
			t.Fatalf("exit 0, want non-zero:\n%s", out)
		}
		if !hasLine(out, "lint:claude: claude/settings.json", "RTK_ANTHROPIC_API_KEY") {
			t.Fatalf("no line naming claude/settings.json and RTK_ANTHROPIC_API_KEY:\n%s", out)
		}
	})
	t.Run("agent-env hook removed", func(t *testing.T) {
		code, out := lint(t, func(s map[string]any) {
			groups := s["hooks"].(map[string]any)["SessionStart"].([]any)
			for _, g := range groups {
				group := g.(map[string]any)
				var kept []any
				for _, h := range group["hooks"].([]any) {
					if !strings.Contains(h.(map[string]any)["command"].(string), "agent-env") {
						kept = append(kept, h)
					}
				}
				group["hooks"] = kept
			}
		})
		if code == 0 {
			t.Fatalf("exit 0, want non-zero:\n%s", out)
		}
		if !hasLine(out, "lint:claude: claude/settings.json", "agent-env") {
			t.Fatalf("no line naming claude/settings.json and agent-env:\n%s", out)
		}
	})
}
