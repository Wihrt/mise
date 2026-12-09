package tooling

import (
	"reflect"
	"strings"
	"testing"
)

func goDecl() Declaration {
	return Declaration{Languages: []string{"go"}, Layout: "single"}
}

func TestValidate(t *testing.T) {
	with := func(f func(*Declaration)) Declaration { d := goDecl(); f(&d); return d }
	tests := []struct {
		name string
		d    Declaration
		want string // substring of the error, "" for none
	}{
		{"valid", goDecl(), ""},
		{"valid full", Declaration{Languages: []string{"go", "python"}, Layout: "monorepo", Exposes: []string{"api", "ui", "worker"}, Packages: []string{"docker", "helm"}}, ""},
		{"empty languages", Declaration{Layout: "single"}, ""},
		{"unknown language", with(func(d *Declaration) { d.Languages = []string{"rust"} }), "languages"},
		{"unknown language after a known one", with(func(d *Declaration) { d.Languages = []string{"go", "rust"} }), "languages"},
		{"unknown layout", with(func(d *Declaration) { d.Layout = "mono" }), "layout"},
		{"empty layout", with(func(d *Declaration) { d.Layout = "" }), "layout"},
		{"unknown exposes", with(func(d *Declaration) { d.Exposes = []string{"cli"} }), "exposes"},
		{"unknown package", with(func(d *Declaration) { d.Packages = []string{"deb"} }), "packages"},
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
		{"go", Declaration{Languages: []string{"go"}}, []Need{Unit, Architecture, Acceptance, Mutation}},
		{"python and helm", Declaration{Languages: []string{"python"}, Packages: []string{"helm"}}, []Need{Unit, Architecture, Acceptance, Mutation}},
		{"chart only", Declaration{Packages: []string{"helm"}}, []Need{Unit, Mutation}},
		{"docker only", Declaration{Packages: []string{"docker"}}, nil},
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
	d := Declaration{Packages: []string{"helm"}, Tests: map[Need]Entry{Unit: {Task: "t"}, Mutation: {Task: "m"}}}
	tasks := map[string]Task{"t": {}, "m": {}}
	tests := []struct {
		name    string
		tasks   map[string]Task
		reached map[string]bool
		want    []Line
	}{
		{"both reached", tasks, map[string]bool{"t": true, "m": true}, []Line{{OK, "unit", ""}, {OK, "mutation", ""}}},
		{"one does not exist", map[string]Task{"t": {}}, map[string]bool{"t": true, "m": true}, []Line{
			{OK, "unit", ""}, {Missing, "mutation", "task m does not exist"}}},
		{"one not reached", tasks, map[string]bool{"t": true}, []Line{
			{OK, "unit", ""}, {Missing, "mutation", "task m is not in CHECK_TASKS or run by a hook"}}},
		{"existence is judged before reach", map[string]Task{}, map[string]bool{"t": true}, []Line{
			{Missing, "unit", "task t does not exist"}, {Missing, "mutation", "task m does not exist"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Needs(d, tt.tasks, tt.reached); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Needs = %v, want %v", got, tt.want)
			}
		})
	}
	padded := Declaration{Packages: []string{"helm"}, Tests: map[Need]Entry{Unit: {Task: " t "}, Mutation: {Task: "m"}}}
	if got := Needs(padded, tasks, map[string]bool{"t": true, "m": true}); !Verdict(got) {
		t.Errorf("a task name padded with blanks is not found: %v", got)
	}
}

func TestNeedsOptionalEntries(t *testing.T) {
	tasks := map[string]Task{"t": {}, "m": {}}
	d := Declaration{Packages: []string{"helm"}, Tests: map[Need]Entry{
		Unit: {Task: "t"}, Mutation: {Task: "m"},
		Load: {Task: "m"}, Architecture: {Task: "t"}, API: {Tool: "bruno"}, SAST: {Task: "gone"}, UI: {Task: " "},
	}}
	reached := map[string]bool{"t": true, "m": true}
	want := []Line{
		{OK, "unit", ""}, {OK, "mutation", ""},
		{OK, "architecture", ""}, {Missing, "api", "no [tests.api] entry naming a task"}, {Missing, "ui", "no [tests.ui] entry naming a task"},
		{OK, "load", ""}, {Missing, "sast", "task gone does not exist"},
	}
	if got := Needs(d, tasks, reached); !reflect.DeepEqual(got, want) {
		t.Errorf("Needs = %v\nwant %v", got, want)
	}
	// An optional need is not required to be reached: only required ones are.
	if got := Needs(d, tasks, map[string]bool{"t": true, "m": true})[2]; got.Kind != OK {
		t.Errorf("architecture = %v", got)
	}
	uncovered := Needs(Declaration{Packages: []string{"helm"}, Tests: map[Need]Entry{Unit: {Task: "t"}, Mutation: {Task: "m"}, Load: {Task: "m"}}},
		tasks, map[string]bool{"t": true})
	if uncovered[1].Kind != Missing || uncovered[2].Kind != OK {
		t.Errorf("required mutation is not reached, optional load needs no reach: %v", uncovered)
	}
	if got := Needs(Declaration{Languages: []string{"go"}}, tasks, nil); len(got) != 4 {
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
	tests := []struct {
		name  string
		d     Declaration
		facts Facts
		want  []string // substrings, one per finding
	}{
		{"nothing present", Declaration{Layout: "single"}, Facts{}, nil},
		{"go.mod without go", Declaration{Layout: "single"}, Facts{GoMod: true}, []string{"go.mod"}},
		{"go.mod with go", goDecl(), Facts{GoMod: true}, nil},
		{"go declared without go.mod", goDecl(), Facts{}, nil},
		{"pyproject with src without python", Declaration{Layout: "single"}, Facts{PyprojectWithSrc: true}, []string{"pyproject.toml"}},
		{"pyproject with python", Declaration{Languages: []string{"python"}, Layout: "single"}, Facts{PyprojectWithSrc: true}, nil},
		{"python declared without pyproject", Declaration{Languages: []string{"python"}, Layout: "single"}, Facts{}, nil},
		{"Dockerfile without docker", Declaration{Layout: "single"}, Facts{Dockerfile: true}, []string{"Dockerfile"}},
		{"Dockerfile with docker", Declaration{Layout: "single", Packages: []string{"docker"}}, Facts{Dockerfile: true}, nil},
		{"docker declared without Dockerfile", Declaration{Layout: "single", Packages: []string{"docker"}}, Facts{}, nil},
		{"chart without helm", Declaration{Layout: "single"}, Facts{Chart: true}, []string{"Chart.yaml"}},
		{"chart with helm", Declaration{Layout: "single", Packages: []string{"helm"}}, Facts{Chart: true}, nil},
		{"helm declared without chart", Declaration{Layout: "single", Packages: []string{"helm"}}, Facts{}, nil},
		{"monorepo root with single", Declaration{Layout: "single"}, Facts{MonorepoRoot: true}, []string{"monorepo_root"}},
		{"monorepo root with monorepo", Declaration{Layout: "monorepo"}, Facts{MonorepoRoot: true}, nil},
		{"monorepo layout without root", Declaration{Layout: "monorepo"}, Facts{}, []string{"monorepo"}},
		{"several", Declaration{Layout: "single"}, Facts{GoMod: true, Dockerfile: true}, []string{"go.mod", "Dockerfile"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Coherence(tt.d, tt.facts)
			if len(got) != len(tt.want) {
				t.Fatalf("findings = %v, want %d", got, len(tt.want))
			}
			for i, w := range tt.want {
				if !strings.Contains(got[i].Detail, w) {
					t.Errorf("finding %d = %q, want %q in it", i, got[i].Detail, w)
				}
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
