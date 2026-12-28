package acceptance

import (
	"encoding/json"
	"strings"
	"testing"
)

// Slug chaine-lue: ALG-001 to ALG-004, ALG-008 to ALG-010. Boundary: the hooks shell-guard, never-merge and git-bypass-guard.

// verdict returns the permissionDecision of a PreToolUse hook ("allow" when it printed none) and its reason.
func verdict(t *testing.T, dir, hook, command string) (string, string, string) {
	t.Helper()
	code, out, errOut := hookRun(t, dir, hook, bashInput(t, dir, command))
	all := out + errOut
	if code != 0 {
		t.Fatalf("hook %s exited %d:\n%s", hook, code, all)
	}
	var res struct {
		Output struct {
			Decision string `json:"permissionDecision"`
			Reason   string `json:"permissionDecisionReason"`
		} `json:"hookSpecificOutput"`
	}
	if json.Unmarshal([]byte(out), &res) != nil || res.Output.Decision == "" {
		return "allow", "", all
	}
	return res.Output.Decision, res.Output.Reason, all
}

// [ALG-001]
func TestALG001_ALiteralStringPassesWhenItsCommandWould(t *testing.T) {
	_, worktree := worktreeRepo(t)
	if got, _, all := verdict(t, worktree, "shell-guard", `bash -c 'go test ./...'`); got != "allow" {
		t.Errorf("decision %q, want allow:\n%s", got, all)
	}
}

// [ALG-002]
func TestALG002_AMergeInALiteralStringStaysRefused(t *testing.T) {
	dir := depot(t, "git@github.com:acme/app.git")
	if got, _, all := verdict(t, dir, "never-merge", `bash -c 'gh pr merge 12'`); got != "deny" {
		t.Errorf("decision %q, want deny:\n%s", got, all)
	}
}

// [ALG-003]
func TestALG003_AGitBypassInALiteralStringStaysRefused(t *testing.T) {
	_, worktree := worktreeRepo(t)
	if got, _, all := verdict(t, worktree, "git-bypass-guard", `sh -c 'git commit --no-verify -m x'`); got != "deny" {
		t.Errorf("decision %q, want deny:\n%s", got, all)
	}
}

// [ALG-004]
func TestALG004_AnUnreadableStringAsksForConfirmation(t *testing.T) {
	_, worktree := worktreeRepo(t)
	for _, command := range []string{`bash -c "$CMD"`, `CMD="$(cat plan.txt)"; bash -c "$CMD"`} {
		t.Run(command, func(t *testing.T) {
			got, reason, all := verdict(t, worktree, "shell-guard", command)
			if got != "ask" {
				t.Fatalf("decision %q, want ask:\n%s", got, all)
			}
			low := strings.ToLower(reason)
			if !strings.Contains(low, "lire") && !strings.Contains(low, "read") {
				t.Errorf("the request must say the guards cannot read the string:\n%s", reason)
			}
		})
	}
}

// [ALG-008]
func TestALG008_AVariableGivenByTheCallIsRead(t *testing.T) {
	_, worktree := worktreeRepo(t)
	if got, _, all := verdict(t, worktree, "shell-guard", `CMD='go test ./...'; bash -c "$CMD"`); got != "allow" {
		t.Errorf("decision %q, want allow without a request:\n%s", got, all)
	}
}

// [ALG-009]
func TestALG009_AMergeThroughAVariableStaysRefused(t *testing.T) {
	dir := depot(t, "git@github.com:acme/app.git")
	if got, _, all := verdict(t, dir, "never-merge", `CMD='gh pr merge 12'; bash -c "$CMD"`); got != "deny" {
		t.Errorf("decision %q, want deny:\n%s", got, all)
	}
}

// [ALG-010]
func TestALG010_AVariableAssignedTwiceIsUnreadable(t *testing.T) {
	_, worktree := worktreeRepo(t)
	if got, _, all := verdict(t, worktree, "shell-guard", `CMD='go vet ./...'; CMD='go test ./...'; bash -c "$CMD"`); got != "ask" {
		t.Errorf("decision %q, want ask:\n%s", got, all)
	}
}
