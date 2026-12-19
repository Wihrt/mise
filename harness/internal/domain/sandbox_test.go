package domain

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

const conforming = `{"sandbox":{"enabled":true,"failIfUnavailable":true,"allowUnsandboxedCommands":false,"credentials":{
"envVars":[{"name":"GITHUB_TOKEN","mode":"deny"},{"name":"GITLAB_TOKEN","mode":"deny"},{"name":"OAUTH_TOKEN","mode":"deny"},{"name":"VAULT_TOKEN","mode":"deny"}],
"files":[{"path":"~/.config/gh","mode":"deny"},{"path":"~/.config/glab-cli","mode":"deny"},{"path":"~/.kube","mode":"deny"}]}}}`

// change decodes the conforming settings, applies f to the sandbox block and encodes it back.
func change(t *testing.T, f func(sandbox map[string]any)) string {
	t.Helper()
	var s map[string]any
	if err := json.Unmarshal([]byte(conforming), &s); err != nil {
		t.Fatal(err)
	}
	f(s["sandbox"].(map[string]any))
	b, _ := json.Marshal(s)
	return string(b)
}

func creds(s map[string]any) map[string]any { return s["credentials"].(map[string]any) }

func allowWrite(s map[string]any, paths ...string) {
	s["filesystem"] = map[string]any{"allowWrite": paths}
}

func TestSandboxProblems(t *testing.T) {
	cases := []struct {
		name     string
		settings string
		want     []string
	}{
		{"conforming", conforming, nil},
		{"no sandbox", `{}`, []string{"sandbox: missing"}},
		{"invalid json", `{`, []string{"sandbox: unexpected end of JSON input"}},
		{"enabled false", change(t, func(s map[string]any) { s["enabled"] = false }), []string{"sandbox.enabled: want true"}},
		{"enabled absent", change(t, func(s map[string]any) { delete(s, "enabled") }), []string{"sandbox.enabled: want true"}},
		{"failIfUnavailable false", change(t, func(s map[string]any) { s["failIfUnavailable"] = false }), []string{"sandbox.failIfUnavailable: want true"}},
		{"unsandboxed true", change(t, func(s map[string]any) { s["allowUnsandboxedCommands"] = true }), []string{"sandbox.allowUnsandboxedCommands: want false"}},
		{"unsandboxed absent", change(t, func(s map[string]any) { delete(s, "allowUnsandboxedCommands") }), []string{"sandbox.allowUnsandboxedCommands: want false"}},
		{"env var removed", change(t, func(s map[string]any) { creds(s)["envVars"] = []any{} }), []string{
			"sandbox.credentials.envVars: GITHUB_TOKEN not denied", "sandbox.credentials.envVars: GITLAB_TOKEN not denied",
			"sandbox.credentials.envVars: OAUTH_TOKEN not denied", "sandbox.credentials.envVars: VAULT_TOKEN not denied"}},
		{"env var masked", change(t, func(s map[string]any) {
			creds(s)["envVars"].([]any)[3].(map[string]any)["mode"] = "mask"
		}), []string{"sandbox.credentials.envVars: VAULT_TOKEN not denied"}},
		{"file removed", change(t, func(s map[string]any) { creds(s)["files"] = creds(s)["files"].([]any)[:2] }),
			[]string{"sandbox.credentials.files: ~/.kube not denied"}},
		{"file masked", change(t, func(s map[string]any) {
			creds(s)["files"].([]any)[0].(map[string]any)["mode"] = "mask"
		}), []string{"sandbox.credentials.files: ~/.config/gh not denied"}},
		{"path written another way", change(t, func(s map[string]any) {
			creds(s)["files"].([]any)[2].(map[string]any)["path"] = "$HOME/.kube"
		}), []string{"sandbox.credentials.files: ~/.kube not denied"}},
		{"credentials absent", change(t, func(s map[string]any) { delete(s, "credentials") }), []string{
			"sandbox.credentials.envVars: GITHUB_TOKEN not denied", "sandbox.credentials.envVars: GITLAB_TOKEN not denied",
			"sandbox.credentials.envVars: OAUTH_TOKEN not denied", "sandbox.credentials.envVars: VAULT_TOKEN not denied",
			"sandbox.credentials.files: ~/.config/gh not denied", "sandbox.credentials.files: ~/.config/glab-cli not denied",
			"sandbox.credentials.files: ~/.kube not denied"}},
		{"gh token denied", change(t, func(s map[string]any) {
			creds(s)["envVars"] = append(creds(s)["envVars"].([]any), map[string]any{"name": "GH_TOKEN", "mode": "deny"})
		}), []string{"sandbox.credentials.envVars: GH_TOKEN must stay"}},
		{"gitlab token denied", change(t, func(s map[string]any) {
			creds(s)["envVars"] = append(creds(s)["envVars"].([]any), map[string]any{"name": "GITLAB_ACCESS_TOKEN", "mode": "deny"})
		}), []string{"sandbox.credentials.envVars: GITLAB_ACCESS_TOKEN must stay"}},
		{"mise share writable", change(t, func(s map[string]any) { allowWrite(s, "~/.local/share/mise") }),
			[]string{"sandbox.filesystem.allowWrite: ~/.local/share/mise must not be writable"}},
		{"mise state writable", change(t, func(s map[string]any) { allowWrite(s, "~/.local/state/mise") }),
			[]string{"sandbox.filesystem.allowWrite: ~/.local/state/mise must not be writable"}},
		{"mise share written with HOME and slash", change(t, func(s map[string]any) { allowWrite(s, "$HOME/.local/share/mise/") }),
			[]string{"sandbox.filesystem.allowWrite: ~/.local/share/mise must not be writable"}},
		{"agent mise folder writable", change(t, func(s map[string]any) { allowWrite(s, "~/.local/share/mise-agent", "~/.cache/prek") }), nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := SandboxProblems([]byte(c.settings)); !slices.Equal(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestSandboxProblemsAreSorted(t *testing.T) {
	got := SandboxProblems([]byte(change(t, func(s map[string]any) {
		s["enabled"] = false
		s["allowUnsandboxedCommands"] = true
		creds(s)["files"] = []any{}
	})))
	if !slices.IsSorted(got) || len(got) != 5 {
		t.Errorf("got %q", strings.Join(got, "|"))
	}
}
