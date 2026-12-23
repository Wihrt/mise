package acceptance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// [CAT-020]
func TestCAT020_ANeedIsDeclaredUnderTheToolThatRequiresIt(t *testing.T) {
	dir := tooledRepo(t, "go")
	withStack(t, dir, "tools = [\"go\"]", "tools = [\"go\", \"docker\"]")
	withStack(t, dir, "[tests.go.unit]", "[tests.go.vuln]\ntask = \"test:unit\"\n\n[tests.go.unit]")

	code, out := tooling(t, dir)

	ends(t, code, out, 1, "FAIL")
	if !hasLine(out, "MISSING", "docker", "vuln") {
		t.Errorf("no MISSING line names docker and vuln:\n%s", out)
	}
}

// [CAT-021]
func TestCAT021_TheOldFormatOfNeedsIsRefusedWithItsTranslation(t *testing.T) {
	dir := tooledRepo(t, "go")
	withStack(t, dir, "[tests.go.unit]", "[tests.unit]")

	code, out := tooling(t, dir)

	if code != 2 {
		t.Errorf("exit code = %d, want 2:\n%s", code, out)
	}
	if !strings.Contains(out, "[tests.go.unit]") {
		t.Errorf("the output does not contain [tests.go.unit]:\n%s", out)
	}
}

// [CAT-022]
func TestCAT022_ANeedUnderAnUnlistedToolIsRefused(t *testing.T) {
	dir := tooledRepo(t, "go")
	withStack(t, dir, "[tests.go.unit]", "[tests.helm.unit]\ntask = \"test:unit\"\n\n[tests.go.unit]")

	code, out := tooling(t, dir)

	if code != 2 {
		t.Errorf("exit code = %d, want 2:\n%s", code, out)
	}
	if !strings.Contains(out, "helm") {
		t.Errorf("the output does not name helm:\n%s", out)
	}
}

// [CAT-023]
func TestCAT023_TheCIMustRunTheQualityGate(t *testing.T) {
	const workflow = ".github/workflows/ci.yml"
	dir := tooledRepo(t, "go")

	mutate(t, dir, func(dir string) {
		write(t, filepath.Join(dir, workflow), "name: ci\non: [push]\njobs:\n  lint:\n    runs-on: ubuntu-latest\n    steps:\n"+
			"      - run: mise run lint\n      - run: mise run test\n")
	})
	code, out := tooling(t, dir)
	ends(t, code, out, 1, "FAIL")
	if !hasLine(out, "MISSING ci") {
		t.Errorf("no MISSING line names ci:\n%s", out)
	}

	mutate(t, dir, func(dir string) {
		write(t, filepath.Join(dir, workflow), "name: ci\non: [push]\njobs:\n  check:\n    runs-on: ubuntu-latest\n    steps:\n"+
			"      - run: mise run quality-gate\n")
	})
	_, out = tooling(t, dir)
	if hasLine(out, "MISSING ci") {
		t.Errorf("a MISSING line names ci although a run: step runs mise run quality-gate:\n%s", out)
	}

	mutate(t, dir, func(dir string) {
		if err := os.RemoveAll(filepath.Join(dir, ".github")); err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(dir, ".gitlab-ci.yml"), "check:\n  script:\n    - mise run quality-gate\n")
	})
	_, out = tooling(t, dir)
	if hasLine(out, "MISSING ci") {
		t.Errorf("a MISSING line names ci although a script: line runs mise run quality-gate:\n%s", out)
	}
}

// [CAT-024]
func TestCAT024_TheCompleteOldFormatIsRefusedWithBothTranslations(t *testing.T) {
	dir := tooledRepo(t, "go")
	withStack(t, dir, "tools = [\"go\"]", "languages = [\"go\"]\npackages = [\"docker\"]")
	withStack(t, dir, "[tests.go.unit]", "[tests.unit]")

	code, out := tooling(t, dir)

	if code != 2 || !strings.Contains(out, "ERROR") {
		t.Errorf("want exit 2 and ERROR, got %d:\n%s", code, out)
	}
	if !strings.Contains(out, `tools = ["go", "docker"]`) {
		t.Errorf("the output lacks the translation of tools:\n%s", out)
	}
	if !strings.Contains(out, "[tests.go.unit]") {
		t.Errorf("the output lacks the translation of the needs:\n%s", out)
	}
}
