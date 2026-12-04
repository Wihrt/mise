package acceptance

import (
	"strings"
	"testing"
)

// withMiseTools declares tools (name = "version" lines) in the tracked mise configuration and commits.
func withMiseTools(t *testing.T, dir string, decl string) {
	t.Helper()
	mutate(t, dir, func(dir string) {
		editMise(t, dir, "shfmt = \"3.14.1\"\n", "shfmt = \"3.14.1\"\n"+decl)
	})
}

// withStack replaces the project header of stack.toml and commits.
func withStack(t *testing.T, dir, old, repl string) {
	t.Helper()
	mutate(t, dir, func(dir string) { edit(t, dir, "stack.toml", old, repl) })
}

const goMiseTools = "go = \"1.22.0\"\ngotestsum = \"1.12.0\"\ngolangci-lint = \"2.0.0\"\ngremlins = \"0.5.0\"\n"

const helmMiseTools = "helm = \"3.16.0\"\nkubeconform = \"0.6.7\"\ntrivy = \"0.58.0\"\n" +
	"helm-mutation-test = \"0.1.0\"\nhelm-schema = \"0.10.0\"\nhelm-docs = \"1.14.2\"\n"

func TestCAT001_ADetectedToolAbsentFromToolsFailsTheAudit(t *testing.T) {
	dir := tooledRepo(t, "go")
	withMiseTools(t, dir, goMiseTools)
	mutate(t, dir, func(dir string) { write(t, dir+"/Dockerfile", "FROM scratch\n") })

	code, out := tooling(t, dir)
	ends(t, code, out, 1, "FAIL")
	if !hasLine(out, "MISSING", "docker") {
		t.Errorf("no MISSING line names docker:\n%s", out)
	}
}

func TestCAT002_AToolAddedByHandImposesItsNeeds(t *testing.T) {
	dir := tooledRepo(t, "none")
	withStack(t, dir, "tools = []", "tools = [\"helm\"]")

	code, out := tooling(t, dir)
	if code != 1 {
		t.Errorf("exit code = %d, want 1:\n%s", code, out)
	}
	for _, need := range []string{"unit", "mutation"} {
		if !requirementLine(out, "MISSING "+need+":") {
			t.Errorf("no MISSING line names the need %s:\n%s", need, out)
		}
	}
}

func TestCAT003_TheOldFormatIsRefusedWithItsTranslation(t *testing.T) {
	dir := tooledRepo(t, "none")
	withStack(t, dir, "tools = []", "languages = [\"go\"]\npackages = [\"docker\"]")

	code, out := tooling(t, dir)
	if code != 2 || !strings.Contains(out, "ERROR") {
		t.Errorf("want exit 2 and ERROR, got %d:\n%s", code, out)
	}
	if !strings.Contains(out, `tools = ["go", "docker"]`) {
		t.Errorf("the output lacks the translation:\n%s", out)
	}
}

func TestCAT004_AnUnknownIdentifierIsNamed(t *testing.T) {
	dir := tooledRepo(t, "none")
	withStack(t, dir, "tools = []", "tools = [\"cobol\"]")

	code, out := tooling(t, dir)
	if code != 2 || !strings.Contains(out, "cobol") {
		t.Errorf("want exit 2 naming cobol, got %d:\n%s", code, out)
	}
}

func TestCAT006_ACompleteGoRepoKeepsPassing(t *testing.T) {
	dir := tooledRepo(t, "go")
	withMiseTools(t, dir, goMiseTools)

	code, out := tooling(t, dir)
	ends(t, code, out, 0, "PASS")
}

func TestCAT013_ADockerfileRepoMustWireImageHardening(t *testing.T) {
	dir := tooledRepo(t, "none")
	withStack(t, dir, "tools = []", "tools = [\"docker\"]")
	withMiseTools(t, dir, "hadolint = \"2.12.0\"\ntrivy = \"0.58.0\"\n")
	mutate(t, dir, func(dir string) { write(t, dir+"/Dockerfile", "FROM scratch\n") })

	code, out := tooling(t, dir)
	if code != 1 {
		t.Errorf("exit code = %d, want 1:\n%s", code, out)
	}
	for _, need := range []string{"vuln", "secrets", "acceptance"} {
		if !requirementLine(out, "MISSING "+need+":") {
			t.Errorf("no MISSING line names the need %s:\n%s", need, out)
		}
	}
}

func TestCAT014_AChartRepoMustWireHelmHardening(t *testing.T) {
	dir := tooledRepo(t, "chart")
	withMiseTools(t, dir, helmMiseTools)
	withStack(t, dir, "[tests.architecture]\ntask = \"test:architecture\"\n\n[tests.sast]\ntask = \"test:sast\"\n\n", "")

	code, out := tooling(t, dir)
	if code != 1 {
		t.Errorf("exit code = %d, want 1:\n%s", code, out)
	}
	for _, need := range []string{"architecture", "sast"} {
		if !requirementLine(out, "MISSING "+need+":") {
			t.Errorf("no MISSING line names the need %s:\n%s", need, out)
		}
	}
}
