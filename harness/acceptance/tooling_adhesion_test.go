package acceptance

import (
	"strings"
	"testing"
)

// noStackRepo is a failing repository whose index no longer holds stack.toml: the audit still fails.
func noStackRepo(t *testing.T) string {
	t.Helper()
	dir := failingRepo(t)
	mutate(t, dir, func(dir string) { run1(t, dir, "git", "rm", "-q", "stack.toml") })
	if code, out := tooling(t, dir); code != 1 || last(out) != "FAIL" {
		t.Fatalf("the fixture must fail the audit, got exit %d:\n%s", code, out)
	}
	return dir
}

// [ALG-011]
func TestALG011_WithoutStackTomlTheToolingRuleAdvises(t *testing.T) {
	dir := noStackRepo(t)

	got, out := guard(t, dir, `git commit -m "feat: x"`)
	if got != "allow" {
		t.Errorf("decision %q, want allow:\n%s", got, out)
	}
	if !strings.Contains(out, "repo-init") {
		t.Errorf("no advice names repo-init:\n%s", out)
	}
}

// [ALG-012]
func TestALG012_WithStackTomlTheToolingRuleStillRefuses(t *testing.T) {
	dir := failingRepo(t)
	if tracked := run1(t, dir, "git", "ls-files", "stack.toml"); strings.TrimSpace(tracked) != "stack.toml" {
		t.Fatalf("the fixture must track stack.toml, got %q", tracked)
	}

	out := wantDecision(t, dir, `git commit -m "feat: x"`, "deny")
	if !strings.Contains(strings.ToLower(out), "renovate") {
		t.Errorf("the refusal does not cite the missing requirement:\n%s", out)
	}
}
