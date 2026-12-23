package checkreport

import (
	"encoding/xml"
	"fmt"
	"github.com/Wihrt/mise/harness/internal/domain/testreport"
	"strings"
	"testing"
)

const (
	greenReport = `{"version":1,"status":"passed","duration_ms":9000,"tasks":[
{"name":"a","status":"passed","exit_code":0,"duration_ms":400},
{"name":"b","status":"passed","exit_code":0,"duration_ms":194000}]}`
	redReport = `{"version":1,"status":"failed","duration_ms":5000,"tasks":[
{"name":"a","status":"passed","exit_code":0,"duration_ms":400},
{"name":"up","status":"passed","exit_code":0,"duration_ms":10},
{"name":"b","status":"failed","exit_code":3,"duration_ms":4000}]}`
	cancelled = `{"version":1,"status":"failed","duration_ms":1,"tasks":[
{"name":"a","status":"cancelled","exit_code":null,"duration_ms":null},
{"name":"b","status":"not_run","exit_code":null,"duration_ms":null},
{"name":"c","status":"exotic","exit_code":null,"duration_ms":7}]}`
	empty = `{"version":1,"status":"passed","duration_ms":57,"tasks":[]}`
)

func mustParse(t *testing.T, data string) Report {
	t.Helper()
	r, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestParseRefusesWhatIsNotAReport(t *testing.T) {
	for name, data := range map[string]string{
		"empty":         "",
		"not json":      "{nope",
		"no tasks":      `{"version":1,"status":"passed"}`,
		"no version":    `{"status":"passed","tasks":[]}`,
		"version 2":     `{"version":2,"status":"passed","tasks":[]}`,
		"nameless":      `{"version":1,"status":"passed","tasks":[{"status":"passed"}]}`,
		"statusless":    `{"version":1,"status":"passed","tasks":[{"name":"a"}]}`,
		"array":         `[]`,
		"no run status": `{"version":1,"tasks":[]}`,
	} {
		if _, err := Parse(data); err == nil {
			t.Errorf("%s: parsed without error", name)
		}
	}
}

func TestFormatDuration(t *testing.T) {
	for ms, want := range map[int64]string{
		0: "0ms", 31: "31ms", 99: "99ms", 100: "0.1s", 400: "0.4s", 949: "0.9s", 950: "1.0s", 4000: "4.0s",
		59949: "59.9s", 59950: "1m00s", 60000: "1m00s", 194000: "3m14s", 3600000: "1h00m00s", 3725000: "1h02m05s",
	} {
		if got := FormatDuration(ms); got != want {
			t.Errorf("FormatDuration(%d) = %q, want %q", ms, got, want)
		}
	}
}

func TestTable(t *testing.T) {
	tests := []struct {
		name, data string
		suites     []string
		want       []string
		unwanted   []string
	}{
		{"all passed", greenReport, nil, []string{"a ", "passed", "0.4s", "3m14s", "total: 2 passed (2 tasks) in 9.0s, passed"}, []string{"failed"}},
		{"one failed first", redReport, []string{"a", "b"}, []string{"b", "failed", "exit 3", "4.0s", "up", "(dependency)", "total: 1 failed, 2 passed (3 tasks) in 5.0s, failed"}, nil},
		{"cancelled and unknown", cancelled, nil, []string{"cancelled", "not_run", "exotic", "total: 1 cancelled, 1 not_run, 1 exotic (3 tasks) in 1ms, failed"}, nil},
		{"empty", empty, nil, []string{"check full: no task ran, passed"}, nil},
	}
	for _, tt := range tests {
		got := Table(mustParse(t, tt.data), "check full", tt.suites, testreport.Set{})
		for _, w := range tt.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: missing %q in\n%s", tt.name, w, got)
			}
		}
		for _, w := range tt.unwanted {
			if strings.Contains(got, w) {
				t.Errorf("%s: unexpected %q in\n%s", tt.name, w, got)
			}
		}
	}
}

