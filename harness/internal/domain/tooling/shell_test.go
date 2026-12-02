package tooling

import "testing"

func shell(tools []Tool, tasks map[string]Task, hooks []Hook, tracked []string) Line {
	l, _ := Shell(tools, tasks, hooks, tracked)
	return l
}

func TestShell(t *testing.T) {
	pinned := []Tool{
		{Name: "shellcheck", Requested: "0.11.0", Resolved: "0.11.0", Installed: true},
		{Name: "aqua:mvdan/shfmt", Requested: "3.14.1", Resolved: "3.14.1", Installed: true},
	}
	hook := []Hook{{Repo: "local", ID: "s", Entry: "mise run lint:shell"}}
	body := "#!/usr/bin/env bash\nshellcheck mise-tasks/*\nshfmt -d mise-tasks\n"
	tasks := func(body string) map[string]Task {
		return map[string]Task{"lint:shell": {Name: "lint:shell", File: "mise-tasks/lint/shell", Body: body}}
	}
	files := []string{"mise-tasks/lint/shell"}

	if _, required := Shell(nil, map[string]Task{"t": {Name: "t", Commands: true}}, nil, []string{"mise.toml"}); required {
		t.Error("a repository without task files is asked for shell")
	}
	// a path that only looks like a task folder, or a task file git does not track, is not a task file
	if _, required := Shell(nil, nil, nil, []string{"docs/mise-tasks/notes.md"}); required {
		t.Error("a note under docs/mise-tasks makes the row due")
	}
	if _, required := Shell(nil, tasks(body), nil, []string{"mise.toml"}); required {
		t.Error("an untracked task file makes the row due")
	}
	// any task directory mise knows makes it due
	other := map[string]Task{"x": {Name: "x", File: ".mise/tasks/x"}}
	if l, required := Shell(nil, other, nil, []string{".mise/tasks/x"}); !required || l.Kind != Missing {
		t.Errorf("a task file under .mise/tasks: %v %v", l, required)
	}
	lineIs(t, shell(pinned, tasks(body), hook, files), OK, "shell")
	lineIs(t, shell(pinned[:1], tasks(body), hook, files), Missing, "shell", "shfmt is not in [tools]")
	// a loose pin is the business of the tools row: shell says nothing of it
	loose := []Tool{pinned[0], {Name: "shfmt", Requested: "latest", Resolved: "latest"}}
	lineIs(t, shell(loose, tasks(body), hook, files), OK, "shell")
	lineIs(t, shell(pinned, tasks("shfmt -d .\n"), hook, files), Missing, "shell",
		"no hook that selects the task files runs a task that runs shellcheck", "`mise run <task>`")
	lineIs(t, shell(pinned, tasks("# shellcheck\nshfmt .\nmyshellcheck x\nshellcheck-x y\n"), hook, files), Missing, "shell", "runs shellcheck")
	lineIs(t, shell(pinned, tasks("  shellcheck x\nshfmt x"), hook, files), OK, "shell")
	manual := []Hook{{Repo: "local", ID: "s", Entry: "mise run lint:shell", Stages: []string{"manual"}}}
	lineIs(t, shell(pinned, tasks(body), manual, files), Missing, "shell", "runs shellcheck", "runs shfmt")
	lineIs(t, shell(pinned, tasks(body), nil, files), Missing, "shell")

	// a hook reaches the task through a task that composes it
	composed := tasks(body)
	composed["lint"] = Task{Name: "lint", Runs: []string{"lint:shell"}}
	viaLint := []Hook{{Repo: "local", ID: "l", Entry: "mise run lint"}}
	lineIs(t, shell(pinned, composed, viaLint, files), OK, "shell")
	composed["lint"] = Task{Name: "lint", Depends: []string{"lint:*"}}
	lineIs(t, shell(pinned, composed, viaLint, files), OK, "shell")
}

func TestShellHookMustSelectTheTaskFiles(t *testing.T) {
	pinned := []Tool{{Name: "shellcheck", Requested: "1.0.0", Resolved: "1.0.0", Installed: true}, {Name: "shfmt", Requested: "1.0.0", Resolved: "1.0.0", Installed: true}}
	tasks := map[string]Task{"lint:shell": {Name: "lint:shell", File: "mise-tasks/lint/shell", Body: "shellcheck x\nshfmt x\n"}}
	files := []string{"mise-tasks/lint/shell"}
	with := func(h Hook) Line {
		h.Repo, h.ID, h.Entry = "local", "s", "mise run lint:shell"
		return shell(pinned, tasks, []Hook{h}, files)
	}
	lineIs(t, with(Hook{}), OK, "shell")
	lineIs(t, with(Hook{Files: `^mise-tasks/`}), OK, "shell")
	lineIs(t, with(Hook{Files: `^mise-tasks/|\.sh$`}), OK, "shell")
	lineIs(t, with(Hook{Files: `\.sh$`}), Missing, "shell", "no hook that selects the task files")
	lineIs(t, with(Hook{Files: `^mise-tasks/`, Exclude: `^mise-tasks/lint/`}), Missing, "shell", "no hook that selects")
	lineIs(t, with(Hook{Files: `^mise-tasks/`, Exclude: `^docs/`}), OK, "shell")
	lineIs(t, with(Hook{Types: []string{"go"}}), Missing, "shell", "no hook that selects")
	lineIs(t, with(Hook{Types: []string{"text", "shell"}}), OK, "shell")
	lineIs(t, with(Hook{Types: []string{"text", "go"}}), Missing, "shell", "no hook that selects")
	lineIs(t, with(Hook{TypesOr: []string{"go", "python"}}), Missing, "shell", "no hook that selects")
	lineIs(t, with(Hook{TypesOr: []string{"go", "shell"}}), OK, "shell")
	// a pattern Go cannot compile is reported, not guessed at (a Python lookahead)
	lineIs(t, with(Hook{Files: `^(?!docs/)`}), Missing, "shell", "the files pattern of hook s cannot be read")
	lineIs(t, with(Hook{Files: `^mise-tasks/`, Exclude: `(?<x`}), Missing, "shell", "the files pattern of hook s cannot be read")
	// a hook that runs no mise task is not read at all
	bad := []Hook{{Repo: "local", ID: "u", Entry: "./x", Files: `(?!`}, {Repo: "local", ID: "s", Entry: "mise run lint:shell"}}
	lineIs(t, shell(pinned, tasks, bad, files), OK, "shell")
}

func TestSocleHasTheShellRowAfterTaskFiles(t *testing.T) {
	var names []string
	for _, l := range Socle(Declaration{}, SocleFacts{Mise: MiseConfig{Tasks: map[string]Task{"x": {File: "mise-tasks/x"}}}, Tracked: []string{"mise-tasks/x"}}) {
		names = append(names, l.Requirement)
	}
	for i, n := range names {
		if n == "task files" && names[i+1] != "shell" {
			t.Errorf("rows %v: shell does not follow task files", names)
		}
	}
}

func TestServiceSocleHasNoShellRow(t *testing.T) {
	for _, l := range ServiceSocle(SocleFacts{Mise: MiseConfig{Tasks: map[string]Task{"x": {File: "mise-tasks/x"}}}, Tracked: []string{"mise-tasks/x"}}) {
		if l.Requirement == "shell" {
			t.Errorf("a service is judged on shell: the hooks live at the root")
		}
	}
}
