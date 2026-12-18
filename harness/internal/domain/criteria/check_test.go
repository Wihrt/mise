package criteria

import (
	"reflect"
	"strings"
	"testing"
)

func registry(entries ...Entry) *Registry { return &Registry{Entries: entries} }

func set(items ...string) map[string]bool {
	m := map[string]bool{}
	for _, i := range items {
		m[i] = true
	}
	return m
}

func lines(vs []Violation) []string {
	var out []string
	for _, v := range vs {
		out = append(out, v.String())
	}
	return out
}

func proved(id ID, line int, proof string) Entry {
	return Entry{ID: id, Line: line, Proofs: []string{proof}}
}

func TestViolationString(t *testing.T) {
	v := Violation{File: "f.md", Line: 3, ID: "ABC-001", Reason: "why"}
	if got := v.String(); got != "f.md:3: ABC-001: why" {
		t.Errorf("String = %q", got)
	}
}

func TestCheckDefinitionNotInRegistry(t *testing.T) {
	in := Input{
		Registry:    registry(),
		Definitions: []Definition{{"ABC-001", "docs/specs/x.md", 4}},
	}
	vs := Check(in)
	want := []Violation{{"docs/specs/x.md", 4, "ABC-001", "not in TESTS.md", []string{"docs/specs/x.md", "TESTS.md"}}}
	if !reflect.DeepEqual(vs, want) {
		t.Errorf("got %+v, want %+v", vs, want)
	}
}

func TestCheckDefinitionWithoutRegistryFile(t *testing.T) {
	vs := Check(Input{Definitions: []Definition{{"ABC-001", "s.md", 4}}})
	if got := lines(vs); !reflect.DeepEqual(got, []string{"s.md:4: ABC-001: no TESTS.md"}) {
		t.Errorf("got %v", got)
	}
}

func TestCheckNothingToJudgePasses(t *testing.T) {
	if vs := Check(Input{}); len(vs) != 0 {
		t.Errorf("got %v", vs)
	}
}

func TestCheckDefinitionIsAnEntryOrReplaced(t *testing.T) {
	in := Input{
		Registry: registry(
			proved("ABC-002", 1, "t.go"),
			Entry{ID: "ABC-003", Line: 5, Proofs: []string{"t.go"}, Replaces: []ID{"ABC-001"}},
		),
		Definitions: []Definition{{"ABC-001", "s.md", 4}, {"ABC-002", "s.md", 5}},
		Citations:   []Citation{{"ABC-002", "t.go", 1}, {"ABC-003", "t.go", 2}},
		Files:       set("t.go"),
	}
	if vs := Check(in); len(vs) != 0 {
		t.Errorf("got %v", lines(vs))
	}
}

func TestCheckEntryWithoutProof(t *testing.T) {
	vs := Check(Input{Registry: registry(Entry{ID: "ABC-001", Line: 3})})
	want := []Violation{{"TESTS.md", 3, "ABC-001", "no Implemented by", []string{"TESTS.md"}}}
	if !reflect.DeepEqual(vs, want) {
		t.Errorf("got %+v, want %+v", vs, want)
	}
}

