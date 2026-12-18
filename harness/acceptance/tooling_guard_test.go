package acceptance

import (
	"strings"
	"testing"
)

// guard feeds `harness hook tooling-guard` a Bash call and returns its decision and its output.
func guard(t *testing.T, cwd, command string) (string, string) {
	t.Helper()
	code, out, errOut := hookRun(t, cwd, "tooling-guard", bashInput(t, cwd, command))
	return decision(code, out), out + errOut
}

// failingRepo is a tooled "go" repository without its Renovate configuration: the audit is FAIL.
func failingRepo(t *testing.T) string {
	t.Helper()
	dir := tooledRepo(t, "go")
	mutate(t, dir, func(dir string) { run1(t, dir, "git", "rm", "-q", "renovate.json") })
	if tracked := run1(t, dir, "git", "ls-files", "stack.toml"); strings.TrimSpace(tracked) != "stack.toml" {
		t.Fatalf("the fixture must track stack.toml, got %q", tracked)
	}
	if code, out := tooling(t, dir); code != 1 || last(out) != "FAIL" {
		t.Fatalf("the fixture must fail the audit, got exit %d:\n%s", code, out)
	}
	return dir
}

func wantDecision(t *testing.T, cwd, command, want string) string {
	t.Helper()
	got, out := guard(t, cwd, command)
	if got != want {
		t.Errorf("%s: decision %q, want %q:\n%s", command, got, want, out)
	}
	return out
}

// [OUT-008]
func TestOUT008_OnlyToolingIsCommittedWhileTheAuditFails(t *testing.T) {
	dir := failingRepo(t)

	out := wantDecision(t, dir, `git commit -m "feat: x"`, "deny")
	if !strings.Contains(strings.ToLower(out), "renovate") {
		t.Errorf("the refusal does not cite the missing requirement:\n%s", out)
	}
	wantDecision(t, dir, `git commit -m "chore(tooling): x"`, "allow")
	wantDecision(t, dir, `git commit -m "docs: x"`, "allow")

	mutate(t, dir, func(dir string) { write(t, dir+"/renovate.json", "{\n  \"extends\": [\"config:recommended\"]\n}\n") })
	if code, out := tooling(t, dir); code != 0 || last(out) != "PASS" {
		t.Fatalf("the fixture must pass the audit again, got exit %d:\n%s", code, out)
	}
	wantDecision(t, dir, `git commit -m "feat: x"`, "allow")
}

// [OUT-009]
func TestOUT009_ACommitWithoutMessageOptionIsRefused(t *testing.T) {
	dir := failingRepo(t)

	out := wantDecision(t, dir, "git commit", "deny")
	if !strings.Contains(out, "-m") {
		t.Errorf("the refusal does not ask for -m:\n%s", out)
	}
}

func TestToolingGuard_ReadsTheCommitTheWayGitDoes(t *testing.T) {
	t.Run("-C judges the repository it names", func(t *testing.T) {
		failing := failingRepo(t)
		passing := tooledRepo(t, "go")
		wantDecision(t, passing, "git -C "+failing+` commit -m "feat: x"`, "deny")
	})
	t.Run("-am still gives the message", func(t *testing.T) {
		wantDecision(t, failingRepo(t), `git commit -am "feat: x"`, "deny")
	})
	t.Run("documentation is not docs", func(t *testing.T) {
		wantDecision(t, failingRepo(t), `git commit -m "documentation: x"`, "deny")
	})
	t.Run("chore(tooling-extra) is not chore(tooling)", func(t *testing.T) {
		wantDecision(t, failingRepo(t), `git commit -m "chore(tooling-extra): x"`, "deny")
	})
	t.Run("outside a git repository the commit passes", func(t *testing.T) {
		wantDecision(t, t.TempDir(), `git commit -m "feat: x"`, "allow")
	})
}