func TestTableListsFailuresFirstThenReportOrder(t *testing.T) {
	got := strings.Split(Table(mustParse(t, redReport), "check full", []string{"a", "b"}, testreport.Set{}), "\n")
	for i, prefix := range []string{"SUITE", "b", "a", "up"} {
		if !strings.HasPrefix(got[i], prefix) {
			t.Fatalf("line %d = %q, want prefix %q\n%s", i, got[i], prefix, strings.Join(got, "\n"))
		}
	}
	if strings.Contains(got[2], "dependency") || !strings.Contains(got[3], "dependency") {
		t.Errorf("dependency marking wrong:\n%s", strings.Join(got, "\n"))
	}
}

func TestTableMarksNoDependencyWithoutTheSuiteList(t *testing.T) {
	if got := Table(mustParse(t, redReport), "check full", nil, testreport.Set{}); strings.Contains(got, "dependency") {
		t.Errorf("marked a dependency without CHECK_TASKS:\n%s", got)
	}
}

func TestMarkdown(t *testing.T) {
	got := Markdown(mustParse(t, redReport), "check full", []string{"a", "b"}, testreport.Set{})
	for _, w := range []string{"### check full\n", "| Suite | Result | Duration | Tests |\n|---|---|---|---|\n", "| b | failed | 4.0s |  |\n", "| a | passed | 0.4s |  |\n", "| up (dependency) | passed | 10ms |  |\n", "**Total**: "} {
		if !strings.Contains(got, w) {
			t.Errorf("missing %q in\n%s", w, got)
		}
	}
	if strings.Index(got, "| b |") > strings.Index(got, "| a |") {
		t.Errorf("failure not first:\n%s", got)
	}
}

func TestMarkdownEscapesPipesAndSaysWhenNothingRan(t *testing.T) {
	r := Report{Status: "passed", Tasks: []Task{{Name: "a|b", Status: "passed"}}}
	if got := Markdown(r, "check normal", nil, testreport.Set{}); !strings.Contains(got, `| a\|b | passed | - |  |`) {
		t.Errorf("pipe not escaped:\n%s", got)
	}
	if got := Markdown(mustParse(t, empty), "check normal", nil, testreport.Set{}); !strings.Contains(got, "no task ran") || strings.Contains(got, "| Suite") {
		t.Errorf("empty report:\n%s", got)
	}
}

func TestAnnotations(t *testing.T) {
	got := Annotations(mustParse(t, redReport), "check full", testreport.Set{})
	if len(got) != 1 || got[0] != "::error title=check full::b failed (exit 3, 4.0s)" {
		t.Errorf("got %q", got)
	}
	if got := Annotations(mustParse(t, greenReport), "check full", testreport.Set{}); len(got) != 0 {
		t.Errorf("annotated a green pass: %q", got)
	}
	if got := Annotations(mustParse(t, cancelled), "check full", testreport.Set{}); len(got) != 0 {
		t.Errorf("annotated a task that did not fail: %q", got)
	}
}

func TestAnnotationsWithoutExitCodeAndEscaping(t *testing.T) {
	r := Report{Tasks: []Task{{Name: "x\ny", Status: "failed"}}}
	got := Annotations(r, "check a:b,c", testreport.Set{})
	if len(got) != 1 || got[0] != "::error title=check a%3Ab%2Cc::x%0Ay failed (-)" {
		t.Errorf("got %q", got)
	}
}

