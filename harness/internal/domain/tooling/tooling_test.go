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
	with := func(f func(*Declaration)) Declaration { d := goDecl(); f(&d); return d }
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
		{"unknown need", with(func(d *Declaration) { d.Tests = map[Need]Entry{"fuzz": {Task: "x"}} }), "[tests.fuzz]"},
		{"unknown exception key", with(func(d *Declaration) { d.Exceptions = map[Need]string{"fuzz": "r"} }), "fuzz"},
		{"stale exception", Declaration{Layout: "single", Exceptions: map[Need]string{Architecture: "r"}}, "stale exception"},
		{"reserved need exception is stale", with(func(d *Declaration) { d.Exceptions = map[Need]string{Load: "r"} }), "stale exception"},
		{"empty reason", with(func(d *Declaration) { d.Exceptions = map[Need]string{Architecture: ""} }), "a reason is required"},
		{"blank reason", with(func(d *Declaration) { d.Exceptions = map[Need]string{Architecture: " \t"} }), "a reason is required"},
		{"several unknown tests, first by name", with(func(d *Declaration) { d.Tests = map[Need]Entry{"zzz": {}, "bbb": {}, "ccc": {}} }), "[tests.bbb]"},
		{"several unknown exceptions, first by name", with(func(d *Declaration) { d.Exceptions = map[Need]string{"zzz": "r", "bbb": "r", "ccc": "r"} }), "bbb"},
		{"unknown exception reported before stale", with(func(d *Declaration) { d.Exceptions = map[Need]string{"fuzz": "r", Load: "r"} }), "fuzz"},
		{"stale exception first by name", with(func(d *Declaration) { d.Exceptions = map[Need]string{Vuln: "r", Load: ""} }), "load"},
		{"required exception", with(func(d *Declaration) { d.Exceptions = map[Need]string{Architecture: "r"} }), ""},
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

func TestValidateAcceptsEveryKnownNeedEntry(t *testing.T) {
	for _, need := range knownNeeds {
		t.Run(string(need), func(t *testing.T) {
			d := goDecl()
			d.Tests = map[Need]Entry{need: {Task: "x"}}
			if err := d.Validate(); err != nil {
				t.Errorf("%v", err)
			}
		})
	}
}

