package acceptance

import "testing"

// [OUT-016]
func TestOUT016_ATaskThatRunsACommandIsAFileUnderMiseTasks(t *testing.T) {
	t.Run("a command in mise.toml is reported", func(t *testing.T) {
		dir := tooledRepo(t, "go")
		mutate(t, dir, func(dir string) {
			run1(t, dir, "git", "rm", "-q", "mise-tasks/mutation")
			editMise(t, dir, "[tasks.test]", "[tasks.mutation]\ndescription = \"Mutation tests\"\nrun = \"true\"\n\n[tasks.test]")
		})

		code, out := tooling(t, dir)
		if !hasLine(out, "MISSING", "mutation", "mise-tasks") {
			t.Errorf("no MISSING line names mutation and mise-tasks:\n%s", out)
		}
		ends(t, code, out, 1, "FAIL")
	})
	t.Run("command tasks as files and a check that lists tasks pass", func(t *testing.T) {
		dir := tooledRepo(t, "go")

		code, out := tooling(t, dir)
		if missingLine(out) {
			t.Errorf("a MISSING line is printed:\n%s", out)
		}
		ends(t, code, out, 0, "PASS")
	})
}

// [OUT-016]
// TestOUT016_TheTemplatesFollowTheTaskFileRule assembles a Go repository from the template tree, as the skill tells
// a user to, adds what the user writes (the declaration, the first decision record, docs/README.md) and
// generates MISE.md. The need rows depend on the code of the user and are not asserted.
func TestOUT016_TheTemplatesFollowTheTaskFileRule(t *testing.T) {
	r := newRepo(t)
	r.wiring = files{}
	fromTemplates(t, r.dir, "mutation", "go")
	r.write(".pre-commit-config.yaml", monoTemplate(t, "pre-commit-config.yaml"))
	r.write("renovate.json", monoTemplate(t, "renovate.json"))
	r.write("go.mod", goMod)
	r.write("stack.toml", "[project]\ntools = [\"go\"]\nlayout = \"single\"\n\n"+
		"[tests.go.unit]\ntask = \"test:go\"\n\n[tests.go.architecture]\ntask = \"test:go\"\n\n"+
		"[tests.go.acceptance]\ntask = \"test:go\"\n\n[tests.go.mutation]\ntask = \"mutation\"\n")
	r.write(".adr-dir", "docs/adr\n")
	r.write("docs/adr/.adr-dir", "docs/adr\n")
	r.write("docs/adr/0001-record-decisions.md", "# 1. Record architecture decisions\n")
	r.write("docs/README.md", "# The application\n")
	regenDocs(t, r.dir)
	r.commit(files{}, "from the templates")

	code, out := tooling(t, r.dir)

	if code == 2 {
		t.Errorf("the audit cannot read the repository (exit 2):\n%s", out)
	}
	for _, row := range []string{"task files", "arguments", "tasks", "hooks", "prek"} {
		if !requirementLine(out, "OK "+row) {
			t.Errorf("the row %q is not OK:\n%s", row, out)
		}
	}
}

func TestCheckTasksOfALocalConfigurationDoNotCount(t *testing.T) {
	dir := tooledRepo(t, "go")
	mutate(t, dir, func(dir string) {
		edit(t, dir, "mise.toml", "[env]\nCHECK_TASKS = \"test:unit test:acceptance mutation\"\n", "")
	})
	// A local file is never committed: CI would not see this CHECK_TASKS.
	write(t, dir+"/mise.local.toml", "[env]\nCHECK_TASKS = \"test:unit test:acceptance mutation\"\n")

	code, out := tooling(t, dir)

	if !hasLine(out, "MISSING check tasks", "CHECK_TASKS is empty") {
		t.Errorf("no MISSING check tasks line says CHECK_TASKS is empty:\n%s", out)
	}
	ends(t, code, out, 1, "FAIL")
}
