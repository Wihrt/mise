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

	if _, required := Shell(nil, nil, nil, []string{"mise.toml"}); required {
		t.Error("a repository without task files is asked for shell")
	}
	lineIs(t, shell(pinned, tasks(body), hook, files), OK, "shell")
	lineIs(t, shell(pinned, tasks(body), hook, []string{"svc/mise-tasks/x"}), OK, "shell")
	lineIs(t, shell(pinned[:1], tasks(body), hook, files), Missing, "shell", "shfmt is not in [tools]")
	loose := []Tool{pinned[0], {Name: "shfmt", Requested: "latest", Resolved: "latest"}}
	lineIs(t, shell(loose, tasks(body), hook, files), Missing, "shell", "shfmt is not pinned to an exact version")
	lineIs(t, shell(pinned, tasks("shfmt -d .\n"), hook, files), Missing, "shell", "runs shellcheck")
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

func TestSocleHasTheShellRowAfterTaskFiles(t *testing.T) {
	var names []string
	for _, l := range Socle(Declaration{}, SocleFacts{Tracked: []string{"mise-tasks/x"}}) {
		names = append(names, l.Requirement)
	}
	for i, n := range names {
		if n == "task files" && names[i+1] != "shell" {
			t.Errorf("rows %v: shell does not follow task files", names)
		}
	}
}

func TestServiceSocleHasNoShellRow(t *testing.T) {
	for _, l := range ServiceSocle(SocleFacts{Tracked: []string{"mise-tasks/x"}}) {
		if l.Requirement == "shell" {
			t.Errorf("a service is judged on shell: the hooks live at the root")
		}
	}
}
