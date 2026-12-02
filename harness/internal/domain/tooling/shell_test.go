package tooling

import "testing"

func shell(tools []Tool, tasks map[string]Task, hooks []Hook, tracked []string) Line {
	l, _ := Shell(tools, tasks, hooks, tracked, true)
	return l
}

func re(s string) []Pattern { return []Pattern{{Regexp: s}} }

var (
	pinned = []Tool{
		{Name: "shellcheck", Requested: "0.11.0", Resolved: "0.11.0", Installed: true},
		{Name: "aqua:mvdan/shfmt", Requested: "3.14.1", Resolved: "3.14.1", Installed: true},
	}
	shellFiles = []string{"mise-tasks/lint/shell"}
	localShell = Hook{Repo: "local", ID: "s", Entry: "mise run lint:shell"}
)

func shellTasks(body string) map[string]Task {
	return map[string]Task{"lint:shell": {Name: "lint:shell", File: "mise-tasks/lint/shell", Body: body}}
}

const bothTools = "#!/usr/bin/env bash\nshellcheck mise-tasks/*\nshfmt -d mise-tasks\n"

func TestShell(t *testing.T) {
	tasks, files, hook := shellTasks, shellFiles, []Hook{localShell}

	if _, required := Shell(nil, map[string]Task{"t": {Name: "t", Commands: true}}, nil, []string{"mise.toml"}, true); required {
		t.Error("a repository without task files is asked for shell")
	}
	// a path that only looks like a task folder, or a task file git does not track, is not a task file
	if _, required := Shell(nil, nil, nil, []string{"docs/mise-tasks/notes.md"}, true); required {
		t.Error("a note under docs/mise-tasks makes the row due")
	}
	if _, required := Shell(nil, tasks(bothTools), nil, []string{"mise.toml"}, true); required {
		t.Error("an untracked task file makes the row due")
	}
	// any task directory mise knows makes it due
	other := map[string]Task{"x": {Name: "x", File: ".mise/tasks/x"}}
	if l, required := Shell(nil, other, nil, []string{".mise/tasks/x"}, true); !required || l.Kind != Missing {
		t.Errorf("a task file under .mise/tasks: %v %v", l, required)
	}
	lineIs(t, shell(pinned, tasks(bothTools), hook, files), OK, "shell")
	lineIs(t, shell(pinned[:1], tasks(bothTools), hook, files), Missing, "shell", "shfmt is not in [tools]")
	// a loose pin is the business of the tools row: shell says nothing of it
	loose := []Tool{pinned[0], {Name: "shfmt", Requested: "latest", Resolved: "latest"}}
	lineIs(t, shell(loose, tasks(bothTools), hook, files), OK, "shell")
	lineIs(t, shell(pinned, tasks("shfmt -d .\n"), hook, files), Missing, "shell", "no hook runs shellcheck", "`mise run <task>`")
	lineIs(t, shell(pinned, tasks("# shellcheck\nshfmt .\nmyshellcheck x\nshellcheck-x y\n"), hook, files), Missing, "shell", "no hook runs shellcheck")
	lineIs(t, shell(pinned, tasks("  shellcheck x\nshfmt x"), hook, files), OK, "shell")
	manual := []Hook{{Repo: "local", ID: "s", Entry: "mise run lint:shell", Stages: []string{"manual"}}}
	lineIs(t, shell(pinned, tasks(bothTools), manual, files), Missing, "shell", "hook s runs only on request")
	lineIs(t, shell(pinned, tasks(bothTools), nil, files), Missing, "shell", "no hook runs shellcheck")
	// no prek configuration at all
	if l, _ := Shell(pinned, tasks(bothTools), nil, files, false); l.Kind != Missing || l.Detail != "no prek configuration in this folder" {
		t.Errorf("no prek: %v", l)
	}

	// a hook reaches the task through a task that composes it
	composed := tasks(bothTools)
	composed["lint"] = Task{Name: "lint", Runs: []string{"lint:shell"}}
	viaLint := []Hook{{Repo: "local", ID: "l", Entry: "mise run lint"}}
	lineIs(t, shell(pinned, composed, viaLint, files), OK, "shell")
	composed["lint"] = Task{Name: "lint", Depends: []string{"lint:*"}}
	lineIs(t, shell(pinned, composed, viaLint, files), OK, "shell")
}

