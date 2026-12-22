package acceptance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// arnEnv is the environment of a mise task run in dir, with archon taken from $ARCHON when it is set.
func arnEnv(dir string) []string {
	env := []string{"MISE_TRUSTED_CONFIG_PATHS=" + dir, "MISE_YES=1"}
	if bin := os.Getenv("ARCHON"); bin != "" {
		env = append(env, "PATH="+filepath.Dir(bin)+":"+os.Getenv("PATH"))
	}
	return env
}

// [ARN-001] an invalid workflow, or one with a key the engine ignores, fails the lint and is named.
func TestARN001_AnInvalidArchonWorkflowFailsTheLintAndIsNamed(t *testing.T) {
	root := fabroRoot(t)
	dir := t.TempDir()
	for _, rel := range []string{".config/mise.toml", "mise-tasks/lint/archon", ".archon"} {
		fabroCopy(t, root, dir, rel)
	}
	if code, out := run(t, dir, nil, "git", "init", "-q"); code != 0 {
		t.Fatalf("git init: exit %d\n%s", code, out)
	}
	const valid = "name: essai\ndescription: essai\nnodes:\n  - id: a\n    bash: 'true'\n  - id: b\n    depends_on: [a]\n    bash: 'true'\n"
	wf := filepath.Join(dir, ".archon", "workflows", "essai.yaml")
	lint := func(content string) (int, string) {
		write(t, wf, content)
		c, o, e := runBoth(t, dir, arnEnv(dir), "mise", "run", "lint:archon")
		return c, o + e
	}

	if code, out := lint(valid); code != 0 {
		t.Fatalf("valid workflow: exit %d, want 0:\n%s", code, out)
	}
	for name, broken := range map[string]string{
		"unknown dependency": strings.Replace(valid, "[a]", "[absent]", 1),
		"ignored key":        strings.Replace(valid, "depends_on", "depend_on", 1),
	} {
		code, out := lint(broken)
		if code == 0 {
			t.Errorf("%s: lint:archon succeeded:\n%s", name, out)
		}
		if !strings.Contains(out, "essai") {
			t.Errorf("%s: the output does not name the workflow:\n%s", name, out)
		}
	}
}
