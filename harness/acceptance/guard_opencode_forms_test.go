package acceptance

import (
	"path/filepath"
	"testing"
)

// [OCB-017]
func TestOCB017_OpenCodeOnlyCallFormsAreJudgedLikeTheirClaudeCodeEquivalent(t *testing.T) {
	clone, worktree := worktreeRepo(t)
	inClone := filepath.Join(clone, "notes.txt")
	patch := func(op, path string) string {
		body := "-old\n+new\n"
		if op == "Add" {
			body = "+line\n"
		}
		return "*** Begin Patch\n*** " + op + " File: " + path + "\n@@\n" + body + "*** End Patch"
	}

	denied := []struct {
		name, tool, cwd string
		input           map[string]string
		claude          string // the equivalent Claude Code call, its JSON
		claudeDir       string
	}{
		{
			name: "patch touching a file of the main checkout", tool: "patch", cwd: worktree,
			input:  map[string]string{"patchText": patch("Update", inClone)},
			claude: fileInput(t, worktree, "Write", inClone), claudeDir: worktree,
		},
		{
			name: "write with a relative path from the main checkout", tool: "write", cwd: clone,
			input:  map[string]string{"path": "notes.txt", "content": "x"},
			claude: fileInput(t, clone, "Write", inClone), claudeDir: clone,
		},
		{
			name: "shell commit with a workdir on the main checkout", tool: "shell", cwd: worktree,
			input:  map[string]string{"command": "git commit -m x", "workdir": clone},
			claude: bashInput(t, clone, "git commit -m x"), claudeDir: clone,
		},
	}
	for _, c := range denied {
		t.Run(c.name, func(t *testing.T) {
			want := claudeVerdict(t, c.claudeDir, c.claude)
			if want.Decision != "deny" {
				t.Fatalf("Claude Code decision %q, want deny (reason %q)", want.Decision, want.Reason)
			}
			got := opencodeVerdict(t, c.cwd, c.tool, c.input)
			if got.Decision != "deny" {
				t.Errorf("OpenCode decision %q, want deny", got.Decision)
			}
			if got.Reason != want.Reason {
				t.Errorf("OpenCode reason %q, Claude Code %q", got.Reason, want.Reason)
			}
		})
	}

	t.Run("patch touching only files of the worktree", func(t *testing.T) {
		got := opencodeVerdict(t, worktree, "patch", map[string]string{"patchText": patch("Add", filepath.Join(worktree, "new.txt"))})
		if got.Decision != "allow" {
			t.Errorf("OpenCode decision %q (reason %q), want allow", got.Decision, got.Reason)
		}
	})
}