func TestShellHookMustSelectTheTaskFiles(t *testing.T) {
	with := func(s Selection) Line {
		h := localShell
		h.Selection = s
		return shell(pinned, shellTasks(bothTools), []Hook{h}, shellFiles)
	}
	no := "hook s does not select the task files"
	lineIs(t, with(Selection{}), OK, "shell")
	lineIs(t, with(Selection{Include: re(`^mise-tasks/`)}), OK, "shell")
	lineIs(t, with(Selection{Include: re(`^mise-tasks/|\.sh$`)}), OK, "shell")
	lineIs(t, with(Selection{Include: re(`\.sh$`)}), Missing, "shell", no)
	lineIs(t, with(Selection{Include: re(`^mise-tasks/`), Exclude: re(`^mise-tasks/lint/`)}), Missing, "shell", no)
	lineIs(t, with(Selection{Include: re(`^mise-tasks/`), Exclude: re(`^docs/`)}), OK, "shell")
	// the types
	lineIs(t, with(Selection{Types: []string{"go"}}), Missing, "shell", no)
	lineIs(t, with(Selection{Types: []string{"text", "shell"}}), OK, "shell")
	lineIs(t, with(Selection{Types: []string{"text", "go"}}), Missing, "shell", no)
	lineIs(t, with(Selection{TypesOr: []string{"go", "python"}}), Missing, "shell", no)
	lineIs(t, with(Selection{TypesOr: []string{"go", "shell"}}), OK, "shell")
	lineIs(t, with(Selection{ExcludeTypes: []string{"shell"}}), Missing, "shell", no)
	lineIs(t, with(Selection{ExcludeTypes: []string{"markdown"}}), OK, "shell")
	// always_run: the files and the types no longer decide
	lineIs(t, with(Selection{AlwaysRun: true, Include: re(`\.sh$`), Types: []string{"go"}}), OK, "shell")
	lineIs(t, with(Selection{AlwaysRun: true, Include: re(`(?!x)`)}), OK, "shell")
	// the configuration's own files and exclude apply too: every include must match, no exclude may
	lineIs(t, with(Selection{Include: append(re(`^mise-tasks/`), Pattern{Regexp: `^docs/`})}), Missing, "shell", no)
	lineIs(t, with(Selection{Exclude: append(re(`^docs/`), Pattern{Regexp: `^mise-tasks/`})}), Missing, "shell", no)
	// glob forms are evaluated
	lineIs(t, with(Selection{Include: []Pattern{{Globs: []string{"mise-tasks/**"}}}}), OK, "shell")
	lineIs(t, with(Selection{Include: []Pattern{{Globs: []string{"docs/**", "mise-tasks/*/*"}}}}), OK, "shell")
	lineIs(t, with(Selection{Include: []Pattern{{Globs: []string{"**/shell"}}}}), OK, "shell")
	lineIs(t, with(Selection{Include: []Pattern{{Globs: []string{"mise-tasks/?/shell"}}}}), Missing, "shell", no)
	lineIs(t, with(Selection{Include: []Pattern{{Globs: []string{"mise-tasks/lin?/shell"}}}}), OK, "shell")
	lineIs(t, with(Selection{Include: []Pattern{{Globs: []string{"mise-tasks/*"}}}}), Missing, "shell", no)
	lineIs(t, with(Selection{Exclude: []Pattern{{Globs: []string{"mise-tasks/**"}}}}), Missing, "shell", no)
	// a pattern the engine cannot read is reported, not guessed, and says no more
	bad := "the files pattern of hook s cannot be read"
	for _, s := range []Selection{
		{Include: re(`^(?!docs/)`)},
		{Include: re(`^mise-tasks/`), Exclude: re(`(?<x`)},
		{Include: []Pattern{{Unreadable: true}}},
	} {
		l := with(s)
		lineIs(t, l, Missing, "shell", bad)
		if l.Detail != bad+"; "+bad {
			// one sentence for each tool, and no "no hook runs" besides
			t.Errorf("detail %q", l.Detail)
		}
	}
}

func TestShellOnlyAServingHookCanBeUnreadable(t *testing.T) {
	unrelated := Hook{Repo: "local", ID: "helm-lint", Entry: "mise run lint:helm", Selection: Selection{Include: re(`^(?!vendor/)helm/`)}}
	tasks := shellTasks(bothTools)
	tasks["lint:helm"] = Task{Name: "lint:helm", File: "mise-tasks/lint/helm", Body: "helm lint .\n"}
	lineIs(t, shell(pinned, tasks, []Hook{unrelated, localShell}, shellFiles), OK, "shell")
	// a hook that cannot run by itself does not matter either
	other := Hook{Repo: "https://x/y", ID: "other", Selection: Selection{Include: re(`(?!x)`)}}
	lineIs(t, shell(pinned, tasks, []Hook{other, localShell}, shellFiles), OK, "shell")
}