func TestJUnit(t *testing.T) {
	r := Report{Status: "failed", DurationMS: 5000, Tasks: []Task{
		{Name: "lint & <fmt>", Status: "passed", ExitCode: new(0), DurationMS: new(int64(400))},
		{Name: "b", Status: "failed", ExitCode: new(3), DurationMS: new(int64(4000))},
		{Name: "c", Status: "failed"},
		{Name: "d", Status: "not_run"},
		{Name: "e", Status: "cancelled"},
		{Name: "f", Status: "skipped"},
		{Name: "g", Status: "cached", DurationMS: new(int64(0))},
		{Name: "h", Status: "exotic"},
		{Name: "i", Status: "passed"},
	}}
	got := JUnit(r, `check full "x"`)
	for _, want := range []string{
		`<?xml version="1.0" encoding="UTF-8"?>`,
		`<testsuite name="check full &#34;x&#34;" tests="9" failures="2" skipped="4" time="5.000">`,
		`<testcase name="lint &amp; &lt;fmt&gt;" time="0.400"></testcase>`,
		`<testcase name="b" time="4.000"><failure message="exit 3"></failure></testcase>`,
		`<testcase name="c" time="0.000"><failure message="failed"></failure></testcase>`,
		`<testcase name="d" time="0.000"><skipped message="not_run"></skipped></testcase>`,
		`<skipped message="cancelled">`, `<skipped message="skipped">`, `<skipped message="exotic">`,
		`<testcase name="g" time="0.000"></testcase>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if err := xml.Unmarshal([]byte(got), new(any)); err != nil {
		t.Errorf("not well-formed: %v", err)
	}
}

func TestJUnitOfAnEmptyReport(t *testing.T) {
	got := JUnit(mustParse(t, empty), "check normal")
	if !strings.Contains(got, `<testsuite name="check normal" tests="0" failures="0" skipped="0" time="0.057">`) {
		t.Errorf("got\n%s", got)
	}
}

// detail is a set with two files: test:go reports a failed test of many lines and a passed one, and a skipped one;
// lint reports only passed tests; a file belongs to no task.
func detail() testreport.Set {
	long := "line one\nline two\nline three\nline four\nline five"
	return testreport.Set{
		Enabled: true,
		ByTask: map[string][]testreport.Case{
			"b": {
				{Class: "pkg", Name: "TestBad", Status: testreport.Failed, DurationMS: 12, Detail: long, File: "bad_test.go", Line: 12},
				{Class: "pkg", Name: "TestOk", Status: testreport.Passed},
				{Class: "pkg", Name: "TestLater", Status: testreport.Skipped},
			},
			"a": {{Name: "t1", Status: testreport.Passed}, {Name: "t2", Status: testreport.Passed}},
		},
		Other:    []testreport.Case{{Name: "stray", Status: testreport.Failed, Detail: "oops"}},
		Warnings: []string{"bad.xml: not a JUnit report: EOF"},
	}
}

func TestTableShowsTheFailedTestsUnderTheirSuite(t *testing.T) {
	got := Table(mustParse(t, redReport), "check full", []string{"a", "b"}, detail())
	want := []string{
		"b  ", "failed", "exit 3, 3 tests, 1 failed, 1 skipped",
		"  FAIL pkg › TestBad (12ms)", "      line one", "      line two", "      line three",
		"2 tests", "other reports: 1 test, 1 failed", "  FAIL stray", "warning: bad.xml: not a JUnit report: EOF",
	}
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("missing %q in\n%s", w, got)
		}
	}
	if strings.Contains(got, "line four") {
		t.Errorf("the message is not capped:\n%s", got)
	}
	lines := strings.Split(got, "\n")
	if !strings.HasPrefix(lines[1], "b") || !strings.HasPrefix(lines[2], "  FAIL pkg") {
		t.Errorf("the failed test is not under its suite:\n%s", got)
	}
}

func TestTableCapsTheFailedTestsOfASuite(t *testing.T) {
	var cases []testreport.Case
	for i := range 13 {
		cases = append(cases, testreport.Case{Name: fmt.Sprintf("T%d", i), Status: testreport.Failed})
	}
	set := testreport.Set{Enabled: true, ByTask: map[string][]testreport.Case{"b": cases}}
	got := Table(mustParse(t, redReport), "check full", nil, set)
	if strings.Count(got, "  FAIL ") != 10 || !strings.Contains(got, "  … and 3 more") {
		t.Errorf("cap:\n%s", got)
	}
}

func TestTableSaysWhenAFailedSuiteHasNoTestReport(t *testing.T) {
	set := testreport.Set{Enabled: true, ByTask: map[string][]testreport.Case{"a": {{Name: "t", Status: testreport.Passed}}}}
	got := Table(mustParse(t, redReport), "check full", nil, set)
	if !strings.Contains(got, "  no test report: see the log") || strings.Count(got, "no test report") != 1 {
		t.Errorf("got\n%s", got)
	}
	set.ByTask["b"] = []testreport.Case{{Name: "t", Status: testreport.Passed}}
	if got := Table(mustParse(t, redReport), "check full", nil, set); !strings.Contains(got, "  no failed test in the report: see the log") {
		t.Errorf("a failed suite whose report has no failure:\n%s", got)
	}
}

func TestTableStaysAtTheSuiteLevelWithoutReportFiles(t *testing.T) {
	got := Table(mustParse(t, redReport), "check full", nil, testreport.Set{ByTask: map[string][]testreport.Case{}})
	if strings.Contains(got, "no test report") || strings.Contains(got, "tests") {
		t.Errorf("got\n%s", got)
	}
}

func TestMarkdownListsTheFailedTestsInDetails(t *testing.T) {
	got := Markdown(mustParse(t, redReport), "check full", nil, detail())
	for _, w := range []string{
		"#### Failed tests of b\n", "<details><summary>pkg › TestBad (12ms)</summary>\n", "line five", "</details>",
		"#### Failed tests of other reports\n", "> Warning: bad.xml: not a JUnit report: EOF",
	} {
		if !strings.Contains(got, w) {
			t.Errorf("missing %q in\n%s", w, got)
		}
	}
	set := testreport.Set{Enabled: true, ByTask: map[string][]testreport.Case{"b": {{Name: "x<y>&\"", Status: testreport.Failed, Detail: "```\nz"}}}}
	got = Markdown(mustParse(t, redReport), "check full", nil, set)
	if !strings.Contains(got, "x&lt;y&gt;&amp;&#34;") || strings.Contains(got, "```\nz") {
		t.Errorf("escaping:\n%s", got)
	}
	set = testreport.Set{Enabled: true, ByTask: map[string][]testreport.Case{"a": {{Name: "t", Status: testreport.Passed}}}}
	if got = Markdown(mustParse(t, redReport), "check full", nil, set); !strings.Contains(got, "No test report for b: see the log.") {
		t.Errorf("missing report line:\n%s", got)
	}
}

func TestAnnotationsNameTheFailedTestsWithFileAndLine(t *testing.T) {
	got := Annotations(mustParse(t, redReport), "check full", detail())
	want := []string{
		"::error title=check full::b failed (exit 3, 4.0s)",
		"::error file=bad_test.go,line=12,title=check full::b › pkg › TestBad failed: line one",
		"::error title=check full::other › stray failed: oops",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s", strings.Join(got, "\n"))
	}
}

func TestParseNamesTheTaskThatHasNoName(t *testing.T) {
	_, err := Parse(`{"version":1,"status":"passed","tasks":[{"name":"a","status":"passed"},{"status":"passed"}]}`)
	if err == nil || !strings.Contains(err.Error(), "task 2 of the report") {
		t.Errorf("got %v", err)
	}
}

func TestTableColumnsAreSeparatedByTwoSpaces(t *testing.T) {
	r := Report{Status: "passed", DurationMS: 5, Tasks: []Task{{Name: "a", Status: "passed", DurationMS: new(int64(400))}, {Name: "bb", Status: "passed", DurationMS: new(int64(400))}}}
	want := "SUITE  RESULT  TIME\na      passed  0.4s\nbb     passed  0.4s\ncheck full total: 2 passed (2 tasks) in 5ms, passed\n"
	if got := Table(r, "check full", nil, testreport.Set{}); got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
}

func TestAnnotationOfATestWithAFileButNoLine(t *testing.T) {
	set := testreport.Set{Enabled: true, ByTask: map[string][]testreport.Case{"b": {{Name: "T", Status: testreport.Failed, File: "x_test.go"}}}}
	got := Annotations(mustParse(t, redReport), "check full", set)
	if len(got) != 2 || got[1] != "::error file=x_test.go,title=check full::b › T failed" {
		t.Errorf("got %q", got)
	}
}

func TestCountsNameOnlyWhatHappened(t *testing.T) {
	set := testreport.Set{Enabled: true, ByTask: map[string][]testreport.Case{"a": {{Name: "x", Status: testreport.Passed}, {Name: "y", Status: testreport.Passed}}}}
	got := Table(mustParse(t, redReport), "check full", nil, set)
	if !strings.Contains(got, "2 tests\n") || strings.Contains(got, "0 failed") || strings.Contains(got, "0 skipped") {
		t.Errorf("got\n%s", got)
	}
}

func TestOtherReportsWithoutFailureListNoTest(t *testing.T) {
	set := testreport.Set{Enabled: true, Other: []testreport.Case{{Name: "x", Status: testreport.Passed}}}
	got := Table(mustParse(t, greenReport), "check full", nil, set)
	if !strings.Contains(got, "other reports: 1 test\n") || strings.Contains(got, "no failed test") {
		t.Errorf("got\n%s", got)
	}
}

func TestMarkdownWithoutATailHasNoOutputBlock(t *testing.T) {
	if got := Markdown(mustParse(t, redReport), "check full", nil, testreport.Set{}); strings.Contains(got, "<details>") {
		t.Errorf("got\n%s", got)
	}
}

func TestMarkdownCapsTheFailedTestsOfASuite(t *testing.T) {
	var cases []testreport.Case
	for i := range 25 {
		cases = append(cases, testreport.Case{Name: fmt.Sprintf("T%d", i), Status: testreport.Failed})
	}
	got := Markdown(mustParse(t, redReport), "check full", nil, testreport.Set{Enabled: true, ByTask: map[string][]testreport.Case{"b": cases}})
	if strings.Count(got, "<details>") != 20 || !strings.Contains(got, "… and 5 more") {
		t.Errorf("cap: %d details\n%s", strings.Count(got, "<details>"), got)
	}
}

func TestAnnotationsOfExactlyTheCapWarnAboutNothing(t *testing.T) {
	var cases []testreport.Case
	for i := range maxAnnotatedTests - 1 {
		cases = append(cases, testreport.Case{Name: fmt.Sprintf("T%d", i), Status: testreport.Failed})
	}
	got := Annotations(mustParse(t, redReport), "check full", testreport.Set{Enabled: true, ByTask: map[string][]testreport.Case{"b": cases}})
	if len(got) != maxAnnotatedTests || strings.Contains(strings.Join(got, "\n"), "::warning") {
		t.Errorf("got %d lines:\n%s", len(got), strings.Join(got, "\n"))
	}
}

func TestAnnotationsShareOneBudgetOfTenSuitesFirst(t *testing.T) {
	var tasks []Task
	byTask := map[string][]testreport.Case{}
	for _, name := range []string{"s1", "s2", "s3"} {
		code := 1
		tasks = append(tasks, Task{Name: name, Status: Failed, ExitCode: &code})
		for i := range 4 {
			byTask[name] = append(byTask[name], testreport.Case{Name: fmt.Sprintf("%s-T%d", name, i), Status: testreport.Failed})
		}
	}
	got := Annotations(Report{Tasks: tasks}, "check full", testreport.Set{Enabled: true, ByTask: byTask})
	if len(got) != 10+1 {
		t.Fatalf("got %d lines:\n%s", len(got), strings.Join(got, "\n"))
	}
	for i, name := range []string{"s1", "s2", "s3"} {
		if !strings.HasPrefix(got[i], "::error title=check full::"+name+" failed") {
			t.Errorf("line %d is not the suite %s: %s", i, name, got[i])
		}
	}
	if !strings.Contains(got[3], "s1 › s1-T0 failed") || !strings.Contains(got[9], "s2 › s2-T2 failed") {
		t.Errorf("the tests do not fill what the suites left:\n%s", strings.Join(got, "\n"))
	}
	if want := "::warning title=check full::5 more failures are not annotated"; got[10] != want {
		t.Errorf("got %q, want %q (3 suites + 12 tests, 10 shown)", got[10], want)
	}
}

func TestAnnotationsStopAtTenSuites(t *testing.T) {
	var tasks []Task
	for i := range 12 {
		tasks = append(tasks, Task{Name: fmt.Sprintf("s%d", i), Status: Failed})
	}
	got := Annotations(Report{Tasks: tasks}, "check full", testreport.Set{})
	if len(got) != 11 || got[10] != "::warning title=check full::2 more failures are not annotated" {
		t.Errorf("got %d lines, last %q", len(got), got[len(got)-1])
	}
}

// [RES-029]
func TestNoQuotedLineIsLongerThanTheCap(t *testing.T) {
	huge := strings.Repeat("z", 4_000_000)
	set := testreport.Set{Enabled: true, ByTask: map[string][]testreport.Case{"b": {{Class: huge, Name: huge, Status: testreport.Failed, Detail: huge}}}}
	r := mustParse(t, redReport)
	for name, out := range map[string]string{
		"table": Table(r, "check full", nil, set), "markdown": Markdown(r, "check full", nil, set),
		"annotations": strings.Join(Annotations(r, "check full", set), "\n"), "junit": JUnit(r.WithTails("[b] $ x\n"+huge+"\n", 5), "check full"),
	} {
		if len(out) > 20_000 {
			t.Errorf("%s: %d bytes from a 4 MB line", name, len(out))
		}
	}
}

func TestMarkdownIsCappedAndSaysSo(t *testing.T) {
	var tasks []Task
	line := strings.Repeat("x", 250)
	for i := range 4000 {
		code := 1
		tasks = append(tasks, Task{Name: fmt.Sprintf("suite-%d", i), Status: Failed, ExitCode: &code, Tail: []string{line, line, line, line}})
	}
	got := Markdown(Report{Status: "failed", Tasks: tasks}, "check full", nil, testreport.Set{})
	if len(got) > maxMarkdown {
		t.Errorf("markdown is %d bytes, cap %d", len(got), maxMarkdown)
	}
	if !strings.Contains(got, "> Output truncated: GitHub limits a job summary to 1 MiB.") || !strings.HasSuffix(got, "\n") || strings.Count(got, "<details>") != strings.Count(got, "</details>") {
		t.Errorf("no note, or a block cut in two: ...%s", got[len(got)-300:])
	}
	if !strings.Contains(got, "**Total**:") {
		t.Error("the total line was lost")
	}
}

func TestMarkdownEscapesWarnings(t *testing.T) {
	set := testreport.Set{Enabled: true, Warnings: []string{"a<b>.xml: not a JUnit report: XML syntax error: <script>"}}
	got := Markdown(mustParse(t, greenReport), "check full", nil, set)
	if strings.Contains(got, "<script>") || !strings.Contains(got, "&lt;script&gt;") {
		t.Errorf("got\n%s", got)
	}
}

func TestMarkdownKeepsABlockThatFitsExactly(t *testing.T) {
	code := 1
	r := Report{Status: "failed", Tasks: []Task{{Name: "b", Status: Failed, ExitCode: &code, Tail: []string{"boom"}}}}
	full := markdown(r, "check full", nil, testreport.Set{}, 1<<20)
	if strings.Contains(full, "truncated") {
		t.Fatal("the fixture is already truncated")
	}
	if got := markdown(r, "check full", nil, testreport.Set{}, len(full)+len(truncatedNote)); got != full {
		t.Errorf("a block that fits exactly was dropped:\n%s", got)
	}
	if got := markdown(r, "check full", nil, testreport.Set{}, len(full)+len(truncatedNote)-1); !strings.Contains(got, "Output truncated") || strings.Contains(got, "boom") {
		t.Errorf("a block that does not fit was kept:\n%s", got)
	}
}

// [RES-031]
func TestMarkdownCountsTheTestsOfASuiteAndLeavesTheOthersEmpty(t *testing.T) {
	set := testreport.Set{Enabled: true, ByTask: map[string][]testreport.Case{
		"b": {{Name: "t1", Status: testreport.Passed}, {Name: "t2", Status: testreport.Failed}, {Name: "t3", Status: testreport.Skipped}},
		"a": {{Name: "t", Status: testreport.Passed}},
	}}
	got := Markdown(mustParse(t, redReport), "check full", []string{"a", "b"}, set)
	for _, w := range []string{"| b | failed | 4.0s | 3 tests, 1 failed, 1 skipped |\n", "| a | passed | 0.4s | 1 test |\n", "| up (dependency) | passed | 10ms |  |\n"} {
		if !strings.Contains(got, w) {
			t.Errorf("missing %q in\n%s", w, got)
		}
	}
}
