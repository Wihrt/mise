package acceptance

import (
	"os"
	"strings"
	"testing"
)

// readRepoFile reads a versioned file of the repository; go test runs in harness/acceptance.
func readRepoFile(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile("../../" + rel)
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

// DIA-007: the flow requires and consumes the diagram.
func TestDIA007_FlowRequiresAndConsumesDiagram(t *testing.T) {
	claude := readRepoFile(t, "claude/CLAUDE.md")
	_, after, ok := strings.Cut(claude, "\n## Development\n")
	if !ok {
		t.Fatal("CLAUDE.md has no ## Development section")
	}
	dev, _, _ := strings.Cut(after, "\n## ")
	if !strings.Contains(dev, "## Diagramme") {
		t.Errorf("Development section does not require a `## Diagramme` section")
	}
	if !strings.Contains(dev, "Go") && !strings.Contains(dev, "Python") && !strings.Contains(dev, "repo-stack") {
		t.Errorf("Development section does not tie `## Diagramme` to Go/Python or repo-stack")
	}

	skill := readRepoFile(t, "claude/skills/stacked-tdd-mr/SKILL.md")
	var step string
	for _, line := range strings.Split(skill, "\n") {
		if strings.HasPrefix(line, "8. **End.**") {
			step = line
		}
	}
	if step == "" {
		t.Fatal("SKILL.md has no step 8 line `8. **End.**`")
	}
	low := strings.ToLower(step)
	for _, tok := range []string{"harness diagram", "--spec"} {
		if !strings.Contains(step, tok) {
			t.Errorf("step 8 does not contain %q", tok)
		}
	}
	if !strings.Contains(low, "status report") {
		t.Errorf("step 8 does not mention the status report")
	}
	if !strings.Contains(low, "final review") {
		t.Errorf("step 8 does not mention the final review")
	}
}
