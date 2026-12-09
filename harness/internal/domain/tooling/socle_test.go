package tooling

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func lineIs(t *testing.T, got Line, kind Kind, requirement string, details ...string) {
	t.Helper()
	if got.Kind != kind || got.Requirement != requirement {
		t.Errorf("line = %v, want %s %s", got, kind, requirement)
	}
	for _, d := range details {
		if !strings.Contains(got.Detail, d) {
			t.Errorf("line %q lacks %q", got, d)
		}
	}
	if kind == OK && got.Detail != "" {
		t.Errorf("OK line carries a detail: %q", got.Detail)
	}
}

func TestMiseToml(t *testing.T) {
	full := map[string]Task{"setup": {}, "lint": {}, "test": {}, "check": {}}
	without := func(name string) map[string]Task {
		m := map[string]Task{}
		for k, v := range full {
			if k != name {
				m[k] = v
			}
		}
		return m
	}
	lineIs(t, MiseToml(true, nil, full), OK, "mise.toml")
	lineIs(t, MiseToml(false, nil, full), Missing, "mise.toml", "mise.toml, .config/mise.toml, .mise.toml")
	for _, name := range []string{"setup", "lint", "test", "check"} {
		lineIs(t, MiseToml(true, nil, without(name)), Missing, "mise.toml", "no task "+name)
	}
	lineIs(t, MiseToml(true, nil, map[string]Task{"lint": {}, "test": {}}), Missing, "mise.toml", "no task setup, check")
	if got := MiseToml(false, nil, nil); strings.Contains(got.Detail, "no task") {
		t.Errorf("an absent file does not also list tasks: %v", got)
	}
}