func TestRequired(t *testing.T) {
	tests := []struct {
		name string
		d    Declaration
		want []Need
	}{
		{"go unchanged", Declaration{Tools: []string{"go"}}, []Need{Unit, Architecture, Acceptance, Mutation}},
		{"helm hardened", Declaration{Tools: []string{"helm"}}, []Need{Unit, Architecture, Mutation, SAST}},
		{"docker hardened", Declaration{Tools: []string{"docker"}}, []Need{Acceptance, Vuln, Secrets}},
		{"union in the fixed order", Declaration{Tools: []string{"helm", "docker", "python"}},
			[]Need{Unit, Architecture, Acceptance, Mutation, SAST, Vuln, Secrets}},
		{"nothing", Declaration{}, nil},
		{"exposes alone", Declaration{Exposes: []string{"api"}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Required(tt.d); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Required = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNeeds(t *testing.T) {
	d := goDecl()
	d.Tests = map[Need]Entry{
		Unit:         {Task: "t", Tool: "x"},
		Architecture: {Tool: "only a tool"},
		Mutation:     {Task: " \t"},
	}
	d.Exceptions = map[Need]string{Acceptance: "why"}
	tasks := map[string]Task{"t": {}}
	want := []Line{
		{OK, "unit", ""},
		{Missing, "architecture", "no [tests.architecture] entry naming a task"},
		{Accepted, "acceptance", "why"},
		{Missing, "mutation", "no [tests.mutation] entry naming a task"},
	}
	if got := Needs(d, tasks, map[string]bool{"t": true}); !reflect.DeepEqual(got, want) {
		t.Errorf("Needs = %v, want %v", got, want)
	}
	if got := Needs(Declaration{}, nil, nil); len(got) != 0 {
		t.Errorf("Needs without requirement = %v", got)
	}
}

func TestNeedsWiring(t *testing.T) {
	d := Declaration{Tools: []string{"helm"}, Tests: map[Need]Entry{Unit: {Task: "t"}, Architecture: {Task: "t"}, Mutation: {Task: "m"}, SAST: {Task: "m"}}}
	tasks := map[string]Task{"t": {}, "m": {}}
	tests := []struct {
		name    string
		tasks   map[string]Task
		reached map[string]bool
		want    []Line
	}{
		{"all reached", tasks, map[string]bool{"t": true, "m": true}, []Line{{OK, "unit", ""}, {OK, "architecture", ""}, {OK, "mutation", ""}, {OK, "sast", ""}}},
		{"one does not exist", map[string]Task{"t": {}}, map[string]bool{"t": true, "m": true}, []Line{
			{OK, "unit", ""}, {OK, "architecture", ""}, {Missing, "mutation", "task m does not exist"}, {Missing, "sast", "task m does not exist"}}},
		{"one not reached", tasks, map[string]bool{"t": true}, []Line{
			{OK, "unit", ""}, {OK, "architecture", ""}, {Missing, "mutation", "task m is not reached by check or a hook"}, {Missing, "sast", "task m is not reached by check or a hook"}}},
		{"existence is judged before reach", map[string]Task{}, map[string]bool{"t": true}, []Line{
			{Missing, "unit", "task t does not exist"}, {Missing, "architecture", "task t does not exist"},
			{Missing, "mutation", "task m does not exist"}, {Missing, "sast", "task m does not exist"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Needs(d, tt.tasks, tt.reached); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Needs = %v, want %v", got, tt.want)
			}
		})
	}
	padded := d
	padded.Tests = map[Need]Entry{Unit: {Task: " t "}, Architecture: {Task: "t"}, Mutation: {Task: "m"}, SAST: {Task: "m"}}
	if got := Needs(padded, tasks, map[string]bool{"t": true, "m": true}); !Verdict(got) {
		t.Errorf("a task name padded with blanks is not found: %v", got)
	}
}

func TestNeedsOptionalEntries(t *testing.T) {
	tasks := map[string]Task{"t": {}, "m": {}}
	d := Declaration{Tools: []string{"go"}, Tests: map[Need]Entry{
		Unit: {Task: "t"}, Architecture: {Task: "t"}, Acceptance: {Task: "t"}, Mutation: {Task: "m"},
		Load: {Task: "m"}, API: {Tool: "bruno"}, SAST: {Task: "gone"}, UI: {Task: " "},
	}}
	reached := map[string]bool{"t": true, "m": true}
	want := []Line{
		{OK, "unit", ""}, {OK, "architecture", ""}, {OK, "acceptance", ""}, {OK, "mutation", ""},
		{Missing, "api", "no [tests.api] entry naming a task"}, {Missing, "ui", "no [tests.ui] entry naming a task"},
		{OK, "load", ""}, {Missing, "sast", "task gone does not exist"},
	}
	if got := Needs(d, tasks, reached); !reflect.DeepEqual(got, want) {
		t.Errorf("Needs = %v\nwant %v", got, want)
	}
	// An optional need is not required to be reached: only required ones are.
	d.Tests = map[Need]Entry{Unit: {Task: "t"}, Architecture: {Task: "t"}, Acceptance: {Task: "t"}, Mutation: {Task: "m"}, Load: {Task: "m"}}
	notReached := Needs(d, tasks, map[string]bool{"t": true})
	if notReached[3].Kind != Missing || notReached[4].Kind != OK {
		t.Errorf("required mutation is not reached, optional load needs no reach: %v", notReached)
	}
	if got := Needs(Declaration{Tools: []string{"go"}}, tasks, nil); len(got) != 4 {
		t.Errorf("a need without entry that is not required prints no line, a required one does: %v", got)
	}
}

func TestNeedsIgnoresTool(t *testing.T) {
	a, b := goDecl(), goDecl()
	a.Tests = map[Need]Entry{Unit: {Task: "t", Tool: "a"}}
	b.Tests = map[Need]Entry{Unit: {Task: "t", Tool: "b"}}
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
