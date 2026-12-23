package domain

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

const conforming = `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"~/.local/bin/harness hook agent-env"}]}]},"sandbox":{"enabled":true,"failIfUnavailable":true,"allowUnsandboxedCommands":false,"credentials":{
"envVars":[{"name":"GITHUB_TOKEN","mode":"deny"},{"name":"GITLAB_TOKEN","mode":"deny"},{"name":"OAUTH_TOKEN","mode":"deny"},{"name":"VAULT_TOKEN","mode":"deny"},{"name":"RTK_ANTHROPIC_API_KEY","mode":"deny"}],
"files":[{"path":"~/.config/gh","mode":"deny"},{"path":"~/.config/glab-cli","mode":"deny"},{"path":"~/.kube","mode":"deny"},
{"path":"~/.config/fnox","mode":"deny"},{"path":"~/.ssh","mode":"deny"},{"path":"~/.aws","mode":"deny"},{"path":"~/.netrc","mode":"deny"},{"path":"~/.docker/config.json","mode":"deny"},{"path":"~/.claude/.credentials.json","mode":"deny"}]}}}`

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
			"sandbox.credentials.envVars: OAUTH_TOKEN not denied", "sandbox.credentials.envVars: RTK_ANTHROPIC_API_KEY not denied",
			"sandbox.credentials.envVars: VAULT_TOKEN not denied"}},
		{"env var masked", change(t, func(s map[string]any) {
			creds(s)["envVars"].([]any)[3].(map[string]any)["mode"] = "mask"
		}), []string{"sandbox.credentials.envVars: VAULT_TOKEN not denied"}},
		{"file removed", change(t, func(s map[string]any) {
			creds(s)["files"] = append(creds(s)["files"].([]any)[:2], creds(s)["files"].([]any)[3:]...)
		}), []string{"sandbox.credentials.files: ~/.kube not denied"}},
		{"strong credential folders removed", change(t, func(s map[string]any) { creds(s)["files"] = creds(s)["files"].([]any)[:3] }), []string{
			"sandbox.credentials.files: ~/.aws not denied", "sandbox.credentials.files: ~/.claude/.credentials.json not denied",
			"sandbox.credentials.files: ~/.config/fnox not denied", "sandbox.credentials.files: ~/.docker/config.json not denied",
			"sandbox.credentials.files: ~/.netrc not denied", "sandbox.credentials.files: ~/.ssh not denied"}},
		{"file masked", change(t, func(s map[string]any) {
			creds(s)["files"].([]any)[0].(map[string]any)["mode"] = "mask"
		}), []string{"sandbox.credentials.files: ~/.config/gh not denied"}},
		{"path written another way", change(t, func(s map[string]any) {
			creds(s)["files"].([]any)[2].(map[string]any)["path"] = "$HOME/.kube"
		}), []string{"sandbox.credentials.files: ~/.kube not denied"}},
		{"credentials absent", change(t, func(s map[string]any) { delete(s, "credentials") }), []string{
			"sandbox.credentials.envVars: GITHUB_TOKEN not denied", "sandbox.credentials.envVars: GITLAB_TOKEN not denied",
			"sandbox.credentials.envVars: OAUTH_TOKEN not denied", "sandbox.credentials.envVars: RTK_ANTHROPIC_API_KEY not denied",
			"sandbox.credentials.envVars: VAULT_TOKEN not denied",
			"sandbox.credentials.files: ~/.aws not denied", "sandbox.credentials.files: ~/.claude/.credentials.json not denied",
			"sandbox.credentials.files: ~/.config/fnox not denied", "sandbox.credentials.files: ~/.config/gh not denied",
			"sandbox.credentials.files: ~/.config/glab-cli not denied", "sandbox.credentials.files: ~/.docker/config.json not denied",
			"sandbox.credentials.files: ~/.kube not denied", "sandbox.credentials.files: ~/.netrc not denied",
			"sandbox.credentials.files: ~/.ssh not denied"}},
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
		{"mise share parent writable", change(t, func(s map[string]any) { allowWrite(s, "~/.local/share") }),
			[]string{"sandbox.filesystem.allowWrite: ~/.local/share must not be writable"}},
		{"home writable", change(t, func(s map[string]any) { allowWrite(s, "$HOME") }),
			[]string{"sandbox.filesystem.allowWrite: ~ must not be writable"}},
		{"mise installs writable", change(t, func(s map[string]any) { allowWrite(s, "~/.local/share/mise/installs") }),
			[]string{"sandbox.filesystem.allowWrite: ~/.local/share/mise/installs must not be writable"}},
		{"mise share written as an absolute path", change(t, func(s map[string]any) { allowWrite(s, "/home/quelquun/.local/share/mise") }),
			[]string{"sandbox.filesystem.allowWrite: ~/.local/share/mise must not be writable"}},
		{"absolute home writable", change(t, func(s map[string]any) { allowWrite(s, "/home/quelquun") }),
			[]string{"sandbox.filesystem.allowWrite: ~ must not be writable"}},
		{"mise trusted configs writable", change(t, func(s map[string]any) { allowWrite(s, "~/.local/state/mise/trusted-configs") }),
			[]string{"sandbox.filesystem.allowWrite: ~/.local/state/mise/trusted-configs must not be writable"}},
		{"mise state parent writable", change(t, func(s map[string]any) { allowWrite(s, "~/.local/state") }),
			[]string{"sandbox.filesystem.allowWrite: ~/.local/state must not be writable"}},
		{"root writable", change(t, func(s map[string]any) { allowWrite(s, "/") }),
			[]string{"sandbox.filesystem.allowWrite: / must not be writable"}},
		{"home parent writable", change(t, func(s map[string]any) { allowWrite(s, "/home") }),
			[]string{"sandbox.filesystem.allowWrite: /home must not be writable"}},
		{"task folders writable", change(t, func(s map[string]any) {
			allowWrite(s, "~/.local/state/mise/task-sources", "~/.local/state/mise/task-history/", "~/.local/state/mise/task-auto-outputs/x")
		}), nil},
		{"agent folders writable", change(t, func(s map[string]any) {
			allowWrite(s, "~/.local/share/mise-agent", "~/.cache/mise-agent", "~/.cache/agent", "~/.docker/buildx")
		}), nil},
		{"user caches writable", change(t, func(s map[string]any) {
			allowWrite(s, "~/.cache/prek", "$HOME/.cache/go-build/", "~/go/pkg/mod/x", "~/.cache/uv")
		}), []string{
			"sandbox.filesystem.allowWrite: ~/.cache/go-build must not be writable", "sandbox.filesystem.allowWrite: ~/.cache/prek must not be writable",
			"sandbox.filesystem.allowWrite: ~/.cache/uv must not be writable", "sandbox.filesystem.allowWrite: ~/go/pkg/mod/x must not be writable"}},
		{"cache parent writable", change(t, func(s map[string]any) { allowWrite(s, "~/.cache") }),
			[]string{"sandbox.filesystem.allowWrite: ~/.cache must not be writable"}},
		{"rtk key not denied", change(t, func(s map[string]any) {
			creds(s)["envVars"] = creds(s)["envVars"].([]any)[:4]
		}), []string{"sandbox.credentials.envVars: RTK_ANTHROPIC_API_KEY not denied"}},
		{"agent-env hook missing", strings.Replace(conforming, "agent-env", "tooling-status", 1),
			[]string{"hooks.SessionStart: lacks the command hook harness hook agent-env"}},
		{"agent-env hook not a command", strings.Replace(conforming, `"type":"command"`, `"type":"prompt"`, 1),
			[]string{"hooks.SessionStart: lacks the command hook harness hook agent-env"}},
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
	if !slices.IsSorted(got) || len(got) != 11 {
		t.Errorf("got %q", strings.Join(got, "|"))
	}
}
