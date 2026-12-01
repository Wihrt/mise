package acceptance

import "testing"

func TestOUT016_ATaskThatRunsACommandIsAFileUnderMiseTasks(t *testing.T) {
	t.Run("a command in mise.toml is reported", func(t *testing.T) {
		dir := tooledRepo(t, "go")
		mutate(t, dir, func(dir string) {
			run1(t, dir, "git", "rm", "-q", "mise-tasks/mutation")
			editMise(t, dir, "[tasks.check]", "[tasks.mutation]\ndescription = \"Mutation tests\"\nrun = \"true\"\n\n[tasks.check]")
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
