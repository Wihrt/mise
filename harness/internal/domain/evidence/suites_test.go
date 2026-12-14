package evidence

import (
	"slices"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain/checkreport"
	"github.com/Wihrt/mise/harness/internal/domain/testreport"
)

func report(tasks ...checkreport.Task) checkreport.Report { return checkreport.Report{Tasks: tasks} }

func task(name, status string) checkreport.Task { return checkreport.Task{Name: name, Status: status} }

func junit(byTask map[string][]testreport.Case) testreport.Set {
	return testreport.Set{Enabled: true, ByTask: byTask}
}

var one = []testreport.Case{{Name: "T1", Status: testreport.Passed}}

func lines(fs []Finding) []string {
	out := []string{}
	for _, f := range fs {
		out = append(out, f.Line())
	}
	return out
}

func TestTestSuitesKeepsTheTasksNamedTest(t *testing.T) {
	got := TestSuites([]string{"lint", "test:go", "mutation:go", "test:hooks", "testing"})
	if want := []string{"test:go", "test:hooks"}; !slices.Equal(got, want) {
		t.Errorf("TestSuites = %v, want %v", got, want)
	}
}

func TestSuitesJudgesWhatEachSuiteWrote(t *testing.T) {
	suites := []string{"test:a"}
	cases := []struct {
		name   string
		report checkreport.Report
		set    testreport.Set
		full   bool
		want   []string
	}{
		{"passed with a test", report(task("test:a", "passed")), junit(map[string][]testreport.Case{"test:a": one}), true, []string{}},
		{"failed with a test", report(task("test:a", "failed")), junit(map[string][]testreport.Case{"test:a": one}), true, []string{}},
		{"JUnit without test", report(task("test:a", "passed")), junit(map[string][]testreport.Case{"test:a": nil}), true, []string{"NO TESTS test:a"}},
		{"no JUnit", report(task("test:a", "passed")), junit(map[string][]testreport.Case{}), true, []string{"NO REPORT test:a"}},
		{"no folder", report(task("test:a", "passed")), testreport.Set{}, false, []string{"NO REPORT test:a"}},
		{"unreadable JUnit", report(task("test:a", "passed")), testreport.Set{Enabled: true, Warnings: []string{"test-a.xml: not a JUnit report"}}, true, []string{"NO REPORT test:a"}},
		{"absent from the report, full", report(), junit(nil), true, []string{"NOT RUN test:a"}},
		{"absent from the report, normal", report(), junit(nil), false, []string{}},
		{"not run, full", report(task("test:a", "not_run")), junit(nil), true, []string{"NOT RUN test:a"}},
		{"not run, normal", report(task("test:a", "not_run")), junit(nil), false, []string{}},
	}
	for _, c := range cases {
		if got := lines(Suites(c.report, c.set, suites, c.full)); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestSuitesJudgesOnlyTheSuitesItIsGiven(t *testing.T) {
	r := report(task("lint", "passed"), task("test:a", "passed"), task("test:b", "passed"))
	got := lines(Suites(r, junit(map[string][]testreport.Case{"test:a": one}), []string{"test:a", "test:b"}, true))
	if want := []string{"NO REPORT test:b"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
