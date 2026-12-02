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

// shellHook is the local hook of lint:shell in the shared fixtures.
const shellHook = "      - id: mise-lint-shell\n        name: mise lint:shell\n        entry: mise run lint:shell\n        language: system\n        files: ^mise-tasks/\n        pass_filenames: false\n"

// upstreamHook is a hook of an upstream repository for the tool; extra lines are added under its id.
func upstreamHook(tool, extra string) string {
	repo, rev := "https://github.com/shellcheck-py/shellcheck-py", "v0.11.0.1"
	if tool == "shfmt" {
		repo, rev = "https://github.com/scop/pre-commit-shfmt", "v3.12.0-2"
	}
	return "  - repo: " + repo + "\n    rev: " + rev + "\n    hooks:\n      - id: " + tool + "\n" + extra
}

// withUpstream adds the upstream repositories to the prek configuration of dir, before the local one.
func withUpstream(t *testing.T, dir string, blocks ...string) {
	t.Helper()
	edit(t, dir, ".pre-commit-config.yaml", "  - repo: local\n", strings.Join(blocks, "")+"  - repo: local\n")
}

// withoutTool drops the pin of a tool and its command from the task file lint:shell.
func withoutTool(t *testing.T, dir, tool string) {
	t.Helper()
	edit(t, dir, "mise.toml", tool+" = ", "# "+tool+" = ")
	cmd := map[string]string{"shellcheck": "shellcheck mise-tasks/*/* mise-tasks/*\n", "shfmt": "shfmt -d mise-tasks\n"}[tool]
	edit(t, dir, "mise-tasks/lint/shell", cmd, "")
	regenDocs(t, dir)
}

func TestOUT017_AnUpstreamHookCountsForItsTool(t *testing.T) {
	// onlyShellcheck leaves shellcheck to the case: it is neither pinned nor run by a task.
	shellcheckAlone := func(t *testing.T, mutateHooks func(t *testing.T, dir string)) string {
		t.Helper()
		dir := tooledRepo(t, "go")
		mutate(t, dir, func(dir string) {
			withoutTool(t, dir, "shellcheck")
			mutateHooks(t, dir)
		})
		return dir
	}
	missingShellcheck := func(t *testing.T, dir string) {
		t.Helper()
		_, out := tooling(t, dir)
		if l := shellMissing(out); !strings.Contains(l, "shellcheck") || strings.Contains(l, "shfmt") {
			t.Errorf("the MISSING shell line must name shellcheck and not shfmt:\n%s", out)
		}
	}

	t.Run("shellcheck through an upstream hook, shfmt through the local hook", func(t *testing.T) {
		dir := shellcheckAlone(t, func(t *testing.T, dir string) { withUpstream(t, dir, upstreamHook("shellcheck", "")) })

		code, out := tooling(t, dir)
		for _, row := range []string{"OK shell", "OK prek", "OK hooks"} {
			if !requirementLine(out, row) {
				t.Errorf("the row %q is not OK:\n%s", row, out)
			}
		}
		ends(t, code, out, 0, "PASS")
	})
	t.Run("both tools through upstream hooks, neither pinned", func(t *testing.T) {
		dir := tooledRepo(t, "go")
		mutate(t, dir, func(dir string) {
			withoutTool(t, dir, "shellcheck")
			withoutTool(t, dir, "shfmt")
			edit(t, dir, ".pre-commit-config.yaml", shellHook, "")
			withUpstream(t, dir, upstreamHook("shellcheck", ""), upstreamHook("shfmt", ""))
		})

		code, out := tooling(t, dir)
		for _, row := range []string{"OK shell", "OK prek", "OK hooks"} {
			if !requirementLine(out, row) {
				t.Errorf("the row %q is not OK:\n%s", row, out)
			}
		}
		ends(t, code, out, 0, "PASS")
	})
	t.Run("a manual upstream hook does not count", func(t *testing.T) {
		missingShellcheck(t, shellcheckAlone(t, func(t *testing.T, dir string) {
			withUpstream(t, dir, upstreamHook("shellcheck", "        stages: [manual]\n"))
		}))
	})
	t.Run("an upstream hook that cannot select a task file does not count", func(t *testing.T) {
		missingShellcheck(t, shellcheckAlone(t, func(t *testing.T, dir string) {
			withUpstream(t, dir, upstreamHook("shellcheck", "        files: '\\.sh$'\n"))
		}))
	})
	t.Run("a local hook named shellcheck is not an upstream hook", func(t *testing.T) {
		missingShellcheck(t, shellcheckAlone(t, func(t *testing.T, dir string) {
			edit(t, dir, ".pre-commit-config.yaml", shellHook, shellHook+"      - id: shellcheck\n        name: shellcheck\n        entry: echo\n        language: system\n")
		}))
	})
}
