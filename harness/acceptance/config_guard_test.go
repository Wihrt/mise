package acceptance

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// editInput is the PreToolUse JSON Claude Code sends a hook for a file-writing tool.
func editInput(t *testing.T, tool, cwd, path string) string {
	t.Helper()
	key := "file_path"
	if tool == "NotebookEdit" {
		key = "notebook_path"
	}
	b, err := json.Marshal(map[string]any{
		"hook_event_name": "PreToolUse",
		"tool_name":       tool,
		"cwd":             cwd,
		"tool_input":      map[string]any{key: path},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// [CFG-001]
func TestCFG001_QualityConfigWritesAskForConfirmation(t *testing.T) {
	dir := t.TempDir()
	files := []string{
		".golangci.yml",
		"ruff.toml",
		"pyproject.toml",
		".pre-commit-config.yaml",
		"mise.toml",
		"mise-tasks/lint/shellcheck",
		"mise-tasks/test/go",
		"mise-tasks/mutation",
		"mise-tasks/mutation/go",
		".github/workflows/ci.yml",
		".gitlab-ci.yml",
		".gitlab/ci/build.yml",
		"renovate.json",
		".coveragerc",
		".gremlins.yaml",
		"stack.toml",
		"svc/api/pyproject.toml",
		".claude/worktrees/x/mise-tasks/test/go",
		".claude/worktrees/x/mise-tasks/mutation/go",
	}
	for _, tool := range []string{"Edit", "Write", "NotebookEdit"} {
		for _, f := range files {
			for _, form := range []string{"absolute", "relative"} {
				if form == "relative" && strings.Contains(f, ".claude/worktrees") {
					continue
				}
				path := filepath.Join(dir, f)
				if form == "relative" {
					path = f
				}
				t.Run(tool+"/"+form+"/"+f, func(t *testing.T) {
					code, out, errOut := hookRun(t, dir, "config-guard", editInput(t, tool, dir, path))
					if code != 0 {
						t.Fatalf("exit code %d, stderr:\n%s", code, errOut)
					}
					var parsed struct {
						HookSpecificOutput struct {
							Decision string `json:"permissionDecision"`
							Reason   string `json:"permissionDecisionReason"`
						} `json:"hookSpecificOutput"`
					}
					if err := json.Unmarshal([]byte(out), &parsed); err != nil {
						t.Fatalf("output is not a hook decision (%v):\n%s", err, out)
					}
					if parsed.HookSpecificOutput.Decision != "ask" {
						t.Errorf("permissionDecision = %q, want ask:\n%s", parsed.HookSpecificOutput.Decision, out)
					}
					if !strings.Contains(parsed.HookSpecificOutput.Reason, filepath.Base(f)) {
						t.Errorf("reason does not name %q:\n%s", filepath.Base(f), parsed.HookSpecificOutput.Reason)
					}
				})
			}
		}
	}
}

// [CFG-002]
func TestCFG002_OtherFilesAndToolsPass(t *testing.T) {
	dir := t.TempDir()
	inputs := map[string]string{
		"Edit main.go":        editInput(t, "Edit", dir, filepath.Join(dir, "main.go")),
		"Edit docs/mise.md":   editInput(t, "Edit", dir, filepath.Join(dir, "docs/mise.md")),
		"Edit harness/go.mod": editInput(t, "Edit", dir, filepath.Join(dir, "harness/go.mod")),
		"Bash":                bashInput(t, dir, "ls -la"),
	}
	for name, input := range inputs {
		t.Run(name, func(t *testing.T) {
			code, out, errOut := hookRun(t, dir, "config-guard", input)
			if code != 0 {
				t.Errorf("exit code %d, stderr:\n%s", code, errOut)
			}
			if strings.TrimSpace(out) != "" {
				t.Errorf("output not empty:\n%s", out)
			}
		})
	}
}

// [CFG-003]
func TestCFG003_HookIsWiredInSettings(t *testing.T) {
	var settings struct {
		Hooks struct {
			PreToolUse []struct {
				Matcher string `json:"matcher"`
				Hooks   []struct {
					Command string `json:"command"`
				} `json:"hooks"`
			} `json:"PreToolUse"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal([]byte(read(t, "../../claude/settings.json")), &settings); err != nil {
		t.Fatal(err)
	}
	for _, entry := range settings.Hooks.PreToolUse {
		re, err := regexp.Compile("^(?:" + entry.Matcher + ")$")
		if err != nil {
			continue
		}
		if !re.MatchString("Edit") || !re.MatchString("Write") || !re.MatchString("NotebookEdit") {
			continue
		}
		for _, h := range entry.Hooks {
			if h.Command == "~/.local/bin/harness hook config-guard" {
				return
			}
		}
	}
	t.Error("no PreToolUse entry whose matcher covers Edit, Write and NotebookEdit runs ~/.local/bin/harness hook config-guard")
}
