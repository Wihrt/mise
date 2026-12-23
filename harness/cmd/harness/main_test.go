package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/app"
)

func noEnv(string) string { return "" }

func TestUsageNamesNoMovedSubcommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(nil, strings.NewReader(""), &stdout, &stderr, noEnv); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
	got := stderr.String()
	if !strings.Contains(got, "usage: harness hook <name> [argument]\n       harness check <run|verify> ...\n       harness merge-stack") {
		t.Errorf("usage = %q", got)
	}
	for _, moved := range []string{"gate", "diagram", "criteria", "lint", "local", "summary"} {
		if strings.Contains(got, moved) {
			t.Errorf("usage names %q: %q", moved, got)
		}
	}
}

func TestRunRejectsMovedSubcommand(t *testing.T) {
	for _, args := range [][]string{{"gate"}, {"diagram"}, {"criteria"}, {"lint"}, {"local"}, {"check", "summary"}} {
		var stdout, stderr bytes.Buffer
		if code := run(args, strings.NewReader(""), &stdout, &stderr, noEnv); code != 2 || !strings.Contains(stderr.String(), "usage:") || stdout.Len() != 0 {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, stdout.String(), stderr.String())
		}
	}
}

func TestHookNamesMatchPolicy(t *testing.T) {
	for _, name := range app.HookNames {
		if name == "tooling-status" || name == "agent-env" {
			continue // not a policy: run answers it directly
		}
		if policy(name, "", func(string) string { return "" }) == nil {
			t.Errorf("hook %q has no policy", name)
		}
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
		{"allowed call writes nothing", []string{"hook", "never-merge"}, `{"tool_name":"Bash","tool_input":{"command":"git status"}}`, 0, ""},
		{"denied call", []string{"hook", "never-merge"}, `{"tool_name":"Bash","tool_input":{"command":"gh pr merge 1"}}`, 0, `"permissionDecision":"deny"`},
		{"asked call", []string{"hook", "cluster-guard"}, `{"tool_name":"Bash","tool_input":{"command":"tofu apply"}}`, 0, `"permissionDecision":"ask"`},
		{"hinted call decides nothing", []string{"hook", "search-hint"}, `{"tool_name":"Grep","tool_input":{"pattern":"how is auth handled"}}`, 0, `{"hookSpecificOutput":{"hookEventName":"PreToolUse","additionalContext":"This search reads like a question`},
		{"exact search writes nothing", []string{"hook", "search-hint"}, `{"tool_name":"Grep","tool_input":{"pattern":"NewMergeStack"}}`, 0, ""},
		{"tooling-status with an unreadable input says nothing and does not refuse", []string{"hook", "tooling-status"}, "not json", 0, ""},
		{"tooling-status outside a repository says nothing", []string{"hook", "tooling-status"}, `{"hook_event_name":"SessionStart","cwd":"/nonexistent-dir-for-harness"}`, 0, ""},
		{"agent-env without an env file says nothing", []string{"hook", "agent-env"}, "", 0, ""},
		{"tooling-guard outside a repository allows", []string{"hook", "tooling-guard"}, `{"tool_name":"Bash","cwd":"/nonexistent-dir-for-harness","tool_input":{"command":"git commit -m \"feat: x\""}}`, 0, ""},
		{"shell-guard refuses a shell running a string", []string{"hook", "shell-guard"}, `{"tool_name":"Bash","tool_input":{"command":"bash -c ls"}}`, 0, `"permissionDecision":"deny"`},
		{"shell-guard lets a script run", []string{"hook", "shell-guard"}, `{"tool_name":"Bash","tool_input":{"command":"bash script.sh"}}`, 0, ""},
		{"git-bypass-guard refuses --no-verify", []string{"hook", "git-bypass-guard"}, `{"tool_name":"Bash","tool_input":{"command":"git commit --no-verify"}}`, 0, `"permissionDecision":"deny"`},
		{"git-bypass-guard lets a commit run", []string{"hook", "git-bypass-guard"}, `{"tool_name":"Bash","tool_input":{"command":"git commit -m x"}}`, 0, ""},
		{"config-guard asks for a lint configuration", []string{"hook", "config-guard"}, `{"tool_name":"Write","tool_input":{"file_path":"mise.toml"}}`, 0, `"permissionDecision":"ask"`},
		{"role argument", []string{"hook", "agent-guard", "implementer"}, `{"tool_name":"Bash","tool_input":{"command":"git push"}}`, 0, "implementer must not push"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if strings.Contains(tt.name, "hinted call") {
				bin := t.TempDir()
				if err := os.WriteFile(filepath.Join(bin, "semble"), []byte("#!/bin/sh\n"), 0o755); err != nil { //nolint:gosec // G306: a fake executable
					t.Fatal(err)
				}
				t.Setenv("PATH", bin)
			}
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

func TestRunUnreadableInputDenies(t *testing.T) {
	tests := []struct {
		name, hook, stdin string
		denied            bool
	}{
		{"never-merge, not JSON", "never-merge", "not json", true},
		{"never-merge, empty", "never-merge", "", true},
		{"config-guard, not JSON", "config-guard", "not json", true},
		{"config-guard, empty", "config-guard", "", true},
		{"search-hint only hints", "search-hint", "not json", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := run([]string{"hook", tt.hook}, strings.NewReader(tt.stdin), &stdout, &stderr, noEnv); code != 0 {
				t.Fatalf("exit %d: %s", code, stderr.String())
			}
			want := `"permissionDecision":"deny","permissionDecisionReason":"harness: unreadable hook input: decode hook input: `
			if got := stdout.String(); tt.denied != strings.Contains(got, want) || !tt.denied && got != "" {
				t.Errorf("stdout = %q, denied want %v", got, tt.denied)
			}
		})
	}
}

// inRepoWithOrigin changes to a new repository whose origin is url.
func inRepoWithOrigin(t *testing.T, url string) {
	t.Helper()
	dir := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", url}} {
		if out, err := exec.CommandContext(context.Background(), "git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil { //nolint:gosec // G204: fixed test arguments
			t.Fatalf("git %v: %s: %v", args, out, err)
		}
	}
	t.Chdir(dir)
}

func TestCleanupFailsOnAnUnknownForgeHost(t *testing.T) {
	inRepoWithOrigin(t, "https://nowhere.example/x/y.git")
	var stdout bytes.Buffer
	env := func(k string) string {
		if k == "CLAUDE_LOCAL_DIR" {
			return t.TempDir()
		}
		return ""
	}
	if code := run([]string{"cleanup"}, strings.NewReader(""), &stdout, &bytes.Buffer{}, env); code != 1 || !strings.HasPrefix(stdout.String(), "FAIL ") {
		t.Errorf("code %d, stdout %q", code, stdout.String())
	}
}

func TestCleanupAsksGlabOnAGitLabOrigin(t *testing.T) {
	inRepoWithOrigin(t, "git@gitlab.com:x/y.git")
	// The fetch of cleanup reaches an empty bare repository through a stand-in ssh.
	bare := t.TempDir()
	if out, err := exec.CommandContext(context.Background(), "git", "init", "-q", "--bare", bare).CombinedOutput(); err != nil { //nolint:gosec // G204: fixed test arguments
		t.Fatalf("git init: %s: %v", out, err)
	}
	ssh := filepath.Join(t.TempDir(), "ssh")
	script := "#!/bin/sh\nfor last; do :; done\neval \"set -- $last\"\nexec git \"${1#git-}\" '" + bare + "'\n"
	if err := os.WriteFile(ssh, []byte(script), 0o700); err != nil { //nolint:gosec // G306: a stand-in executable
		t.Fatal(err)
	}
	t.Setenv("GIT_SSH_COMMAND", ssh)
	bin := t.TempDir()
	if err := os.WriteFile(bin+"/glab", []byte("#!/bin/sh\necho 'glab refused' >&2\nexit 1\n"), 0o700); err != nil { //nolint:gosec // G306: a stand-in executable
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	var stdout bytes.Buffer
	env := func(k string) string {
		if k == "CLAUDE_LOCAL_DIR" {
			return t.TempDir()
		}
		return ""
	}
	if code := run([]string{"cleanup"}, strings.NewReader(""), &stdout, &bytes.Buffer{}, env); code != 1 || !strings.Contains(stdout.String(), "glab refused") {
		t.Errorf("code %d, stdout %q", code, stdout.String())
	}
}

func TestCleanupFailsWithoutACurrentDirectory(t *testing.T) {
	gone := t.TempDir() + "/gone"
	if err := os.Mkdir(gone, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(gone)
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	if code := run([]string{"cleanup"}, strings.NewReader(""), &bytes.Buffer{}, &stderr, noEnv); code != 1 || !strings.Contains(stderr.String(), "harness:") {
		t.Errorf("code %d, stderr %q", code, stderr.String())
	}
}

func TestVersionPrintsDev(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"version"}, strings.NewReader(""), &stdout, &stderr, noEnv); code != 0 {
		t.Fatalf("exit %d, want 0", code)
	}
	if got := stdout.String(); got != "dev\n" {
		t.Errorf("stdout = %q, want %q", got, "dev\n")
	}
}

func TestLocalDir(t *testing.T) {
	env := map[string]string{"HOME": "/home/u", "CLAUDE_LOCAL_DIR": "/elsewhere"}
	if got := localDir(func(k string) string { return env[k] }); got != "/elsewhere" {
		t.Errorf("with CLAUDE_LOCAL_DIR: %q", got)
	}
	delete(env, "CLAUDE_LOCAL_DIR")
	if got := localDir(func(k string) string { return env[k] }); got != "/home/u/.claude/local" {
		t.Errorf("without it: %q", got)
	}
}

func TestAgentEnvHookWritesTheEnvFileNamedByTheEnvironment(t *testing.T) {
	file := filepath.Join(t.TempDir(), "env")
	env := map[string]string{"HOME": "/h", "CLAUDE_ENV_FILE": file}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"hook", "agent-env"}, strings.NewReader(""), &stdout, &stderr, func(k string) string { return env[k] }); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	data, err := os.ReadFile(file) //nolint:gosec // G304: a temporary file of the test
	if err != nil || !strings.Contains(string(data), "export GOCACHE='/h/.cache/agent/go-build'\n") {
		t.Errorf("env file %q, err %v", data, err)
	}
}
