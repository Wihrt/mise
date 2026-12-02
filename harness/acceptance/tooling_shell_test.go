package acceptance

import (
	"strings"
	"testing"
)

// shellMissing returns the MISSING line of the requirement shell, or "".
func shellMissing(out string) string {
	for _, l := range lines(out) {
		if strings.HasPrefix(l, "MISSING shell:") {
			return l
		}
	}
	return ""
}

func TestOUT017_TaskFilesPassShellcheckAndShfmt(t *testing.T) {
	t.Run("both tools pinned and reached by a hook", func(t *testing.T) {
		dir := tooledRepo(t, "go")

		code, out := tooling(t, dir)
		if !requirementLine(out, "OK shell") {
			t.Errorf("the row shell is not OK:\n%s", out)
		}
		ends(t, code, out, 0, "PASS")
	})
	t.Run("shfmt is not pinned", func(t *testing.T) {
		dir := tooledRepo(t, "go")
		mutate(t, dir, func(dir string) { editMise(t, dir, "shfmt = \"3.14.1\"\n", "") })

		_, out := tooling(t, dir)
		if l := shellMissing(out); !strings.Contains(l, "shfmt") {
			t.Errorf("no MISSING shell line names shfmt:\n%s", out)
		}
	})
	t.Run("no hook reaches a task that runs shellcheck", func(t *testing.T) {
		dir := tooledRepo(t, "go")
		mutate(t, dir, func(dir string) { editTask(t, dir, "lint/shell", "shellcheck mise-tasks/*/* mise-tasks/*\n", "") })

		_, out := tooling(t, dir)
		if l := shellMissing(out); !strings.Contains(l, "shellcheck") || strings.Contains(l, "shfmt") {
			t.Errorf("the MISSING shell line must name shellcheck and not shfmt:\n%s", out)
		}
	})
	t.Run("the only hook of shellcheck is manual", func(t *testing.T) {
		dir := toolHooksRepo(t)
		mutate(t, dir, func(dir string) {
			edit(t, dir, ".pre-commit-config.yaml", "entry: mise run lint:shellcheck\n", "entry: mise run lint:shellcheck\n        stages: [manual]\n")
		})

		_, out := tooling(t, dir)
		if l := shellMissing(out); !strings.Contains(l, "shellcheck") || strings.Contains(l, "shfmt") {
			t.Errorf("the MISSING shell line must name shellcheck and not shfmt:\n%s", out)
		}
	})
	t.Run("a hook reaches the tools through a composing task", func(t *testing.T) {
		dir := tooledRepo(t, "go")
		mutate(t, dir, func(dir string) {
			splitShellTasks(t, dir)
			editMise(t, dir, "[tasks.check]", "[tasks.\"lint:shell\"]\ndescription = \"Lint the task files\"\ndepends = [\"lint:shellcheck\", \"lint:shfmt\"]\n\n[tasks.check]")
		})

		_, out := tooling(t, dir)
		if !requirementLine(out, "OK shell") {
			t.Errorf("the row shell is not OK:\n%s", out)
		}
	})
	t.Run("a hook whose files pattern selects no task file", func(t *testing.T) {
		dir := tooledRepo(t, "go")
		mutate(t, dir, func(dir string) { edit(t, dir, ".pre-commit-config.yaml", "files: ^mise-tasks/", "files: '\\.sh$'") })

		_, out := tooling(t, dir)
		if shellMissing(out) == "" {
			t.Errorf("no MISSING shell line although the only hook selects files that are not task files:\n%s", out)
		}
	})
	t.Run("a repository without task files has no such requirement", func(t *testing.T) {
		dir := tooledRepo(t, "none")
		mutate(t, dir, func(dir string) {
			run1(t, dir, "git", "rm", "-rq", "mise-tasks")
			edit(t, dir, "mise.toml", "shellcheck = \"0.11.0\"\nshfmt = \"3.14.1\"\n", "")
			edit(t, dir, ".pre-commit-config.yaml", "      - id: mise-lint-shell\n        name: mise lint:shell\n        entry: mise run lint:shell\n        language: system\n        files: ^mise-tasks/\n        pass_filenames: false\n", "")
			for _, name := range []string{"setup", "lint", "test"} {
				editMise(t, dir, "[tasks.check]", "[tasks."+name+"]\ndescription = \"Compose "+name+"\"\n\n[tasks.check]")
			}
		})

		_, out := tooling(t, dir)
		if !requirementLine(out, "OK mise.toml") {
			t.Errorf("the fixture does not pass the mise.toml row:\n%s", out)
		}
		if l := shellMissing(out); l != "" {
			t.Errorf("a repository without task files is asked for shell: %q", l)
		}
	})
}

// splitShellTasks replaces the task file lint:shell of a tooled "go" repository by one task file per tool,
// lint:shellcheck and lint:shfmt.
func splitShellTasks(t *testing.T, dir string) {
	t.Helper()
	run1(t, dir, "git", "rm", "-q", "mise-tasks/lint/shell")
	write(t, dir+"/mise-tasks/lint/shellcheck", "#!/usr/bin/env bash\n#MISE description=\"Check the task files\"\nshellcheck mise-tasks/*/* mise-tasks/*\n")
	write(t, dir+"/mise-tasks/lint/shfmt", "#!/usr/bin/env bash\n#MISE description=\"Format the task files\"\nshfmt -d mise-tasks\n")
}

// toolHooksRepo is a tooled "go" repository where each shell tool has a task file and a hook of its own.
func toolHooksRepo(t *testing.T) string {
	t.Helper()
	dir := tooledRepo(t, "go")
	mutate(t, dir, func(dir string) {
		splitShellTasks(t, dir)
		edit(t, dir, ".pre-commit-config.yaml", "      - id: mise-lint-shell\n        name: mise lint:shell\n        entry: mise run lint:shell\n",
			"      - id: mise-lint-shellcheck\n        name: mise lint:shellcheck\n        entry: mise run lint:shellcheck\n        language: system\n        files: ^mise-tasks/\n        pass_filenames: false\n"+
				"      - id: mise-lint-shfmt\n        name: mise lint:shfmt\n        entry: mise run lint:shfmt\n")
		regenDocs(t, dir)
	})
	return dir
}
