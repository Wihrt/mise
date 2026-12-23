package acceptance

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Slug audit: NIV-008, NIV-009

// templateRepo builds a Go repository from the repo-tooling templates only, as the skill tells a user to: the
// parts mutation and go, the template pre-commit configuration, CHECK_TASKS filled with the tasks of those parts,
// and what the user writes (the declaration, the first decision record, docs/README.md). Everything is committed.
func templateRepo(t *testing.T, checkTasks string) string {
	t.Helper()
	r := newRepo(t)
	r.wiring = files{}
	fromTemplates(t, r.dir, "mutation", "go")
	mergeMise(t, r.dir, "[env]\nCHECK_TASKS = \""+checkTasks+"\"\n")
	// The tools of the go entry a user pins besides the parts, and the CI step that runs the gate.
	mergeMise(t, r.dir, goPin(t))
	mergeMise(t, r.dir, "[tools]\ngolangci-lint = \"2.0.0\"\n")
	r.write(".github/workflows/ci.yml", ciWorkflow)
	r.write(".pre-commit-config.yaml", monoTemplate(t, "pre-commit-config.yaml"))
	r.write("renovate.json", monoTemplate(t, "renovate.json"))
	r.write("go.mod", goMod)
	r.write("stack.toml", "[project]\ntools = [\"go\"]\nlayout = \"single\"\n\n"+
		"[tests.go.unit]\ntask = \"test:go\"\n\n[tests.go.architecture]\ntask = \"test:go\"\n\n"+
		"[tests.go.acceptance]\ntask = \"test:go\"\n\n[tests.go.mutation]\ntask = \"mutation:go\"\n")
	r.write(".adr-dir", "docs/adr\n")
	r.write("docs/adr/.adr-dir", "docs/adr\n")
	r.write("docs/adr/0001-record-decisions.md", "# 1. Record architecture decisions\n")
	r.write("docs/README.md", "# The application\n")
	regenDocs(t, r.dir)
	r.commit(files{}, "from the templates")
	return r.dir
}

// setCheckTasks changes CHECK_TASKS in the committed repository, whatever quotes the template merge wrote around it.
func setCheckTasks(t *testing.T, dir, tasks string) {
	t.Helper()
	mutate(t, dir, func(dir string) {
		mise := regexp.MustCompile(`(?m)^CHECK_TASKS = .*$`).ReplaceAllString(read(t, filepath.Join(dir, "mise.toml")), "CHECK_TASKS = '"+tasks+"'")
		write(t, filepath.Join(dir, "mise.toml"), mise)
		regenDocs(t, dir)
	})
}

const templateChecks = "test:go mutation:go"

// [NIV-008]
func TestNIV008_TheAuditRefusesARepoWhoseSuiteEscapesTheLevels(t *testing.T) {
	t.Run("the repo before any change passes", func(t *testing.T) {
		dir := templateRepo(t, templateChecks)

		code, out := tooling(t, dir)

		if missingLine(out) {
			t.Errorf("a MISSING line is printed:\n%s", out)
		}
		ends(t, code, out, 0, "PASS")
	})
	t.Run("the task of a need is neither in CHECK_TASKS nor run by a hook", func(t *testing.T) {
		dir := templateRepo(t, templateChecks)
		setCheckTasks(t, dir, "test:go")

		code, out := tooling(t, dir)

		if !hasLine(out, "MISSING", "mutation:go", "CHECK_TASKS") {
			t.Errorf("no MISSING line says that mutation:go is not in CHECK_TASKS:\n%s", out)
		}
		ends(t, code, out, 1, "FAIL")
	})
	t.Run("a pre-push hook does not cover the task of a need", func(t *testing.T) {
		// The template hook `test` runs at pre-push, which neither quality-gate nor CI runs.
		dir := templateRepo(t, templateChecks)
		setCheckTasks(t, dir, "mutation:go")

		code, out := tooling(t, dir)

		for _, need := range []string{"unit", "architecture", "acceptance"} {
			if !hasLine(out, "MISSING go/"+need, "test:go", "CHECK_TASKS") {
				t.Errorf("no MISSING %s line names test:go:\n%s", need, out)
			}
		}
		ends(t, code, out, 1, "FAIL")
	})
	t.Run("a task of CHECK_TASKS declares no sources", func(t *testing.T) {
		dir := templateRepo(t, templateChecks)
		mutate(t, dir, func(dir string) {
			edit(t, dir, "mise-tasks/test/go", "#MISE sources=[\"**/*.go\", \"**/testdata/**\", \"go.mod\", \"go.sum\", \"mise.toml\"]\n", "")
			regenDocs(t, dir)
		})

		code, out := tooling(t, dir)

		if !hasLine(out, "MISSING check tasks", "test:go", "sources") {
			t.Errorf("no MISSING check tasks line says that test:go declares no sources:\n%s", out)
		}
		ends(t, code, out, 1, "FAIL")
	})
	t.Run("CHECK_TASKS names a task that does not exist", func(t *testing.T) {
		dir := templateRepo(t, templateChecks)
		setCheckTasks(t, dir, templateChecks+" test:ghost")

		code, out := tooling(t, dir)

		if !hasLine(out, "MISSING check tasks", "test:ghost", "does not exist") {
			t.Errorf("no MISSING check tasks line says that test:ghost does not exist:\n%s", out)
		}
		ends(t, code, out, 1, "FAIL")
	})
}

// [HOR-010]
func TestNIV009_ARepoBuiltFromTheTemplatesPassesWithoutException(t *testing.T) {
	dir := templateRepo(t, templateChecks)

	code, out := tooling(t, dir)

	ends(t, code, out, 0, "PASS")
	for _, l := range lines(out) {
		if strings.HasPrefix(l, "ACCEPTED") {
			t.Errorf("unexpected line %q:\n%s", l, out)
		}
	}
}
