package acceptance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Slug preuve: PRF-008. Same throwaway repository as PRF-001 (gateRepo): test:a writes the JUnit of a skipped test
// without exception, and GITHUB_STEP_SUMMARY names a file.

// [PRF-008]
func TestPRF008_TheBlockingLinesOfTheGateAreWrittenInTheJobSummary(t *testing.T) {
	l := gateRepo(t)
	summary := filepath.Join(t.TempDir(), "summary.md")

	code, out, errOut := gatePass(l, qualityGate, junitOneSkipped, "GITHUB_STEP_SUMMARY="+summary)
	if code == 0 {
		t.Errorf("the pass must fail: exit %d\n%s%s", code, out, errOut)
	}
	var skipped string
	for _, line := range strings.Split(out+errOut, "\n") {
		if strings.Contains(line, "SKIPPED") && strings.Contains(line, "test:a") {
			skipped = strings.TrimSpace(line)
			break
		}
	}
	if skipped == "" {
		t.Fatalf("no SKIPPED line for test:a in:\n%s%s", out, errOut)
	}

	data, err := os.ReadFile(summary) //nolint:gosec // G304: a file of the test's own temporary folder
	if err != nil {
		t.Fatalf("GITHUB_STEP_SUMMARY file not written: %v", err)
	}
	_, section, found := strings.Cut(string(data), "## La porte des tests")
	if !found {
		t.Fatalf("no section `## La porte des tests` in:\n%s", data)
	}
	if i := strings.Index(section, "\n## "); i >= 0 {
		section = section[:i]
	}
	if !strings.Contains(section, skipped) {
		t.Errorf("section lacks the line %q:\n%s", skipped, section)
	}
}
