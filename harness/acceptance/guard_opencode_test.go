package acceptance

import (
	"bytes"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// claudeGuards are the guards `harness guard` runs on each call: the Claude Code side of a call goes through each of them.
var claudeGuards = []string{"require-worktree", "config-guard", "never-merge", "cluster-guard", "shell-guard", "git-bypass-guard", "tooling-guard"}

// verdict is a decision with its reason.
type verdict struct{ Decision, Reason string }

// claudeVerdict runs the Claude Code PreToolUse JSON through every guard of claudeGuards and keeps the strongest
// answer: deny over ask over allow, with the reason of the guard that gave it.
func claudeVerdict(t *testing.T, dir, input string) verdict {
	t.Helper()
	rank := map[string]int{"allow": 0, "ask": 1, "deny": 2}
	res := verdict{Decision: "allow"}
	for _, g := range claudeGuards {
		code, out, errOut := hookRun(t, dir, g, input)
		if code != 0 {
			t.Fatalf("harness hook %s: exit %d\n%s%s", g, code, out, errOut)
		}
		if strings.TrimSpace(out) == "" {
			continue
		}
		var parsed struct {
			Output struct {
				Decision string `json:"permissionDecision"`
				Reason   string `json:"permissionDecisionReason"`
			} `json:"hookSpecificOutput"`
		}
		if err := json.Unmarshal([]byte(out), &parsed); err != nil {
			t.Fatalf("harness hook %s: unreadable output %q: %v", g, out, err)
		}
		d := parsed.Output.Decision
		if d == "" {
			d = "allow"
		}
		if rank[d] > rank[res.Decision] {
			res = verdict{d, parsed.Output.Reason}
		}
	}
	return res
}

// opencodeVerdict runs the OpenCode call through `harness guard --agent opencode`.
func opencodeVerdict(t *testing.T, dir, tool string, input map[string]string) verdict {
	t.Helper()
	in, err := json.Marshal(map[string]any{"tool": tool, "input": input, "cwd": dir})
	if err != nil {
		t.Fatal(err)
	}
	code, out := runIn(t, dir, string(in), harness, "guard", "--agent", "opencode")
	if code != 0 {
		t.Fatalf("harness guard --agent opencode: exit %d\n%s", code, out)
	}
	var res struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("harness guard --agent opencode: unreadable output %q: %v", out, err)
	}
	return verdict{res.Decision, res.Reason}
}

// runIn runs name in dir with stdin and returns the exit code and the standard output.
func runIn(t *testing.T, dir, stdin, name string, args ...string) (int, string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), name, args...) //nolint:gosec // G204: the tests choose the command
	var out, errOut bytes.Buffer
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr = dir, strings.NewReader(stdin), &out, &errOut
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0, out.String()
	case errors.As(err, &exit):
		return exit.ExitCode(), out.String() + errOut.String()
	default:
		t.Fatalf("%s %v: %v", name, args, err)
		return 0, ""
	}
}

// fileInput is the PreToolUse JSON Claude Code sends a hook for an Edit or Write call.
func fileInput(t *testing.T, cwd, tool, path string) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"hook_event_name": "PreToolUse",
		"tool_name":       tool,
		"cwd":             cwd,
		"tool_input":      map[string]string{"file_path": path},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// [OCB-008]
func TestOCB008_AGuardJudgesAnOpenCodeCallLikeAClaudeCodeCall(t *testing.T) {
	clone, worktree := worktreeRepo(t)
	inClone := filepath.Join(clone, "notes.txt")
	inWorktree := filepath.Join(worktree, "notes.txt")

	type call struct {
		name string
		// Claude Code form
		claudeTool, claudeFile, command string
		// OpenCode form
		opencodeTool string
		cwd          string
		want         string
	}
	calls := []call{
		{name: "git-bypass-guard refuses", command: "git push --no-verify", cwd: worktree, want: "deny"},
		{name: "shell-guard refuses", command: `bash -c "ls"`, cwd: worktree, want: "deny"},
		{name: "cluster-guard asks", command: "kubectl --context prod delete ns x", cwd: worktree, want: "ask"},
		{name: "harmless command", command: "ls -la", cwd: worktree, want: "allow"},
		{name: "write in the main checkout", claudeTool: "Write", opencodeTool: "write", claudeFile: inClone, cwd: clone, want: "deny"},
		{name: "edit in the main checkout", claudeTool: "Edit", opencodeTool: "edit", claudeFile: inClone, cwd: clone, want: "deny"},
		{name: "write in a worktree", claudeTool: "Write", opencodeTool: "write", claudeFile: inWorktree, cwd: worktree, want: "allow"},
		{name: "edit in a worktree", claudeTool: "Edit", opencodeTool: "edit", claudeFile: inWorktree, cwd: worktree, want: "allow"},
	}
	for _, c := range calls {
		t.Run(c.name, func(t *testing.T) {
			var claudeIn, tool string
			var input map[string]string
			if c.command != "" {
				claudeIn, tool, input = bashInput(t, c.cwd, c.command), "shell", map[string]string{"command": c.command}
			} else {
				claudeIn, tool, input = fileInput(t, c.cwd, c.claudeTool, c.claudeFile), c.opencodeTool, map[string]string{"path": c.claudeFile}
			}
			want := claudeVerdict(t, c.cwd, claudeIn)
			if want.Decision != c.want {
				t.Fatalf("Claude Code decision %q, want %q (reason %q)", want.Decision, c.want, want.Reason)
			}
			got := opencodeVerdict(t, c.cwd, tool, input)
			if got.Decision != want.Decision {
				t.Errorf("OpenCode decision %q, Claude Code %q", got.Decision, want.Decision)
			}
			if want.Decision != "allow" && got.Reason != want.Reason {
				t.Errorf("OpenCode reason %q, Claude Code %q", got.Reason, want.Reason)
			}
		})
	}
}