func TestShellUpstreamHooks(t *testing.T) {
	tasks := map[string]Task{"lint:shell": {Name: "lint:shell", File: "mise-tasks/x", Body: "shfmt -d .\n"}}
	files := []string{"mise-tasks/x"}
	local := Hook{Repo: "local", ID: "l", Entry: "mise run lint:shell"}
	check := Hook{Repo: "https://x/shellcheck-py", ID: "shellcheck", Rev: "v1", Selection: Selection{Types: []string{"shell"}}}
	shfmtPin := []Tool{{Name: "shfmt", Requested: "1.0.0", Resolved: "1.0.0", Installed: true}}

	// shellcheck by the upstream hook (no pin), shfmt by a local task (pinned)
	lineIs(t, shell(shfmtPin, tasks, []Hook{local, check}, files), OK, "shell")
	// the pin of a tool served by a local hook is still required
	lineIs(t, shell(nil, tasks, []Hook{local, check}, files), Missing, "shell", "shfmt is not in [tools]")
	// a local hook that is only named shellcheck is not upstream
	named := Hook{Repo: "local", ID: "shellcheck", Entry: "./x"}
	lineIs(t, shell(shfmtPin, tasks, []Hook{local, named}, files), Missing, "shell", "no hook runs shellcheck")
	// the upstream hook must run by itself and select the task files
	manual := check
	manual.Stages = []string{"manual"}
	lineIs(t, shell(shfmtPin, tasks, []Hook{local, manual}, files), Missing, "shell", "hook shellcheck runs only on request")
	python := check
	python.Selection.Types = []string{"python"}
	lineIs(t, shell(shfmtPin, tasks, []Hook{local, python}, files), Missing, "shell", "hook shellcheck does not select the task files")
	unreadable := check
	unreadable.Selection.Include = re("(?!x)")
	lineIs(t, shell(shfmtPin, tasks, []Hook{local, unreadable}, files), Missing, "shell", "the files pattern of hook shellcheck cannot be read")
	// an upstream hook of another id serves nothing
	other := check
	other.ID = "shellharden"
	lineIs(t, shell(shfmtPin, tasks, []Hook{local, other}, files), Missing, "shell", "no hook runs shellcheck")
	// upstream hooks serve both tools, with no [tools] entry at all; shfmt has several ids
	for _, id := range []string{"shfmt", "shfmt-src", "shfmt-docker"} {
		both := []Hook{check, {Repo: "https://x/shfmt", ID: id, Selection: Selection{Types: []string{"shell"}}}}
		lineIs(t, shell(nil, tasks, both, files), OK, "shell")
	}
	// builtin and meta are no upstream tool repository
	for _, repo := range []string{"builtin", "meta"} {
		lineIs(t, shell(nil, tasks, []Hook{{Repo: repo, ID: "shellcheck"}}, files), Missing, "shell", "no hook runs shellcheck")
	}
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

func TestServiceSocleJudgesItsOwnShellRow(t *testing.T) {
	facts := func(files ...string) SocleFacts {
		tasks := map[string]Task{}
		for _, f := range files {
			tasks[f] = Task{Name: f, File: f}
		}
		return SocleFacts{Mise: MiseConfig{Tasks: tasks}, Tracked: files, PrekPresent: true}
	}
	row := func(in SocleFacts) (Line, bool) {
		for _, l := range ServiceSocle(in) {
			if l.Requirement == "shell" {
				return l, true
			}
		}
		return Line{}, false
	}
	if l, ok := row(facts("mise-tasks/x")); !ok || l.Kind != Missing {
		t.Errorf("a service with task files and no wiring: %v %v", l, ok)
	}
	if _, ok := row(facts()); ok {
		t.Error("a service without task files is judged on shell")
	}
}

func TestGlobRe(t *testing.T) {
	tests := []struct {
		glob, path string
		want       bool
	}{
		{"mise-tasks/**", "mise-tasks/a/b", true},
		{"mise-tasks/**", "mise-tasks/", true},
		{"mise-tasks/**", "other/a", false},
		{"a/**/b", "a/b", true},
		{"a/**/b", "a/x/y/b", true},
		{"a/**/b", "a/xb", false},
		{"a/**b", "a/x/yb", true},
		{"a/**b", "a/b", true},
		{"**/**", "a/b/c", true},
		{"**/**", "", true},
		{"***", "a/b", true},
		{"*", "ab", true},
		{"*", "a/b", false},
		{"a*", "a/b", false},
		{"a*c", "abc", true},
		{"a?c", "abc", true},
		{"a?c", "a/c", false},
		{"a?c", "ac", false},
		{"a.c", "a.c", true},
		{"a.c", "abc", false},
		{"a+b(c)[d]{e}|f^g$", "a+b(c)[d]{e}|f^g$", true},
		{"a+b", "aab", false},
		{"é*", "éa", true},
		{"a", "ab", false},
		{"b", "ab", false},
	}
	for _, tt := range tests {
		if got := globRe(tt.glob).MatchString(tt.path); got != tt.want {
			t.Errorf("globRe(%q) on %q = %v, want %v", tt.glob, tt.path, got, tt.want)
		}
	}
}
