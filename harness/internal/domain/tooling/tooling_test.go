package tooling

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain/catalog"
)

func goDecl() Declaration {
	return Declaration{Tools: []string{"go"}, Layout: "single"}
}

func TestValidate(t *testing.T) {
	with := func(f func(*Declaration)) Declaration {
		d := goDecl()
		d.Tools = []string{"go", "docker"}
		f(&d)
		return d
	}
	tests := []struct {
		name string
		d    Declaration
		want string // substring of the error, "" for none
	}{
		{"valid", goDecl(), ""},
		{"valid full", Declaration{Tools: []string{"go", "python", "docker", "helm"}, Layout: "monorepo", Exposes: []string{"api", "ui", "worker"}}, ""},
		{"empty tools", Declaration{Layout: "single", Tools: []string{}}, ""},
		{"unknown tool", with(func(d *Declaration) { d.Tools = []string{"cobol"} }), `tools: "cobol" unknown`},
		{"unknown tool after a known one", with(func(d *Declaration) { d.Tools = []string{"go", "cobol"} }), `"cobol"`},
		{"duplicate tool", with(func(d *Declaration) { d.Tools = []string{"go", "docker", "go"} }), `tools: "go" listed twice`},
		{"unknown layout", with(func(d *Declaration) { d.Layout = "mono" }), "layout"},
		{"empty layout", with(func(d *Declaration) { d.Layout = "" }), "layout"},
		{"unknown exposes", with(func(d *Declaration) { d.Exposes = []string{"cli"} }), "exposes"},
		{"unknown need", with(func(d *Declaration) { d.Tests = tests("go", Need("fuzz")) }), "[tests.go.fuzz]"},
		{"tests of a tool that is not listed", with(func(d *Declaration) { d.Tests = tests("helm", Unit) }), "[tests.helm]: helm is not in tools"},
		{"several unknown tests, first by name", with(func(d *Declaration) { d.Tests = tests("go", "zzz", "bbb", "ccc") }), "[tests.go.bbb]"},
		{"tests checked tool by tool in name order", with(func(d *Declaration) {
			d.Tests = tests("go", "fuzz")
			d.Tests["docker"] = tests("docker", "bar")["docker"]
		}), "[tests.docker.bar]"},
		{"unknown exception need", with(func(d *Declaration) { d.Exceptions = exceptions("go", "fuzz") }), "[exceptions.go]: fuzz: unknown need"},
		{"exception of a tool that is not listed", with(func(d *Declaration) { d.Exceptions = exceptions("helm", Unit) }), "[exceptions.helm.unit]: helm is not in tools"},
		{"stale exception", with(func(d *Declaration) { d.Exceptions = exceptions("go", Vuln) }), "stale exception: go does not require vuln"},
		{"reserved need exception is stale", with(func(d *Declaration) { d.Exceptions = exceptions("go", Load) }), "stale exception"},
		{"a need another tool requires is stale for this one", with(func(d *Declaration) { d.Exceptions = exceptions("docker", Unit) }), "stale exception: docker does not require unit"},
		{"empty reason", with(func(d *Declaration) {
			d.Exceptions = exceptions("go", Architecture)
			d.Exceptions["go"][Architecture] = ""
		}), "[exceptions.go]: architecture: a reason is required"},
		{"blank reason", with(func(d *Declaration) {
			d.Exceptions = exceptions("go", Architecture)
			d.Exceptions["go"][Architecture] = " \t"
		}), "a reason is required"},
		{"several unknown exceptions, first by name", with(func(d *Declaration) { d.Exceptions = exceptions("go", "zzz", "bbb", "ccc") }), "bbb"},
		{"unknown exception reported before stale", with(func(d *Declaration) { d.Exceptions = exceptions("go", "fuzz", Load) }), "fuzz"},
		{"stale before empty reason", with(func(d *Declaration) {
			d.Exceptions = exceptions("go", Vuln, Load)
			d.Exceptions["go"][Load] = ""
		}), "stale exception: go does not require load"},
		{"tools checked in name order", with(func(d *Declaration) {
			d.Exceptions = exceptions("go", Vuln)
			d.Exceptions["docker"] = exceptions("docker", Unit)["docker"]
		}), "stale exception: docker does not require unit"},
		{"required exception", with(func(d *Declaration) { d.Exceptions = exceptions("go", Architecture) }), ""},
		{"tests exception with free keys", with(func(d *Declaration) { d.Exceptions = exceptions(Tests, "test:a T2", "test:b") }), ""},
		{"tests exception without reason", with(func(d *Declaration) {
			d.Exceptions = exceptions(Tests, "test:a T2")
			d.Exceptions[Tests]["test:a T2"] = " "
		}), "[exceptions.tests]: test:a T2: a reason is required"},
		{"bodies exception with free keys", with(func(d *Declaration) { d.Exceptions = exceptions(Bodies, "a.go T.F") }), ""},
		{"complexity exception with free keys", with(func(d *Declaration) { d.Exceptions = exceptions(Complexity, "a.go T.F") }), ""},
		{"bodies exception without reason", with(func(d *Declaration) {
			d.Exceptions = exceptions(Bodies, "a.go F")
			d.Exceptions[Bodies]["a.go F"] = " "
		}), "[exceptions.bodies]: a.go F: a reason is required"},
		{"ci exception", with(func(d *Declaration) { d.Exceptions = exceptions(CI, CheckException) }), ""},
		{"ci exception for another need", with(func(d *Declaration) { d.Exceptions = exceptions(CI, Unit) }), "[exceptions.ci]: unit: unknown need"},
		{"ci exception without reason", with(func(d *Declaration) {
			d.Exceptions = exceptions(CI, CheckException)
			d.Exceptions[CI][CheckException] = ""
		}), "[exceptions.ci]: check: a reason is required"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.d.Validate()
			switch {
			case tt.want == "" && err != nil:
				t.Errorf("unexpected error %v", err)
			case tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)):
				t.Errorf("error %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

// tests is a [tests.<tool>] table with an entry naming task "t" for each need.
func tests(tool string, needs ...Need) map[string]map[Need]Entry {
	table := map[Need]Entry{}
	for _, need := range needs {
		table[need] = Entry{Task: "t"}
	}
	return map[string]map[Need]Entry{tool: table}
}

// exceptions is an [exceptions.<tool>] table giving the reason "r" for each need.
func exceptions(tool string, needs ...Need) map[string]map[Need]string {
	table := map[Need]string{}
	for _, need := range needs {
		table[need] = "r"
	}
	return map[string]map[Need]string{tool: table}
}

func TestValidateAcceptsEveryKnownNeedEntry(t *testing.T) {
	for _, need := range knownNeeds {
		t.Run(string(need), func(t *testing.T) {
			d := goDecl()
			d.Tests = tests("go", need)
			if err := d.Validate(); err != nil {
				t.Errorf("%v", err)
			}
		})
	}
}

func TestNeeds(t *testing.T) {
	d := goDecl()
	d.Tests = map[string]map[Need]Entry{"go": {
		Unit:         {Task: "t", Tool: "x"},
		Architecture: {Tool: "only a tool"},
		Mutation:     {Task: " \t"},
	}}
	d.Exceptions = exceptions("go", Acceptance)
	tasks := map[string]Task{"t": {}}
	want := []Line{
		{OK, "go/unit", ""},
		{Missing, "go/architecture", "no [tests.go.architecture] entry naming a task"},
		{Accepted, "go/acceptance", "r"},
		{Missing, "go/mutation", "no [tests.go.mutation] entry naming a task"},
	}
	if got := Needs(d, tasks, map[string]bool{"t": true}); !reflect.DeepEqual(got, want) {
		t.Errorf("Needs = %v, want %v", got, want)
	}
	if got := Needs(Declaration{}, nil, nil); len(got) != 0 {
		t.Errorf("Needs without requirement = %v", got)
	}
}

func TestNeedsWiring(t *testing.T) {
	d := Declaration{Tools: []string{"go", "helm"}, Tests: map[string]map[Need]Entry{
		"go":   {Unit: {Task: "t"}, Architecture: {Task: "t"}, Acceptance: {Task: "t"}, Mutation: {Task: "m"}},
		"helm": {Unit: {Task: "t"}, Architecture: {Task: "t"}, Mutation: {Task: "m"}, SAST: {Task: "m"}},
	}}
	tasks := map[string]Task{"t": {}, "m": {}}
	tests := []struct {
		name    string
		tasks   map[string]Task
		reached map[string]bool
		want    []Line
	}{
		{"all reached, in the order of the needs then of the tools", tasks, map[string]bool{"t": true, "m": true}, []Line{
			{OK, "go/unit", ""}, {OK, "helm/unit", ""}, {OK, "go/architecture", ""}, {OK, "helm/architecture", ""},
			{OK, "go/acceptance", ""}, {OK, "go/mutation", ""}, {OK, "helm/mutation", ""}, {OK, "helm/sast", ""}}},
		{"one does not exist", map[string]Task{"t": {}}, map[string]bool{"t": true, "m": true}, []Line{
			{OK, "go/unit", ""}, {OK, "helm/unit", ""}, {OK, "go/architecture", ""}, {OK, "helm/architecture", ""},
			{OK, "go/acceptance", ""}, {Missing, "go/mutation", "task m does not exist"}, {Missing, "helm/mutation", "task m does not exist"}, {Missing, "helm/sast", "task m does not exist"}}},
		{"one not reached", tasks, map[string]bool{"t": true}, []Line{
			{OK, "go/unit", ""}, {OK, "helm/unit", ""}, {OK, "go/architecture", ""}, {OK, "helm/architecture", ""},
			{OK, "go/acceptance", ""}, {Missing, "go/mutation", "task m is not in CHECK_TASKS or run by a hook"},
			{Missing, "helm/mutation", "task m is not in CHECK_TASKS or run by a hook"}, {Missing, "helm/sast", "task m is not in CHECK_TASKS or run by a hook"}}},
		{"existence is judged before reach", map[string]Task{}, map[string]bool{"t": true}, []Line{
			{Missing, "go/unit", "task t does not exist"}, {Missing, "helm/unit", "task t does not exist"},
			{Missing, "go/architecture", "task t does not exist"}, {Missing, "helm/architecture", "task t does not exist"},
			{Missing, "go/acceptance", "task t does not exist"}, {Missing, "go/mutation", "task m does not exist"},
			{Missing, "helm/mutation", "task m does not exist"}, {Missing, "helm/sast", "task m does not exist"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Needs(d, tt.tasks, tt.reached); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Needs = %v, want %v", got, tt.want)
			}
		})
	}
	padded := d
	padded.Tests = map[string]map[Need]Entry{
		"go":   {Unit: {Task: " t "}, Architecture: {Task: "t"}, Acceptance: {Task: "t"}, Mutation: {Task: "m"}},
		"helm": {Unit: {Task: "t"}, Architecture: {Task: "t"}, Mutation: {Task: "m"}, SAST: {Task: "m"}},
	}
	if got := Needs(padded, tasks, map[string]bool{"t": true, "m": true}); !Verdict(got) {
		t.Errorf("a task name padded with blanks is not found: %v", got)
	}
}

func TestNeedsAreDeclaredUnderEachTool(t *testing.T) {
	d := Declaration{Tools: []string{"go", "helm"}, Tests: map[string]map[Need]Entry{
		"go": {Unit: {Task: "t"}, Architecture: {Task: "t"}, Acceptance: {Task: "t"}, Mutation: {Task: "t"}},
	}}
	got := Needs(d, map[string]Task{"t": {}}, map[string]bool{"t": true})
	if got[1] != (Line{Missing, "helm/unit", "no [tests.helm.unit] entry naming a task"}) {
		t.Errorf("the unit of go does not fill the unit of helm: %v", got)
	}
}

func TestNeedsOptionalEntries(t *testing.T) {
	tasks := map[string]Task{"t": {}, "m": {}}
	d := Declaration{Tools: []string{"go", "docker"}, Tests: map[string]map[Need]Entry{
		"go": {
			Unit: {Task: "t"}, Architecture: {Task: "t"}, Acceptance: {Task: "t"}, Mutation: {Task: "m"},
			Load: {Task: "m"}, API: {Tool: "bruno"}, SAST: {Task: "gone"}, UI: {Task: " "},
		},
		"docker": {Vuln: {Task: "t"}, Secrets: {Task: "t"}, Acceptance: {Task: "t"}, DAST: {Task: "m"}},
	}}
	reached := map[string]bool{"t": true, "m": true}
	want := []Line{
		{OK, "go/unit", ""}, {OK, "go/architecture", ""}, {OK, "go/acceptance", ""}, {OK, "docker/acceptance", ""}, {OK, "go/mutation", ""},
		{OK, "docker/vuln", ""}, {OK, "docker/secrets", ""},
		{Missing, "go/api", "no [tests.go.api] entry naming a task"}, {Missing, "go/ui", "no [tests.go.ui] entry naming a task"},
		{OK, "go/load", ""}, {Missing, "go/sast", "task gone does not exist"}, {OK, "docker/dast", ""},
	}
	if got := Needs(d, tasks, reached); !reflect.DeepEqual(got, want) {
		t.Errorf("Needs = %v\nwant %v", got, want)
	}
	// An optional need is not required to be reached: only required ones are.
	d.Tests = map[string]map[Need]Entry{"go": {Unit: {Task: "t"}, Architecture: {Task: "t"}, Acceptance: {Task: "t"}, Mutation: {Task: "m"}, Load: {Task: "m"}}}
	notReached := Needs(Declaration{Tools: []string{"go"}, Tests: d.Tests}, tasks, map[string]bool{"t": true})
	if notReached[3].Kind != Missing || notReached[4].Kind != OK {
		t.Errorf("required mutation is not reached, optional load needs no reach: %v", notReached)
	}
	if got := Needs(Declaration{Tools: []string{"go"}}, tasks, nil); len(got) != 4 {
		t.Errorf("a need without entry that is not required prints no line, a required one does: %v", got)
	}
}

func TestNeedsIgnoresTool(t *testing.T) {
	a, b := goDecl(), goDecl()
	a.Tests = map[string]map[Need]Entry{"go": {Unit: {Task: "t", Tool: "a"}}}
	b.Tests = map[string]map[Need]Entry{"go": {Unit: {Task: "t", Tool: "b"}}}
	tasks, reached := map[string]Task{"t": {}}, map[string]bool{"t": true}
	if !reflect.DeepEqual(Needs(a, tasks, reached), Needs(b, tasks, reached)) {
		t.Error("tool changed the result")
	}
}

func TestCoherence(t *testing.T) {
	goTool, _ := catalog.Lookup("go")
	docker, _ := catalog.Lookup("docker")
	tests := []struct {
		name     string
		d        Declaration
		detected []catalog.Tool
		monorepo bool
		want     []Finding
	}{
		{"nothing detected", Declaration{Layout: "single"}, nil, false, nil},
		{"detected and listed", Declaration{Tools: []string{"go"}, Layout: "single"}, []catalog.Tool{goTool}, false, nil},
		{"listed and not detected", Declaration{Tools: []string{"go"}, Layout: "single"}, nil, false, nil},
		{"detected and absent", Declaration{Layout: "single"}, []catalog.Tool{goTool}, false,
			[]Finding{{"declaration", `tool go detected by go.mod and cmd/ or internal/: add "go" to tools`}}},
		{"several absent", Declaration{Tools: []string{"go"}, Layout: "single"}, []catalog.Tool{goTool, docker}, false,
			[]Finding{{"declaration", `tool docker detected by Dockerfile: add "docker" to tools`}}},
		{"monorepo root with single", Declaration{Layout: "single"}, nil, true, []Finding{{"declaration", `monorepo_root = true in mise config: layout must be "monorepo"`}}},
		{"monorepo root with monorepo", Declaration{Layout: "monorepo"}, nil, true, nil},
		{"monorepo layout without root", Declaration{Layout: "monorepo"}, nil, false,
			[]Finding{{"declaration", `layout = "monorepo" without monorepo_root = true in mise config`}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Coherence(tt.d, tt.detected, tt.monorepo); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Coherence = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestLineString(t *testing.T) {
	tests := []struct {
		line Line
		want string
	}{
		{Line{OK, "unit", ""}, "OK unit"},
		{Line{OK, "unit", "ignored"}, "OK unit"},
		{Line{Missing, "mutation", "no entry"}, "MISSING mutation: no entry"},
		{Line{Missing, "stack.toml", ""}, "MISSING stack.toml"},
		{Line{Accepted, "architecture", "why"}, "ACCEPTED architecture: why"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if got := tt.line.String(); got != tt.want {
				t.Errorf("String = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestVerdict(t *testing.T) {
	tests := []struct {
		name  string
		lines []Line
		want  bool
	}{
		{"empty", nil, true},
		{"ok and accepted", []Line{{OK, "a", ""}, {Accepted, "b", "r"}}, true},
		{"one missing", []Line{{OK, "a", ""}, {Missing, "b", ""}}, false},
		{"missing first", []Line{{Missing, "b", ""}, {OK, "a", ""}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Verdict(tt.lines); got != tt.want {
				t.Errorf("Verdict = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestInFolder(t *testing.T) {
	in := []Line{{Missing, "mutation", "no entry"}, {OK, "unit", ""}}
	got := InFolder("orders", in)
	want := []Line{{Missing, "orders/mutation", "no entry"}, {OK, "orders/unit", ""}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("InFolder = %v, want %v", got, want)
	}
	if in[0].Requirement != "mutation" {
		t.Error("the lines given are left as they are")
	}
	if got := InFolder("a", nil); len(got) != 0 {
		t.Errorf("InFolder of nothing = %v", got)
	}
}