func TestCheckProofMustBeTrackedAndCite(t *testing.T) {
	reg := registry(proved("ABC-001", 3, "tests/a.go"))
	cases := []struct {
		name string
		in   Input
		want []Violation
	}{
		{"missing", Input{Registry: reg},
			[]Violation{{"TESTS.md", 3, "ABC-001", "tests/a.go: not a tracked file", []string{"TESTS.md", "tests/a.go"}}}},
		{"not citing", Input{Registry: reg, Files: set("tests/a.go"), Citations: []Citation{{"XYZ-002", "tests/a.go", 1}, {"ABC-001", "other.go", 1}}},
			[]Violation{{"TESTS.md", 3, "ABC-001", "tests/a.go: does not cite [ABC-001]", []string{"TESTS.md", "tests/a.go"}}}},
		{"citing", Input{Registry: reg, Files: set("tests/a.go"), Citations: []Citation{{"ABC-001", "tests/a.go", 1}}}, nil},
		{"folder", Input{Registry: registry(proved("ABC-001", 3, "tests")), Files: set("tests/a.go"), Dirs: set("tests"), Citations: []Citation{{"ABC-001", "tests/a.go", 1}}},
			[]Violation{{"TESTS.md", 3, "ABC-001", "tests: not a file", []string{"TESTS.md", "tests"}}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Check(c.in); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestCheckLongerIDDoesNotCiteTheShorter(t *testing.T) {
	in := Input{
		Registry:  registry(proved("ABC-1", 1, "t.go")),
		Files:     set("t.go"),
		Citations: FindCitations("t.go", "[ABC-10]"),
	}
	got := lines(Check(in))
	if len(got) != 2 || !strings.Contains(got[0], "does not cite [ABC-1]") || !strings.Contains(got[1], "t.go:1: ABC-10: cited but not in TESTS.md") {
		t.Errorf("got %v", got)
	}
}

func TestCheckOrphanCitation(t *testing.T) {
	in := Input{
		Registry: registry(proved("ABC-001", 1, "t.go")),
		Files:    set("t.go"),
		Citations: []Citation{
			{"ABC-001", "t.go", 1},
			{"ABC-099", "b.mjs", 7},
			{"ABC-099", "note.md", 1},
			{"XYZ-001", "c.txt", 1},
		},
	}
	want := []Violation{{"b.mjs", 7, "ABC-099", "cited but not in TESTS.md", []string{"b.mjs", "TESTS.md"}}}
	if got := Check(in); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestCheckDefinedTwice(t *testing.T) {
	in := Input{
		Registry:  registry(proved("ABC-001", 1, "t.go"), proved("ABC-001", 9, "t.go")),
		Files:     set("t.go"),
		Citations: []Citation{{"ABC-001", "t.go", 1}},
	}
	want := []Violation{{"TESTS.md", 9, "ABC-001", "defined twice", []string{"TESTS.md"}}}
	if got := Check(in); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestCheckEntryAndReplaced(t *testing.T) {
	in := Input{
		Registry: registry(
			proved("ABC-001", 1, "t.go"),
			Entry{ID: "ABC-002", Line: 6, Proofs: []string{"t.go"}, Replaces: []ID{"ABC-001"}},
		),
		Files:     set("t.go"),
		Citations: []Citation{{"ABC-001", "t.go", 1}, {"ABC-002", "t.go", 1}},
	}
	want := []Violation{{"TESTS.md", 6, "ABC-001", "both an entry and replaced", []string{"TESTS.md"}}}
	if got := Check(in); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestCheckSortsByFileThenLine(t *testing.T) {
	in := Input{
		Registry: registry(proved("ABC-001", 1, "t.go")),
		Files:    set("t.go"),
		Citations: []Citation{
			{"ABC-001", "t.go", 1},
			{"ABC-090", "z.go", 1}, {"ABC-091", "b.go", 9}, {"ABC-092", "b.go", 2},
		},
		Definitions: []Definition{{"ABC-005", "a.md", 3}},
	}
	want := []string{
		"a.md:3: ABC-005: not in TESTS.md",
		"b.go:2: ABC-092: cited but not in TESTS.md",
		"b.go:9: ABC-091: cited but not in TESTS.md",
		"z.go:1: ABC-090: cited but not in TESTS.md",
	}
	if got := lines(Check(in)); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestSelectKeepsViolationsInvolvingAChangedFile(t *testing.T) {
	vs := []Violation{
		{File: "a", Involved: []string{"a", "TESTS.md"}},
		{File: "b", Involved: []string{"b", "TESTS.md"}},
		{File: "c"},
	}
	if got := Select(vs, []string{"b"}); !reflect.DeepEqual(got, vs[1:2]) {
		t.Errorf("got %+v", got)
	}
	if got := Select(vs, []string{"TESTS.md"}); !reflect.DeepEqual(got, vs[:2]) {
		t.Errorf("got %+v", got)
	}
	if got := Select(vs, nil); len(got) != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestCheckPlanned(t *testing.T) {
	const plan = "docs/plans/p.md"
	named := map[string]map[ID]bool{plan: {"ABC-001": true, "ABC-0010": true}, "docs/plans/q.md": {"ABC-0010": true}}
	files := set(plan, "docs/plans/q.md", "docs/notes.md")
	planned := func(plans ...string) Entry { return Entry{ID: "ABC-001", Line: 3, Plans: plans} }
	for name, tc := range map[string]struct {
		entry Entry
		want  []Violation
	}{
		"named by the plan":    {planned(plan), nil},
		"not a plan":           {planned("docs/notes.md"), []Violation{{"TESTS.md", 3, "ABC-001", "docs/notes.md: not a tracked plan", []string{"TESTS.md", "docs/notes.md"}}}},
		"not tracked":          {planned("docs/plans/absent.md"), []Violation{{"TESTS.md", 3, "ABC-001", "docs/plans/absent.md: not a tracked plan", []string{"TESTS.md", "docs/plans/absent.md"}}}},
		"prefix of another id": {planned("docs/plans/q.md"), []Violation{{"TESTS.md", 3, "ABC-001", "docs/plans/q.md: does not name ABC-001", []string{"TESTS.md", "docs/plans/q.md"}}}},
		"two plans, one wrong": {planned(plan, "docs/plans/q.md"), []Violation{{"TESTS.md", 3, "ABC-001", "docs/plans/q.md: does not name ABC-001", []string{"TESTS.md", "docs/plans/q.md"}}}},
		"proved and planned": {
			Entry{ID: "ABC-001", Line: 3, Plans: []string{plan}, Proofs: []string{"a_test.go"}},
			[]Violation{{"TESTS.md", 3, "ABC-001", "both implemented and planned", []string{"TESTS.md"}}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := set("a_test.go")
			for k := range files {
				f[k] = true
			}
			in := Input{
				Registry:  registry(tc.entry),
				Files:     f,
				Named:     named,
				Citations: []Citation{{"ABC-001", "a_test.go", 1}},
			}
			if got := Check(in); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}
