package mutation

import (
	"reflect"
	"testing"
)

func skipped(file string, line int) Report {
	return Report{Mutants: []Mutant{{File: file, Line: line, Type: "CONDITIONALS_NEGATION", Status: "SKIPPED"}}}
}

func TestJudgeSkippedOnChangedLine(t *testing.T) {
	f, pass := Judge(skipped("pkg/a.go", 12), map[string]map[int]bool{"pkg/a.go": {12: true}}, true)
	if pass || !reflect.DeepEqual(f, []string{"SKIPPED ON CHANGED LINE pkg/a.go:12 CONDITIONALS_NEGATION"}) {
		t.Errorf("got %v %v", f, pass)
	}
}

func TestJudgeSkippedElsewherePasses(t *testing.T) {
	f, pass := Judge(skipped("pkg/a.go", 40), map[string]map[int]bool{"pkg/a.go": {12: true}}, true)
	if !pass || len(f) != 0 {
		t.Errorf("got %v %v", f, pass)
	}
}

func TestJudgeWithoutBaseIgnoresSkipped(t *testing.T) {
	_, pass := Judge(skipped("pkg/a.go", 12), map[string]map[int]bool{"pkg/a.go": {12: true}}, false)
	if !pass {
		t.Error("want pass")
	}
}

func TestJudgeLivedAndNotCovered(t *testing.T) {
	r := Report{Mutants: []Mutant{
		{File: "pkg/a.go", Line: 7, Type: "CONDITIONALS_NEGATION", Status: "LIVED"},
		{File: "pkg/b.go", Line: 3, Type: "ARITHMETIC_BASE", Status: "NOT COVERED"},
		{File: "pkg/b.go", Line: 4, Type: "ARITHMETIC_BASE", Status: "KILLED"},
	}}
	want := []string{"LIVED pkg/a.go:7 CONDITIONALS_NEGATION", "NOT COVERED pkg/b.go:3 ARITHMETIC_BASE"}
	for _, withBase := range []bool{false, true} {
		f, pass := Judge(r, nil, withBase)
		if pass || !reflect.DeepEqual(f, want) {
			t.Errorf("withBase=%v got %v %v", withBase, f, pass)
		}
	}
}

