package acceptance

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// guardDecision runs config-guard on one tool call and returns the verdict
// ("" when the hook printed nothing, i.e. allowed) and its reason.
func guardDecision(t *testing.T, dir, tool, path string) (string, string) {
	t.Helper()
	code, out, errOut := hookRun(t, dir, "config-guard", editInput(t, tool, dir, path))
	if code != 0 {
		t.Fatalf("exit code %d, stderr:\n%s", code, errOut)
	}
	if strings.TrimSpace(out) == "" {
		return "", ""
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
	return parsed.HookSpecificOutput.Decision, parsed.HookSpecificOutput.Reason
}

func seedFiles(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// [ALG-005]
func TestALG005_CreatingConfigFileAsksNothing(t *testing.T) {
	dir := t.TempDir()
	seedFiles(t, dir, "README.md") // a repository, without pyproject.toml
	decision, reason := guardDecision(t, dir, "Write", filepath.Join(dir, "pyproject.toml"))
	if decision == "ask" || decision == "deny" {
		t.Errorf("creating pyproject.toml: decision %q, want allowed:\n%s", decision, reason)
	}
}

// [ALG-006]
func TestALG006_EditingMiseOrStackAsksNothing(t *testing.T) {
	dir := t.TempDir()
	seedFiles(t, dir, "mise.toml", "stack.toml")
	for _, f := range []string{"mise.toml", "stack.toml"} {
		t.Run(f, func(t *testing.T) {
			decision, reason := guardDecision(t, dir, "Edit", filepath.Join(dir, f))
			if decision == "ask" || decision == "deny" {
				t.Errorf("editing %s: decision %q, want allowed:\n%s", f, decision, reason)
			}
		})
	}
}

// [ALG-007]
func TestALG007_EditingExistingLinterConfigAlwaysAsks(t *testing.T) {
	dir := t.TempDir()
	seedFiles(t, dir, ".golangci.yml", "pyproject.toml")
	for _, f := range []string{".golangci.yml", "pyproject.toml"} {
		t.Run(f, func(t *testing.T) {
			decision, reason := guardDecision(t, dir, "Edit", filepath.Join(dir, f))
			if decision != "ask" {
				t.Errorf("editing %s: decision %q, want ask", f, decision)
			}
			if !strings.Contains(reason, f) {
				t.Errorf("reason does not name %q:\n%s", f, reason)
			}
		})
	}
}
