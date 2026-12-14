package acceptance

import (
	"strings"
	"testing"
)

// [DIA-007]
// DIA-007: the flow requires and consumes the diagram.
func TestDIA007_FlowRequiresAndConsumesDiagram(t *testing.T) {
	claude := read(t, "../../claude/CLAUDE.md")
	_, after, ok := strings.Cut(claude, "\n## Development\n")
	if !ok {
		t.Fatal("CLAUDE.md has no ## Development section")
	}
	dev, _, _ := strings.Cut(after, "\n## ")
	var bullet string
	for _, line := range strings.Split(dev, "\n") {
		if strings.Contains(line, "## Diagramme") {
			bullet = line
		}
	}
	if bullet == "" {
		t.Fatal("Development section does not require a `## Diagramme` section")
	}
	for _, tok := range []string{"Go", "Python"} {
		if !strings.Contains(bullet, tok) {
			t.Errorf("the `## Diagramme` bullet does not mention %q", tok)
		}
	}

	skill := read(t, "../../claude/skills/stacked-tdd-mr/SKILL.md")
	var step string
	for _, line := range strings.Split(skill, "\n") {
		if strings.HasPrefix(line, "8. **End.**") {
			step = line
		}
	}
	if step == "" {
		t.Fatal("SKILL.md has no step 8 line `8. **End.**`")
	}
	_, span, ok := strings.Cut(step, "harness diagram")
	if !ok {
		t.Fatal("step 8 does not contain \"harness diagram\"")
	}
	span, _, _ = strings.Cut(span, "Then watch CI")
	span = "harness diagram" + span
	for _, tok := range []string{"--spec", "--base", "top of the stack", "status report", "final review brief", "before"} {
		if !strings.Contains(span, tok) {
			t.Errorf("step 8 diagram span does not contain %q", tok)
		}
	}
}