func TestVerdictEmptyReport(t *testing.T) {
	r, err := ParseReport([]byte(`{"files":null,"mutants_total":0}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, pass := Judge(r, nil, true); !pass {
		t.Error("want pass")
	}
}

func TestParseReport(t *testing.T) {
	r, err := ParseReport([]byte(`{"files":[{"file_name":"a.go","mutations":[` +
		`{"type":"T","status":"TIMED OUT","line":4,"column":1},{"type":"E","status":"ERRORED","line":3,"column":1},{"type":"U","status":"SKIPPED","line":5,"column":1},` +
		`{"type":"U","status":"SKIPPED","line":6,"column":1}]}],` +
		`"mutants_killed":1,"mutants_lived":2,"mutants_not_covered":3,"mutants_not_viable":4}`))
	if err != nil {
		t.Fatal(err)
	}
	want := Report{
		Mutants: []Mutant{{"a.go", 4, "T", "TIMED OUT"}, {"a.go", 3, "E", "ERRORED"}, {"a.go", 5, "U", "SKIPPED"}, {"a.go", 6, "U", "SKIPPED"}},
		Killed:  1, Lived: 2, NotCovered: 3, NotViable: 4, TimedOut: 1, Errored: 1, Skipped: 2,
	}
	if !reflect.DeepEqual(r, want) {
		t.Errorf("got %+v want %+v", r, want)
	}
}

func TestParseReportRejectsGarbage(t *testing.T) {
	if _, err := ParseReport([]byte("not json")); err == nil {
		t.Error("want an error")
	}
}

func TestChangedLinesHunkRanges(t *testing.T) {
	diff := "diff --git a/pkg/a.go b/pkg/a.go\n--- a/pkg/a.go\n+++ b/pkg/a.go\n@@ -10 +12,3 @@\n+x\n@@ -20,2 +5 @@\n+y\n"
	want := map[string]map[int]bool{"pkg/a.go": {12: true, 13: true, 14: true, 5: true}}
	if got := ChangedLines(diff); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestChangedLinesPureDeletion(t *testing.T) {
	diff := "--- a/pkg/a.go\n+++ b/pkg/a.go\n@@ -10,2 +9,0 @@\n-x\n-y\n"
	if got := ChangedLines(diff); len(got["pkg/a.go"]) != 0 {
		t.Errorf("got %v", got)
	}
}

func TestChangedLinesRename(t *testing.T) {
	diff := "diff --git a/old.go b/new.go\nsimilarity index 90%\nrename from old.go\nrename to new.go\n--- a/old.go\n+++ b/new.go\n@@ -3 +3 @@\n+x\n"
	if got := ChangedLines(diff); !got["new.go"][3] || len(got) != 1 {
		t.Errorf("got %v", got)
	}
}

func TestChangedLinesIgnoresTests(t *testing.T) {
	diff := "--- a/pkg/a_test.go\n+++ b/pkg/a_test.go\n@@ -3 +3 @@\n+x\n--- a/pkg/a.go\n+++ b/pkg/a.go\n@@ -4 +4 @@\n+y\n"
	got := ChangedLines(diff)
	if _, ok := got["pkg/a_test.go"]; ok || !got["pkg/a.go"][4] {
		t.Errorf("got %v", got)
	}
}

func TestJudgeErroredAndTimedOut(t *testing.T) {
	changed := map[string]map[int]bool{"pkg/a.go": {12: true}}
	for _, status := range []string{"ERRORED", "TIMED OUT"} {
		on := Report{Mutants: []Mutant{{File: "pkg/a.go", Line: 12, Type: "T", Status: status}}}
		off := Report{Mutants: []Mutant{{File: "pkg/a.go", Line: 40, Type: "T", Status: status}}}
		want := []string{status + " pkg/a.go:12 T"}
		if f, pass := Judge(on, changed, true); pass || !reflect.DeepEqual(f, want) {
			t.Errorf("%s changed with base: %v %v", status, f, pass)
		}
		if f, pass := Judge(off, changed, true); !pass || len(f) != 0 {
			t.Errorf("%s unchanged with base: %v %v", status, f, pass)
		}
		if f, pass := Judge(off, nil, false); pass || !reflect.DeepEqual(f, []string{status + " pkg/a.go:40 T"}) {
			t.Errorf("%s without base: %v %v", status, f, pass)
		}
	}
}

// TestJudgeUnknownFate: only the statuses that say a test saw the mutant, or that nothing could be tried, pass.
func TestJudgeUnknownFate(t *testing.T) {
	on := func(status string) Report {
		return Report{Mutants: []Mutant{{File: "pkg/a.go", Line: 40, Type: "T", Status: status}}}
	}
	for _, status := range []string{"KILLED", "NOT VIABLE", "RUN TIMED OUT", "SKIPPED"} {
		if f, pass := Judge(on(status), nil, true); !pass || len(f) != 0 {
			t.Errorf("%s: %v", status, f)
		}
	}
	for _, status := range []string{"FLAKY", "RUNNABLE", "killed", ""} {
		if f, pass := Judge(on(status), nil, true); pass || !reflect.DeepEqual(f, []string{status + " pkg/a.go:40 T"}) {
			t.Errorf("%q: %v", status, f)
		}
	}
}

func TestDetectedSlow(t *testing.T) {
	r, err := ParseReport([]byte(`{"files":[{"file_name":"a.go","mutations":[{"type":"T","status":"RUN TIMED OUT","line":4},{"type":"E","status":"KILLED","line":3}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if r.TimedOut != 1 || !reflect.DeepEqual(Shown(r), []string{"RUN TIMED OUT a.go:4 T"}) {
		t.Errorf("%+v %q", r, Shown(r))
	}
}
