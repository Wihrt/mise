package main

import (
	"bytes"
	"strings"
	"testing"
)

func noEnv(string) string { return "" }

func TestUsageNamesOnlyCoverageGate(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(nil, strings.NewReader(""), &stdout, &stderr, noEnv); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
	if got := stderr.String(); !strings.Contains(got, "\n       harness gate coverage ...\n       harness local ") {
		t.Errorf("usage = %q", got)
	}
}

func TestRun(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		stdin      string
		wantCode   int
		wantStdout string
	}{
		{"usage", []string{"hook"}, "", 2, ""},
		{"unknown hook", []string{"hook", "nope"}, "{}", 2, ""},
		{"unreadable input allows", []string{"hook", "never-merge"}, "not json", 0, ""},
		{"allowed call writes nothing", []string{"hook", "never-merge"}, `{"tool_name":"Bash","tool_input":{"command":"git status"}}`, 0, ""},
		{"denied call", []string{"hook", "never-merge"}, `{"tool_name":"Bash","tool_input":{"command":"gh pr merge 1"}}`, 0, `"permissionDecision":"deny"`},
		{"asked call", []string{"hook", "cluster-guard"}, `{"tool_name":"Bash","tool_input":{"command":"tofu apply"}}`, 0, `"permissionDecision":"ask"`},
		{"hinted call decides nothing", []string{"hook", "search-hint"}, `{"tool_name":"Grep","tool_input":{"pattern":"how is auth handled"}}`, 0, `{"hookSpecificOutput":{"hookEventName":"PreToolUse","additionalContext":"This search reads like a question`},
		{"exact search writes nothing", []string{"hook", "search-hint"}, `{"tool_name":"Grep","tool_input":{"pattern":"NewMergeStack"}}`, 0, ""},
		{"tooling-status with an unreadable input says nothing and does not refuse", []string{"hook", "tooling-status"}, "not json", 0, ""},
		{"tooling-status outside a repository says nothing", []string{"hook", "tooling-status"}, `{"hook_event_name":"SessionStart","cwd":"/nonexistent-dir-for-harness"}`, 0, ""},
		{"tooling-guard outside a repository allows", []string{"hook", "tooling-guard"}, `{"tool_name":"Bash","cwd":"/nonexistent-dir-for-harness","tool_input":{"command":"git commit -m \"feat: x\""}}`, 0, ""},
		{"shell-guard refuses a shell running a string", []string{"hook", "shell-guard"}, `{"tool_name":"Bash","tool_input":{"command":"bash -c ls"}}`, 0, `"permissionDecision":"deny"`},
		{"shell-guard lets a script run", []string{"hook", "shell-guard"}, `{"tool_name":"Bash","tool_input":{"command":"bash script.sh"}}`, 0, ""},
		{"role argument", []string{"hook", "agent-guard", "implementer"}, `{"tool_name":"Bash","tool_input":{"command":"git push"}}`, 0, "implementer must not push"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(tt.args, strings.NewReader(tt.stdin), &stdout, &stderr, noEnv)
			if code != tt.wantCode {
				t.Errorf("exit code = %d, want %d (stderr: %s)", code, tt.wantCode, stderr.String())
			}
			if tt.wantStdout == "" && stdout.Len() != 0 {
				t.Errorf("stdout = %q, want nothing", stdout.String())
			}
			if !strings.Contains(stdout.String(), tt.wantStdout) {
				t.Errorf("stdout = %q, want it to contain %q", stdout.String(), tt.wantStdout)
			}
		})
	}
}