func TestTools(t *testing.T) {
	tests := []struct {
		name  string
		tools []Tool
		want  string // detail; "" for OK
	}{
		{"none", nil, ""},
		{"exact installed", []Tool{{"jq", "1.8.2", "1.8.2", true, ""}}, ""},
		{"exact not installed", []Tool{{"jq", "1.8.2", "1.8.2", false, ""}}, ""},
		{"calver", []Tool{{"mise", "2026.11.10", "2026.11.10", false, ""}}, ""},
		{"installed two parts equal", []Tool{{"x", "1.8", "1.8", true, ""}}, ""},
		{"latest", []Tool{{"jq", "latest", "1.8.2", true, ""}}, `jq = "latest"`},
		{"latest equal", []Tool{{"jq", "latest", "latest", true, ""}}, `jq = "latest"`},
		{"prefix", []Tool{{"node", "24", "24.22.2", true, ""}}, `node = "24"`},
		{"prefix not installed", []Tool{{"node", "24", "24", false, ""}}, `node = "24"`},
		{"two parts not installed", []Tool{{"x", "1.8", "1.8", false, ""}}, `x = "1.8"`},
		{"empty request", []Tool{{"x", "", "", true, ""}}, `x = ""`},
		{"caret", []Tool{{"x", "^1.2.3", "^1.2.3", true, ""}}, `x = "^1.2.3"`},
		{"tilde", []Tool{{"x", "~1.2.3", "~1.2.3", true, ""}}, "~1.2.3"},
		{"less", []Tool{{"x", "<1.2.3", "<1.2.3", true, ""}}, "<1.2.3"},
		{"greater", []Tool{{"x", ">1.2.3", ">1.2.3", true, ""}}, ">1.2.3"},
		{"equals", []Tool{{"x", ">=1.2.3", ">=1.2.3", true, ""}}, ">=1.2.3"},
		{"star", []Tool{{"x", "1.*", "1.*", true, ""}}, "1.*"},
		{"or", []Tool{{"x", "1.2.3||2", "1.2.3||2", true, ""}}, "1.2.3||2"},
		{"space", []Tool{{"x", "1.2.3 2", "1.2.3 2", true, ""}}, "1.2.3 2"},
		{"several, sorted", []Tool{{"z", "latest", "1", true, ""}, {"a", "1", "2", true, ""}, {"m", "1.2.3", "1.2.3", true, ""}},
			`a = "1", z = "latest"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Tools(tt.tools)
			if tt.want == "" {
				lineIs(t, got, OK, "tools")
				return
			}
			lineIs(t, got, Missing, "tools", tt.want)
			if tt.name == "several, sorted" && !strings.Contains(got.Detail, tt.want) {
				t.Errorf("order: %q", got.Detail)
			}
		})
	}
}

func TestTaskDocs(t *testing.T) {
	described := map[string]Task{"b": {Description: "b"}, "a": {Description: "a"}}
	lineIs(t, TaskDocs(described, "doc", "doc", true, nil), OK, "tasks")
	lineIs(t, TaskDocs(nil, "", "", true, nil), OK, "tasks")
	lineIs(t, TaskDocs(described, "doc", "", false, nil), Missing, "tasks", "MISE.md is absent")
	lineIs(t, TaskDocs(described, "doc", "old", true, nil), Missing, "tasks", "MISE.md is not")
	bare := map[string]Task{"z": {}, "a": {Description: " \t"}, "m": {Description: "ok"}}
	got := TaskDocs(bare, "d", "d", true, nil)
	lineIs(t, got, Missing, "tasks", "no description: a, z")
	if strings.Contains(got.Detail, "MISE.md") || strings.Contains(got.Detail, "m,") {
		t.Errorf("only the bare tasks are listed, MISE.md is fine: %q", got.Detail)
	}
	both := TaskDocs(bare, "d", "e", true, nil)
	lineIs(t, both, Missing, "tasks", "no description: a, z; MISE.md")
	if absent := TaskDocs(described, "", "", false, nil); !strings.Contains(absent.Detail, "absent") || strings.Contains(absent.Detail, "not what") {
		t.Errorf("an absent document is not also stale: %q", absent.Detail)
	}
}

func TestTaskArgs(t *testing.T) {
	bound := Task{Params: []Param{{"arg", "environment", "ENV"}, {"flag", "region", "REGION"}}}
	lineIs(t, TaskArgs(map[string]Task{"a": bound, "b": {}}), OK, "arguments")
	lineIs(t, TaskArgs(nil), OK, "arguments")
	mixed := map[string]Task{
		"z":  {Params: []Param{{"flag", "region", ""}}},
		"a":  {Params: []Param{{"arg", "x", ""}, {"arg", "y", "Y"}, {"flag", "f", ""}}},
		"ok": bound,
	}
	got := TaskArgs(mixed)
	lineIs(t, got, Missing, "arguments")
	want := "task a: no env= on arg x, flag f; task z: no env= on flag region"
	if got.Detail != want {
		t.Errorf("detail = %q, want %q", got.Detail, want)
	}
}

func TestADR(t *testing.T) {
	tracked := []string{"docs/adr/.adr-dir", "docs/adr/0001-record-decisions.md", "README.md"}
	tests := []struct {
		name    string
		dir     string
		present bool
		tracked []string
		want    string // detail, "" for OK
	}{
		{"fine", "docs/adr\n", true, tracked, ""},
		{"trailing slash and dot", "./docs/adr/", true, tracked, ""},
		{"blanks", "  docs/adr  \n\n", true, tracked, ""},
		{"another directory", "doc/arch", true, []string{"doc/arch/0001-x.md"}, ""},
		{"no .adr-dir", "", false, tracked, ".adr-dir is absent"},
		{"empty .adr-dir", "\n", true, tracked, "does not name a directory"},
		{"absolute", "/etc", true, []string{"/etc/0001-x.md"}, "does not name a directory"},
		{"no record", "docs/adr", true, []string{"docs/adr/.adr-dir", "docs/adr/README.md"}, "no decision record NNNN-*.md tracked in docs/adr"},
		{"record elsewhere", "docs/adr", true, []string{"docs/other/0001-x.md"}, "no decision record"},
		{"record in a subfolder", "docs/adr", true, []string{"docs/adr/old/0001-x.md"}, "no decision record"},
		{"sibling folder with the same prefix", "docs/adr", true, []string{"docs/adr-old/0001-x.md"}, "no decision record"},
		{"not numbered", "docs/adr", true, []string{"docs/adr/record.md"}, "no decision record"},
		{"short number", "docs/adr", true, []string{"docs/adr/001-x.md"}, "no decision record"},
		{"not markdown", "docs/adr", true, []string{"docs/adr/0001-x.txt"}, "no decision record"},
		{"slash inside the title", "docs/adr", true, []string{"docs/adr/0001-sub/x.md"}, "no decision record"},
		{"no title", "docs/adr", true, []string{"docs/adr/0001-.md"}, "no decision record"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ADR(tt.dir, tt.present, nil, tt.tracked)
			if tt.want == "" {
				lineIs(t, got, OK, "adr")
			} else {
				lineIs(t, got, Missing, "adr", tt.want)
			}
		})
	}
}

func TestDocsReadme(t *testing.T) {
	lineIs(t, DocsReadme(true, nil), OK, "docs/README.md")
	lineIs(t, DocsReadme(false, nil), Missing, "docs/README.md", "absent")
}

func TestPrek(t *testing.T) {
	pinned := []Tool{{"prek", "0.5.10", "0.5.10", true, ""}}
	lineIs(t, Prek(true, nil, pinned), OK, "prek")
	lineIs(t, Prek(true, nil, []Tool{{"aqua:j178/prek", "0.5.10", "0.5.10", true, ""}}), OK, "prek")
	lineIs(t, Prek(true, nil, []Tool{{"cargo:prek", "0.5.10", "0.5.10", true, ""}}), OK, "prek")
	lineIs(t, Prek(false, nil, pinned), Missing, "prek", ".pre-commit-config.yaml", "prek.toml")
	lineIs(t, Prek(true, nil, nil), Missing, "prek", "not in [tools]")
	lineIs(t, Prek(true, nil, []Tool{{"prekfoo", "1.2.3", "1.2.3", true, ""}}), Missing, "prek", "not in [tools]")
	lineIs(t, Prek(true, nil, []Tool{{"x/notprek", "1.2.3", "1.2.3", true, ""}}), Missing, "prek", "not in [tools]")
	lineIs(t, Prek(true, nil, []Tool{{"prek", "latest", "0.5.10", true, ""}}), Missing, "prek", "not pinned to an exact")
	if got := Prek(false, nil, nil); !strings.Contains(got.Detail, "no .pre-commit") || !strings.Contains(got.Detail, "; prek is not in") {
		t.Errorf("both problems listed: %q", got.Detail)
	}
	// the first of two entries for prek being loose does not hide an exact one
	lineIs(t, Prek(true, nil, []Tool{{"prek", "latest", "1", true, ""}, {"aqua:j178/prek", "0.5.10", "0.5.10", true, ""}}), OK, "prek")
	lineIs(t, Prek(true, nil, []Tool{{"aqua:j178/prek", "0.5.10", "0.5.10", true, ""}, {"prek", "latest", "1", true, ""}}), OK, "prek")
}

func TestHookTask(t *testing.T) {
	tests := []struct {
		name string
		h    Hook
		task string
		ok   bool
	}{
		{"local mise run", Hook{"local", "x", "mise run lint:go", nil, "", Selection{}}, "lint:go", true},
		{"with arguments", Hook{"local", "x", "mise run lint:go --fix", nil, "", Selection{}}, "lint:go", true},
		{"local script", Hook{"local", "x", "./lint.sh", nil, "", Selection{}}, "", false},
		{"no task", Hook{"local", "x", "mise run ", nil, "", Selection{}}, "", false},
		{"blank task", Hook{"local", "x", "mise run    ", nil, "", Selection{}}, "", false},
		{"prefix without space", Hook{"local", "x", "mise runx", nil, "", Selection{}}, "", false},
		{"mise alone", Hook{"local", "x", "mise", nil, "", Selection{}}, "", false},
		{"remote hook with such an entry", Hook{"https://x/y", "x", "mise run lint", nil, "", Selection{}}, "", false},
		{"builtin", Hook{"builtin", "x", "mise run lint", nil, "", Selection{}}, "", false},
		{"no entry", Hook{"local", "x", "", nil, "", Selection{}}, "", false},
		{"a flag before the task", Hook{"local", "x", "mise run -q lint", nil, "", Selection{}}, "lint", true},
		{"flags before the task", Hook{"local", "x", "mise run -q --no-cache lint:go --fix", nil, "", Selection{}}, "lint:go", true},
		{"flags only", Hook{"local", "x", "mise run -q", nil, "", Selection{}}, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			task, ok := HookTask(tt.h)
			if task != tt.task || ok != tt.ok {
				t.Errorf("HookTask = %q, %v; want %q, %v", task, ok, tt.task, tt.ok)
			}
		})
	}
}

func TestLocalHooks(t *testing.T) {
	good := []Hook{{"builtin", "trailing", "", nil, "", Selection{}}, {"https://x", "remote", "whatever", nil, "v1.0.0", Selection{}}, {"local", "lint", "mise run lint", nil, "", Selection{}}}
	lineIs(t, LocalHooks(good), OK, "hooks")
	lineIs(t, LocalHooks(nil), OK, "hooks")
	bad := append([]Hook{{"local", "custom-lint", "./lint.sh", nil, "", Selection{}}, {"local", "empty", "mise run ", nil, "", Selection{}}}, good...)
	got := LocalHooks(bad)
	lineIs(t, got, Missing, "hooks", "custom-lint, empty")
	if strings.Contains(got.Detail, "remote") || strings.Contains(got.Detail, "lint, lint") {
		t.Errorf("only the failing local hooks are named: %q", got.Detail)
	}
}

func TestUpstreamHooksArePinnedToAFixedRevision(t *testing.T) {
	upstream := func(rev string) []Hook {
		return []Hook{{Repo: "https://x/y", ID: "a", Rev: rev}, {Repo: "https://x/y", ID: "b", Rev: rev}}
	}
	for _, rev := range []string{"v1.2.3", "1.2.3", "0123456789abcdef0123456789abcdef01234567", "release-2", "v1", "feature/main"} {
		lineIs(t, LocalHooks(upstream(rev)), OK, "hooks")
	}
	for _, rev := range []string{"", "main", "master", "HEAD", "develop", "trunk", "latest", "stable", "Main", "refs/heads/main", "refs/heads/x"} {
		got := LocalHooks(upstream(rev))
		want := "https://x/y is pinned to " + rev + ", a moving revision: pin a tag or a commit"
		if rev == "" {
			want = "https://x/y has no revision: pin a tag or a commit"
		}
		lineIs(t, got, Missing, "hooks", want)
		if strings.Count(got.Detail, "https://x/y") != 1 {
			t.Errorf("a repository is named once: %q", got.Detail)
		}
	}
	// local, builtin and meta repositories have no revision
	for _, repo := range []string{"local", "builtin", "meta"} {
		lineIs(t, LocalHooks([]Hook{{Repo: repo, ID: "a", Entry: "mise run a"}}), OK, "hooks")
	}
	// both problems are reported
	mixed := LocalHooks([]Hook{{Repo: "local", ID: "x", Entry: "./x"}, {Repo: "https://x/y", ID: "a", Rev: "main"}})
	lineIs(t, mixed, Missing, "hooks", "local hooks whose entry", "moving revision")
}

func TestRenovate(t *testing.T) {
	validator := Hook{"https://github.com/renovatebot/pre-commit-hooks", "renovate-config-validator", "", nil, "", Selection{}}
	tests := []struct {
		name    string
		tracked []string
		hooks   []Hook
		want    string // detail, "" for OK
	}{
		{"root file and upstream hook", []string{"renovate.json"}, []Hook{validator}, ""},
		{"json5", []string{"renovate.json5"}, []Hook{validator}, ""},
		{"renovaterc", []string{".renovaterc"}, []Hook{validator}, ""},
		{"renovaterc.json", []string{".renovaterc.json"}, []Hook{validator}, ""},
		{"github dir", []string{".github/renovate.json"}, []Hook{validator}, ""},
		{"github dir json5", []string{".github/renovate.json5"}, []Hook{validator}, ""},
		{"gitlab dir", []string{".gitlab/renovate.json"}, []Hook{validator}, ""},
		{"gitlab dir json5", []string{".gitlab/renovate.json5"}, []Hook{validator}, ""},
		{"local hook by id", []string{"renovate.json"}, []Hook{{"local", "renovate-check", "mise run lint:json", nil, "", Selection{}}}, ""},
		{"local hook by task", []string{"renovate.json"}, []Hook{{"local", "check", "mise run lint:renovate", nil, "", Selection{}}}, ""},
		{"no file", []string{"README.md"}, []Hook{validator}, "no Renovate configuration file"},
		{"file in a subfolder", []string{"sub/renovate.json"}, []Hook{validator}, "no Renovate configuration file"},
		{"no file and no hook only says the file", nil, nil, "no Renovate configuration file"},
		{"no hook", []string{"renovate.json"}, []Hook{{"builtin", "trailing", "", nil, "", Selection{}}}, "no prek hook validates"},
		{"validator id from a local repo", []string{"renovate.json"}, []Hook{{"local", "renovate-config-validator", "echo", nil, "", Selection{}}}, "no prek hook validates"},
		{"local hook without mise run", []string{"renovate.json"}, []Hook{{"local", "renovate", "./check.sh", nil, "", Selection{}}}, "no prek hook validates"},
		{"local mise run hook unrelated to renovate", []string{"renovate.json"}, []Hook{{"local", "lint", "mise run lint", nil, "", Selection{}}}, "no prek hook validates"},
		{"remote hook of another id", []string{"renovate.json"}, []Hook{{"https://x", "renovate", "", nil, "", Selection{}}}, "no prek hook validates"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Renovate(tt.tracked, nil, tt.hooks)
			if tt.want == "" {
				lineIs(t, got, OK, "renovate")
				return
			}
			lineIs(t, got, Missing, "renovate", tt.want)
			if tt.name == "no hook" && !strings.Contains(strings.ToLower(got.Detail), "hook") {
				t.Error("the line says which hook is missing")
			}
		})
	}
}

func TestLegacy(t *testing.T) {
	lineIs(t, Legacy(Declaration{}, []string{"README.md", "sub/Makefile"}), OK, "legacy")
	for _, f := range []string{"Makefile", "Taskfile.yml", "Taskfile.yaml", "justfile"} {
		lineIs(t, Legacy(Declaration{}, []string{"a", f}), Missing, "legacy", f+" is tracked")
	}
	d := Declaration{LegacyTasks: []string{"Makefile: build, test"}}
	got := Legacy(d, []string{"Makefile"})
	lineIs(t, got, Missing, "legacy", "Makefile: build, test", "; Makefile is tracked")
	lineIs(t, Legacy(d, nil), Missing, "legacy", "[legacy] tasks")
}

func TestSocleOrder(t *testing.T) {
	var requirements []string
	for _, l := range Socle(Declaration{}, SocleFacts{}) {
		requirements = append(requirements, l.Requirement)
	}
	want := []string{"mise.toml", "tools", "tasks", "arguments", "task files", "check", "check tasks", "adr", "docs/README.md", "prek", "hooks", "renovate", "legacy"}
	if !reflect.DeepEqual(requirements, want) {
		t.Errorf("requirements = %v, want %v", requirements, want)
	}
}

func TestSocleJudgesTheFacts(t *testing.T) {
	task := Task{Description: "d"}
	check := Task{Description: "d", Params: []Param{{"arg", "level", "CHECK_LEVEL"}, {"flag", "plan", "CHECK_PLAN"}}}
	suite := Task{Description: "d", Sources: []string{"x"}}
	facts := SocleFacts{
		Mise: MiseConfig{
			Tools:      []Tool{{"prek", "0.5.10", "0.5.10", true, ""}},
			Tasks:      map[string]Task{"setup": task, "lint": task, "test": task, "check": check, "suite": suite},
			Docs:       "doc",
			CheckTasks: []string{"suite"}, CheckTasksSource: "mise.toml",
		},
		MisePresent: true, DocsFile: "doc", DocsFilePresent: true,
		ADRDir: "docs/adr", ADRDirPresent: true, DocsReadme: true, PrekPresent: true,
		Hooks:   []Hook{{"https://x", "renovate-config-validator", "", nil, "v1", Selection{}}},
		Tracked: []string{"docs/adr/0001-x.md", "renovate.json"},
	}
	for _, l := range Socle(Declaration{}, facts) {
		if l.Kind != OK {
			t.Errorf("%v", l)
		}
	}
	broken := facts
	broken.MisePresent, broken.DocsReadme = false, false
	if got := Socle(Declaration{}, broken); got[0].Kind != Missing || got[8].Kind != Missing {
		t.Errorf("facts are read by their own row: %v", got)
	}
}

func TestCovered(t *testing.T) {
	task := func(depends, runs []string) Task { return Task{Depends: depends, Runs: runs} }
	tasks := map[string]Task{
		"check":            task([]string{"lint"}, []string{"test", "mutation"}),
		"lint":             task([]string{"lint:*"}, nil),
		"lint:go":          task(nil, nil),
		"lint:py":          task(nil, nil),
		"lint:go:sub":      task(nil, nil),
		"test":             task(nil, []string{"test:unit"}),
		"test:unit":        task(nil, nil),
		"mutation":         task([]string{"mutation:**"}, nil),
		"mutation:go":      task(nil, []string{"mutation:go:deep"}),
		"mutation:go:deep": task(nil, nil),
		"script":           task(nil, nil),
		"orphan":           task(nil, nil),
		"hooked":           task([]string{"hooked-dep"}, nil),
		"hooked-dep":       task(nil, nil),
		"loop-a":           task([]string{"loop-b"}, nil),
		"loop-b":           task([]string{"loop-a"}, nil),
		"post":             {DependsPost: []string{"cleanup"}},
		"cleanup":          task(nil, nil),
		"withargs":         task([]string{"arg-dep --release"}, nil),
		"arg-dep":          task(nil, nil),
		"dot.name":         task(nil, nil),
		"dotXname":         task(nil, nil),
	}
	tests := []struct {
		name  string
		names []string
		tasks map[string]Task
		hooks []Hook
		want  []string
		not   []string
	}{
		{"depends and run entries, transitively", []string{"check"}, tasks, nil,
			[]string{"check", "lint", "test", "test:unit", "mutation"}, []string{"orphan", "script", "hooked"}},
		{"a star stays within a segment", []string{"check"}, tasks, nil,
			[]string{"lint:go", "lint:py"}, []string{"lint:go:sub"}},
		{"a double star crosses segments", []string{"check"}, tasks, nil,
			[]string{"mutation:go", "mutation:go:deep"}, nil},
		{"a double star does not match its own prefix alone", []string{"mutation"}, tasks, nil, []string{"mutation:go"}, []string{"check"}},
		{"a hook covers a task and what it depends on", []string{"check"}, tasks,
			[]Hook{{"local", "h", "mise run hooked", nil, "", Selection{}}},
			[]string{"hooked", "hooked-dep", "check"}, nil},
		{"a hook that is not a mise run covers nothing", []string{"check"}, tasks,
			[]Hook{{"local", "h", "./orphan.sh", nil, "", Selection{}}, {"https://x", "orphan", "mise run orphan", nil, "", Selection{}}}, nil, []string{"orphan"}},
		{"a cycle ends", []string{"loop-a"}, tasks, nil, []string{"loop-a", "loop-b"}, nil},
		{"depends_post runs", []string{"post"}, tasks, nil, []string{"post", "cleanup"}, nil},
		{"a dependency with arguments", []string{"withargs"}, tasks, nil, []string{"arg-dep"}, nil},
		{"a dot is not a joker", []string{"check"}, map[string]Task{"check": task([]string{"dot.name"}, nil), "dot.name": {}, "dotXname": {}},
			nil, []string{"dot.name"}, []string{"dotXname"}},
		{"entry that does not exist", []string{"gate"}, tasks, nil, nil, []string{"check", "gate"}},
		{"unknown reference", []string{"check"}, map[string]Task{"check": task([]string{"nowhere"}, []string{"alsonowhere"})}, nil, []string{"check"}, []string{"nowhere", "alsonowhere"}},
		{"blank reference", []string{"check"}, map[string]Task{"check": task([]string{"  "}, nil)}, nil, []string{"check"}, nil},
		{"a task named only in a script is not covered", []string{"check"},
			map[string]Task{"check": task(nil, []string{"script"}), "script": {}, "orphan": {}}, nil, []string{"script"}, []string{"orphan"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Covered(tt.names, tt.tasks, tt.hooks)
			for _, w := range tt.want {
				if !got[w] {
					t.Errorf("%s not covered, got %v", w, got)
				}
			}
			for _, n := range tt.not {
				if got[n] {
					t.Errorf("%s covered", n)
				}
			}
		})
	}
}

func TestUnlistedFolders(t *testing.T) {
	const detail = "folder not listed in config_roots of the root mise.toml"
	svc := []string{"orders", "billing"}
	tests := []struct {
		name    string
		tracked []string
		want    []string
	}{
		{"listed services only", []string{"mise.toml", "stack.toml", "orders/stack.toml", "orders/mise.toml", "billing/.mise.toml"}, nil},
		{"unlisted with stack.toml", []string{"svc3/stack.toml"}, []string{"svc3"}},
		{"unlisted with mise.toml only", []string{"svc3/mise.toml"}, []string{"svc3"}},
		{"unlisted with .mise.toml", []string{"svc3/.mise.toml"}, []string{"svc3"}},
		{"unlisted with .config/mise.toml", []string{"svc3/.config/mise.toml"}, []string{"svc3"}},
		{"unlisted with mise/config.toml", []string{"svc3/mise/config.toml"}, []string{"svc3"}},
		{"nested folder of a listed service", []string{"orders/tools/stack.toml", "orders/a/b/mise.toml"}, nil},
		{"a folder that only starts like a service", []string{"orders-old/stack.toml"}, []string{"orders-old"}},
		{"nested unlisted folder", []string{"libs/x/stack.toml"}, []string{"libs/x"}},
		{"the root files", []string{"stack.toml", "mise.toml", ".mise.toml", ".config/mise.toml", "mise/config.toml"}, nil},
		{"a bare folder", []string{"svc3/main.go", "svc3/README.md"}, nil},
		{"other files of the same names", []string{"svc3/config.toml", "svc3/other/config.toml", "svc3/stack.toml.bak", "svc3/xmise.toml"}, nil},
		{"several, once each and sorted", []string{"z/stack.toml", "z/mise.toml", "a/mise.toml", "m/.config/mise.toml"}, []string{"a", "m", "z"}},
		{"nothing tracked", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var want []Line
			for _, f := range tt.want {
				want = append(want, Line{Missing, f + "/config_roots", detail})
			}
			if got := UnlistedFolders(tt.tracked, svc); !reflect.DeepEqual(got, want) {
				t.Errorf("UnlistedFolders = %v, want %v", got, want)
			}
		})
	}
	if got := UnlistedFolders([]string{"svc3/stack.toml"}, nil); len(got) != 1 {
		t.Errorf("without services every folder is unlisted: %v", got)
	}
	if got := UnlistedFolders([]string{"svc3/stack.toml"}, svc); got[0].String() != "MISSING svc3/config_roots: "+detail {
		t.Errorf("line = %q", got[0])
	}
}

func TestAFileOnTheDiskOnlyIsReportedAsNotTracked(t *testing.T) {
	const f = " is not tracked by git"
	lineIs(t, MiseToml(false, []string{"mise.toml"}, nil), Missing, "mise.toml", "mise.toml"+f)
	lineIs(t, TaskDocs(nil, "", "", false, []string{"MISE.md"}), Missing, "tasks", "MISE.md"+f)
	lineIs(t, ADR("", false, []string{".adr-dir"}, nil), Missing, "adr", ".adr-dir"+f)
	lineIs(t, DocsReadme(false, []string{"docs/README.md"}), Missing, "docs/README.md", "docs/README.md"+f)
	lineIs(t, Prek(false, []string{"prek.toml", ".pre-commit-config.yaml"}, nil), Missing, "prek", "prek.toml"+f+"; .pre-commit-config.yaml"+f)
	lineIs(t, Renovate(nil, []string{"renovate.json"}, nil), Missing, "renovate", "renovate.json"+f)
	// With nothing on the disk, the row says what is missing.
	lineIs(t, DocsReadme(false, nil), Missing, "docs/README.md", "absent")
}

func TestSocleSendsEachRowItsUntrackedFiles(t *testing.T) {
	lines := Socle(Declaration{}, SocleFacts{Untracked: []string{
		"mise.toml", "MISE.md", ".adr-dir", "docs/README.md", "prek.toml", "renovate.json", ".github/renovate.json5", "unrelated"}})
	want := map[string]string{
		"mise.toml": "mise.toml is not", "tasks": "MISE.md is not", "adr": ".adr-dir is not",
		"docs/README.md": "docs/README.md is not", "prek": "prek.toml is not",
		"renovate": "renovate.json is not tracked by git",
	}
	for _, l := range lines {
		if w, ok := want[l.Requirement]; ok && !strings.Contains(l.Detail, w) {
			t.Errorf("%s: %q lacks %q", l.Requirement, l.Detail, w)
		}
		if strings.Contains(l.Detail, "unrelated") {
			t.Errorf("%s names a file it does not look for: %q", l.Requirement, l.Detail)
		}
	}
	if renovate := lines[11]; !strings.Contains(renovate.Detail, ".github/renovate.json5 is not tracked") {
		t.Errorf("renovate: %q", renovate.Detail)
	}
	if got := RenovateFiles(); len(got) != 8 || got[0] != "renovate.json" {
		t.Errorf("RenovateFiles = %v", got)
	}
}

func TestTaskFiles(t *testing.T) {
	tracked := []string{"mise-tasks/lint", "mise-tasks/test/unit"}
	tasks := map[string]Task{
		"check":     {Runs: []string{"lint", "test:unit"}},
		"lint":      {File: "mise-tasks/lint", Description: "d"},
		"test:unit": {File: "mise-tasks/test/unit"},
		"all":       {Depends: []string{"lint"}},
		"included":  {Commands: false},
	}
	lineIs(t, TaskFiles(tasks, tracked), OK, "task files")
	lineIs(t, TaskFiles(nil, nil), OK, "task files")

	tasks["mutation:go"] = Task{Commands: true}
	tasks["build"] = Task{Commands: true}
	got := TaskFiles(tasks, tracked)
	lineIs(t, got, Missing, "task files", "build: move it to mise-tasks/build; mutation:go: move it to mise-tasks/mutation/go")

	// A command in a task that is also a file is the file's business (mise.toml `file =`).
	tasks = map[string]Task{"x": {Commands: true, File: "mise-tasks/x"}}
	lineIs(t, TaskFiles(tasks, []string{"mise-tasks/x"}), OK, "task files")

	// A task file on the disk only.
	lineIs(t, TaskFiles(map[string]Task{"x": {File: "mise-tasks/x"}}, nil), Missing, "task files", "mise-tasks/x is not tracked by git")
	lineIs(t, TaskFiles(map[string]Task{"x": {Commands: true, File: "mise-tasks/x"}}, nil), Missing, "task files", "mise-tasks/x is not tracked by git")
}

func TestServiceSocle(t *testing.T) {
	task := Task{Description: "d", File: "mise-tasks/x", Body: "shellcheck x\nshfmt x\n"}
	facts := SocleFacts{
		Hooks:       []Hook{{Repo: "local", ID: "s", Entry: "mise run setup"}},
		Mise:        MiseConfig{Tools: []Tool{{"jq", "1.8.2", "1.8.2", true, ""}, {"shellcheck", "1.0.0", "1.0.0", true, ""}, {"shfmt", "1.0.0", "1.0.0", true, ""}}, Tasks: map[string]Task{"setup": task, "lint": task, "test": task, "check": task}, Docs: "doc"},
		MisePresent: true, PrekPresent: true, Tracked: []string{"mise-tasks/x"},
	}
	var names []string
	for _, l := range ServiceSocle(facts) {
		names = append(names, l.Requirement)
		if l.Kind != OK {
			t.Errorf("%v", l)
		}
	}
	if want := []string{"mise.toml", "tools", "tasks", "arguments", "task files", "hooks", "shell"}; !reflect.DeepEqual(names, want) {
		t.Errorf("rows = %v, want %v", names, want)
	}
	// Nothing of the root's rows is judged: no MISE.md, adr, README, prek, hooks, Renovate, legacy files.
	facts.Tracked = append(facts.Tracked, "Makefile")
	for _, l := range ServiceSocle(facts) {
		if l.Kind != OK {
			t.Errorf("a service is not judged on %v", l)
		}
	}
	facts.Mise.Tasks = map[string]Task{"a": {}, "setup": task, "lint": task, "test": task, "check": task}
	lineIs(t, ServiceSocle(facts)[2], Missing, "tasks", "no description: a")
	if got := ServiceSocle(facts)[2].Detail; strings.Contains(got, "MISE.md") {
		t.Errorf("a service's MISE.md is not judged: %q", got)
	}
	facts.MisePresent, facts.Untracked = false, []string{"mise.toml", "renovate.json"}
	lineIs(t, ServiceSocle(facts)[0], Missing, "mise.toml", "mise.toml is not tracked by git")
}

func TestHookRuns(t *testing.T) {
	tests := []struct {
		stages []string
		want   bool
	}{
		{nil, true}, {[]string{}, true}, {[]string{"pre-commit"}, true}, {[]string{"pre-push"}, true}, {[]string{"commit-msg"}, true},
		{[]string{"manual", "pre-push"}, true}, {[]string{"commit"}, true}, {[]string{"push"}, true},
		{[]string{"manual"}, false}, {[]string{"manual", "whatever"}, false}, {[]string{"unknown"}, false},
	}
	for _, tt := range tests {
		if got := (Hook{Stages: tt.stages}).Runs(); got != tt.want {
			t.Errorf("stages %v: Runs = %v, want %v", tt.stages, got, tt.want)
		}
	}
	for _, st := range gitStages {
		if !(Hook{Stages: []string{st}}).Runs() {
			t.Errorf("stage %s does not run", st)
		}
	}
}

func TestAManualHookReachesNothing(t *testing.T) {
	tasks := map[string]Task{"check": {}, "viahook": {}, "manualonly": {}}
	hooks := []Hook{
		{"local", "a", "mise run viahook", nil, "", Selection{}},
		{"local", "b", "mise run manualonly", []string{"manual"}, "", Selection{}},
	}
	got := Covered(nil, tasks, hooks)
	if !got["viahook"] || got["manualonly"] {
		t.Errorf("reached = %v", got)
	}
	validator := Hook{"https://x", "renovate-config-validator", "", []string{"manual"}, "", Selection{}}
	lineIs(t, Renovate([]string{"renovate.json"}, nil, []Hook{validator}), Missing, "renovate", "no prek hook validates")
	validator.Stages = []string{"pre-commit"}
	lineIs(t, Renovate([]string{"renovate.json"}, nil, []Hook{validator}), OK, "renovate")
	local := Hook{"local", "renovate-check", "mise run lint:renovate", []string{"manual"}, "", Selection{}}
	lineIs(t, Renovate([]string{"renovate.json"}, nil, []Hook{local}), Missing, "renovate")
}

func TestUnlistedFoldersKnowsEveryMiseConfigPath(t *testing.T) {
	for _, p := range MiseConfigPaths() {
		lines := UnlistedFolders([]string{"svc/" + p}, nil)
		if len(lines) != 1 || lines[0].Requirement != "svc/config_roots" {
			t.Errorf("svc/%s: %v", p, lines)
		}
		if got := UnlistedFolders([]string{p}, nil); len(got) != 0 {
			t.Errorf("%s at the root is not a folder to list: %v", p, got)
		}
	}
	if got := UnlistedFolders([]string{"a/.config/mise/config.toml", "b/mise.local.toml", "c/.mise.local.toml", "d/xmise.toml", "e/config.toml"}, nil); len(got) != 3 {
		t.Errorf("UnlistedFolders = %v", got)
	}
}

func TestOwnSourcesKeepsCheckTasksOfATrackedFileOnly(t *testing.T) {
	tracked := []string{"mise.toml"}
	tests := []struct {
		name, source string
		kept         bool
		dropped      int
	}{
		{"a tracked file", "mise.toml", true, 0},
		{"an untracked file", "extra.toml", false, 1},
		{"a local file", "mise.local.toml", false, 1},
		{"outside the folder", "", false, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			own, dropped := OwnSources(MiseConfig{CheckTasks: []string{"a"}, CheckTasksSource: tt.source}, tracked)
			if got := len(own.CheckTasks) == 1; got != tt.kept || len(dropped) != tt.dropped {
				t.Errorf("CheckTasks = %v, dropped = %v", own.CheckTasks, dropped)
			}
		})
	}
}

func TestOwnSources(t *testing.T) {
	cfg := MiseConfig{
		Docs:       "doc",
		CheckTasks: []string{"a"}, CheckTasksSource: "mise.toml",
		Tools: []Tool{
			{Name: "prek", Requested: "1.2.3", Resolved: "1.2.3", Installed: true, Source: "mise.local.toml"},
			{Name: "jq", Requested: "1.8.2", Resolved: "1.8.2", Installed: true, Source: "mise.toml"},
			{Name: "typos", Requested: "1.2.3", Resolved: "1.2.3", Installed: true, Source: "extra.toml"},
			{Name: "included", Requested: "1.2.3", Resolved: "1.2.3", Installed: true, Source: ""},
		},
		Tasks: map[string]Task{
			"a": {Source: "mise.toml"}, "b": {Source: "mise-tasks/b"}, "c": {Source: "mise-tasks/c"},
			"d": {Source: ".mise.local.toml"}, "e": {Source: ""},
		},
	}
	own, dropped := OwnSources(cfg, []string{"mise.toml", "mise-tasks/b", "mise.local.toml"})
	if !reflect.DeepEqual(own.CheckTasks, []string{"a"}) {
		t.Errorf("CHECK_TASKS is lost: %v", own.CheckTasks)
	}
	var tools []string
	for _, tl := range own.Tools {
		tools = append(tools, tl.Name)
	}
	if !reflect.DeepEqual(tools, []string{"jq", "included"}) {
		t.Errorf("tools = %v", tools)
	}
	var tasks []string
	for name := range own.Tasks {
		tasks = append(tasks, name)
	}
	slices.Sort(tasks)
	if !reflect.DeepEqual(tasks, []string{"a", "b", "e"}) {
		t.Errorf("tasks = %v", tasks)
	}
	want := []string{
		".mise.local.toml is a local configuration: its tools, tasks and CHECK_TASKS do not count",
		"extra.toml is not tracked by git: its tools, tasks and CHECK_TASKS do not count",
		"mise-tasks/c is not tracked by git: its tools, tasks and CHECK_TASKS do not count",
		"mise.local.toml is a local configuration: its tools, tasks and CHECK_TASKS do not count",
	}
	if !reflect.DeepEqual(dropped, want) {
		t.Errorf("dropped = %v, want %v", dropped, want)
	}
	if own.Docs != "doc" {
		t.Error("the generated documentation is kept")
	}
	if _, dropped := OwnSources(MiseConfig{}, nil); len(dropped) != 0 {
		t.Errorf("dropped = %v", dropped)
	}
}

func TestADroppedSourceIsReportedOnTheMiseRow(t *testing.T) {
	task := Task{Description: "d"}
	facts := SocleFacts{
		Mise:        MiseConfig{Tasks: map[string]Task{"setup": task, "lint": task, "test": task, "check": task}},
		MisePresent: true, Dropped: []string{"mise.local.toml is a local configuration: its tools, tasks and CHECK_TASKS do not count"},
	}
	lineIs(t, Socle(Declaration{}, facts)[0], Missing, "mise.toml", "mise.local.toml is a local configuration")
	lineIs(t, ServiceSocle(facts)[0], Missing, "mise.toml", "mise.local.toml is a local configuration")
	facts.MisePresent = false
	lineIs(t, Socle(Declaration{}, facts)[0], Missing, "mise.toml", "none of mise.toml", "; mise.local.toml is a local configuration")
	facts.Dropped = nil
	facts.MisePresent = true
	lineIs(t, Socle(Declaration{}, facts)[0], OK, "mise.toml")
}

func TestCheck(t *testing.T) {
	level, plan := Param{"arg", "level", "CHECK_LEVEL"}, Param{"flag", "plan", "CHECK_PLAN"}
	tests := []struct {
		name    string
		tasks   map[string]Task
		problem []string
	}{
		{"both bound", map[string]Task{"check": {Params: []Param{level, plan}}}, nil},
		{"no check task", nil, []string{"no argument with env CHECK_LEVEL", "no flag with env CHECK_PLAN"}},
		{"no argument", map[string]Task{"check": {Params: []Param{plan}}}, []string{"no argument with env CHECK_LEVEL"}},
		{"no flag", map[string]Task{"check": {Params: []Param{level}}}, []string{"no flag with env CHECK_PLAN"}},
		{"the level bound to another variable", map[string]Task{"check": {Params: []Param{{"arg", "level", "LEVEL"}, plan}}}, []string{"no argument with env CHECK_LEVEL"}},
		{"the level is a flag, not an argument", map[string]Task{"check": {Params: []Param{{"flag", "level", "CHECK_LEVEL"}, plan}}}, []string{"no argument with env CHECK_LEVEL"}},
		{"the plan is an argument, not a flag", map[string]Task{"check": {Params: []Param{level, {"arg", "plan", "CHECK_PLAN"}}}}, []string{"no flag with env CHECK_PLAN"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Check(tt.tasks)
			if len(tt.problem) == 0 {
				lineIs(t, got, OK, "check")
				return
			}
			lineIs(t, got, Missing, "check", tt.problem...)
			if want := strings.Join(tt.problem, "; "); got.Detail != want {
				t.Errorf("detail = %q, want %q", got.Detail, want)
			}
		})
	}
}

func TestCheckTasks(t *testing.T) {
	suite := Task{Commands: true, Sources: []string{"**/*.go"}}
	fileSuite := Task{File: "mise-tasks/t", Depends: []string{"build"}, Sources: []string{"x"}}
	tasks := map[string]Task{
		"a": suite, "b": suite, "file": fileSuite,
		"nosrc":    {Commands: true},
		"compose":  {Runs: []string{"a"}, Sources: []string{"x"}},
		"dep-only": {Depends: []string{"a"}, Sources: []string{"x"}},
		"both":     {Commands: true, Runs: []string{"a"}, Depends: []string{"a"}, Sources: []string{"x"}},
	}
	tests := []struct {
		name   string
		names  []string
		detail string
	}{
		{"suites that declare sources", []string{"a", "b"}, ""},
		{"a file task that depends on another", []string{"file"}, ""},
		{"a task with a command that also runs others", []string{"both"}, ""},
		{"an empty list", nil, "CHECK_TASKS is empty"},
		{"an unknown task", []string{"a", "ghost"}, "ghost does not exist"},
		{"no sources", []string{"nosrc"}, "nosrc declares no sources"},
		{"composes through run", []string{"compose"}, "compose composes other tasks: name the tasks it runs"},
		{"composes through depends", []string{"dep-only"}, "dep-only composes other tasks: name the tasks it runs"},
		{"every problem is named", []string{"ghost", "nosrc", "compose"},
			"ghost does not exist; nosrc declares no sources; compose composes other tasks: name the tasks it runs"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CheckTasks(tt.names, tasks)
			if tt.detail == "" {
				lineIs(t, got, OK, "check tasks")
				return
			}
			lineIs(t, got, Missing, "check tasks")
			if got.Detail != tt.detail {
				t.Errorf("detail = %q, want %q", got.Detail, tt.detail)
			}
		})
	}
}

func TestCoveredByTheListAndByTheHooks(t *testing.T) {
	tasks := map[string]Task{"listed": {}, "hooked": {Depends: []string{"hooked-dep"}}, "hooked-dep": {}, "manual": {}, "other": {}}
	hooks := []Hook{
		{"local", "h", "mise run hooked", nil, "", Selection{}},
		{"local", "m", "mise run manual", []string{"manual"}, "", Selection{}},
	}
	got := Covered([]string{"listed"}, tasks, hooks)
	for _, name := range []string{"listed", "hooked", "hooked-dep"} {
		if !got[name] {
			t.Errorf("%s is not covered: %v", name, got)
		}
	}
	for _, name := range []string{"manual", "other"} {
		if got[name] {
			t.Errorf("%s is covered: %v", name, got)
		}
	}
	if got := Covered(nil, tasks, nil); len(got) != 0 {
		t.Errorf("nothing covers anything: %v", got)
	}
}

func TestServiceSocleHasNoCheckRows(t *testing.T) {
	for _, l := range ServiceSocle(SocleFacts{}) {
		if l.Requirement == "check" || l.Requirement == "check tasks" {
			t.Errorf("a service is judged on %s: %v", l.Requirement, l)
		}
	}
}

func TestHookLints(t *testing.T) {
	tests := []struct {
		stages []string
		want   bool
	}{
		{nil, true}, {[]string{"pre-commit"}, true}, {[]string{"commit"}, true}, {[]string{"manual", "pre-commit"}, true},
		{[]string{"pre-push"}, false}, {[]string{"push"}, false}, {[]string{"commit-msg"}, false}, {[]string{"manual"}, false},
	}
	for _, tt := range tests {
		if got := (Hook{Stages: tt.stages}).Lints(); got != tt.want {
			t.Errorf("stages %v: Lints = %v, want %v", tt.stages, got, tt.want)
		}
	}
}

func TestAPrePushHookDoesNotCover(t *testing.T) {
	tasks := map[string]Task{"test": {Depends: []string{"test:go"}}, "test:go": {}, "lint:x": {}}
	hooks := []Hook{
		{"local", "t", "mise run test", []string{"pre-push"}, "", Selection{}},
		{"local", "l", "mise run lint:x", []string{"pre-commit"}, "", Selection{}},
	}
	got := Covered(nil, tasks, hooks)
	if got["test:go"] || got["test"] || !got["lint:x"] {
		t.Errorf("covered = %v", got)
	}
}

func TestEntries(t *testing.T) {
	suites := []string{"test:go"}
	if got := Entries(Declaration{Layout: "single"}, false, suites); !slices.Equal(got, suites) {
		t.Errorf("a single repo: %v", got)
	}
	if got := Entries(Declaration{Layout: "monorepo"}, false, suites); !slices.Equal(got, []string{"check"}) {
		t.Errorf("a monorepo root: %v", got)
	}
	if got := Entries(Declaration{Layout: "single"}, true, suites); !slices.Equal(got, []string{"check"}) {
		t.Errorf("a service: %v", got)
	}
}

func TestAMonorepoRootHasNoCheckRows(t *testing.T) {
	for _, l := range Socle(Declaration{Layout: "monorepo"}, SocleFacts{}) {
		if l.Requirement == "check" || l.Requirement == "check tasks" {
			t.Errorf("a monorepo root is judged on %s: %v", l.Requirement, l)
		}
	}
	rows := 0
	for _, l := range Socle(Declaration{Layout: "single"}, SocleFacts{}) {
		if l.Requirement == "check" || l.Requirement == "check tasks" {
			rows++
		}
	}
	if rows != 2 {
		t.Errorf("a single repo has %d check rows, want 2", rows)
	}
}
