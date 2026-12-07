package acceptance

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// REL-004: the skills say how to declare harness.
func TestREL004_SkillsExplainHarnessDeclaration(t *testing.T) {
	decl := regexp.MustCompile(`(?m)^.*"github:Wihrt/mise"\s*=\s*"\d+\.\d+\.\d+".*$`)
	root := repoRoot(t)
	for _, name := range []string{"k8s-restricted", "helm-chart-authoring"} {
		text := read(t, filepath.Join(root, "claude", "skills", name, "SKILL.md"))
		if !decl.MatchString(text) {
			t.Errorf("%s/SKILL.md has no line declaring \"github:Wihrt/mise\" = \"X.Y.Z\"", name)
		}
		if name == "k8s-restricted" && !strings.Contains(text, "MISE_GITHUB_TOKEN") {
			t.Errorf("%s/SKILL.md does not name MISE_GITHUB_TOKEN", name)
		}
	}
}
