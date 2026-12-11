package acceptance

import (
	"strings"
	"testing"
)

// [CAT-009]
// CAT-009: the add-harness-tool skill exists and repo-stack points to it.
func TestCAT009_AddHarnessToolSkillExistsAndRepoStackPointsToIt(t *testing.T) {
	add := strings.ToLower(read(t, "../../claude/skills/add-harness-tool/SKILL.md"))
	for _, want := range []string{"catalog", "skill", "repo-stack", "table", "acceptance", "harness local tools"} {
		if !strings.Contains(add, want) {
			t.Errorf("add-harness-tool/SKILL.md does not name %q", want)
		}
	}
	stack := read(t, "../../claude/skills/repo-stack/SKILL.md")
	if !strings.Contains(stack, "add-harness-tool") {
		t.Error("repo-stack/SKILL.md does not name add-harness-tool")
	}
}
