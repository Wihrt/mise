package acceptance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Slug preuve: PRF-005. Same throwaway repository as PRF-001 (gateRepo): its range already removes the suites of the
// base from CHECK_TASKS, and a commit adds an entry under [exceptions] of stack.toml (the skipped test of PRF-002, so the entry is not stale).

// ruleLines returns the lines of the text that carry RULE FILE.
func ruleLines(text string) []string {
	var found []string
	for _, l := range strings.Split(text, "\n") {
		if strings.Contains(l, "RULE FILE") {
			found = append(found, l)
		}
	}
	return found
}

func namesRule(lines []string, name string) bool {
	for _, l := range lines {
		if strings.Contains(l, name) {
			return true
		}
	}
	return false
}

// [PRF-005]
func TestPRF005_ThePassShowsWhatTheMergeRequestChangesToItsRuleWithoutRefusing(t *testing.T) {
	l := gateRepo(t)
	l.change(files{"stack.toml": exceptionT2})
	summary := filepath.Join(t.TempDir(), "summary.md")

	code, out, errOut := gatePass(l, qualityGate, junitOneSkipped, "GITHUB_STEP_SUMMARY="+summary)
	if code != 0 {
		t.Errorf("the RULE FILE lines alone must not fail the pass: exit %d\n%s%s", code, out, errOut)
	}
	lines := ruleLines(out + errOut)
	for _, name := range []string{"mise.toml", "stack.toml"} {
		if !namesRule(lines, name) {
			t.Errorf("no RULE FILE line names %s in:\n%s%s", name, out, errOut)
		}
	}

	data, err := os.ReadFile(summary) //nolint:gosec // G304: a file of the test's own temporary folder
	if err != nil {
		t.Fatalf("GITHUB_STEP_SUMMARY file not written: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "La règle a changé") {
		t.Errorf("the summary has no section « La règle a changé »:\n%s", content)
	}
	summaryLines := ruleLines(content)
	for _, name := range []string{"mise.toml", "stack.toml"} {
		if !namesRule(summaryLines, name) {
			t.Errorf("the summary has no RULE FILE line naming %s:\n%s", name, content)
		}
	}
}
