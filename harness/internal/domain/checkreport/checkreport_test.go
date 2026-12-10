package checkreport

import (
	"encoding/xml"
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
		got := Table(mustParse(t, tt.data), "full", tt.suites)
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
	got := strings.Split(Table(mustParse(t, redReport), "full", []string{"a", "b"}), "\n")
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
	if got := Table(mustParse(t, redReport), "full", nil); strings.Contains(got, "dependency") {
		t.Errorf("marked a dependency without CHECK_TASKS:\n%s", got)
	}
}

func TestMarkdown(t *testing.T) {
	got := Markdown(mustParse(t, redReport), "full", []string{"a", "b"})
	for _, w := range []string{"### check full\n", "| Suite | Résultat | Durée |\n|---|---|---|\n", "| b | failed | 4.0s |\n", "| a | passed | 0.4s |\n", "| up (dépendance) | passed | 10ms |\n", "**Total** : "} {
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
	if got := Markdown(r, "normal", nil); !strings.Contains(got, `| a\|b | passed | - |`) {
		t.Errorf("pipe not escaped:\n%s", got)
	}
	if got := Markdown(mustParse(t, empty), "normal", nil); !strings.Contains(got, "no task ran") || strings.Contains(got, "| Suite") {
		t.Errorf("empty report:\n%s", got)
	}
}

func TestAnnotations(t *testing.T) {
	got := Annotations(mustParse(t, redReport), "full")
	if len(got) != 1 || got[0] != "::error title=check full::b failed (exit 3, 4.0s)" {
		t.Errorf("got %q", got)
	}
	if got := Annotations(mustParse(t, greenReport), "full"); len(got) != 0 {
		t.Errorf("annotated a green pass: %q", got)
	}
	if got := Annotations(mustParse(t, cancelled), "full"); len(got) != 0 {
		t.Errorf("annotated a task that did not fail: %q", got)
	}
}

func TestAnnotationsWithoutExitCodeAndEscaping(t *testing.T) {
	r := Report{Tasks: []Task{{Name: "x\ny", Status: "failed"}}}
	got := Annotations(r, "a:b,c")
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
	}}
	got := JUnit(r, `full "x"`)
	for _, want := range []string{
		`<?xml version="1.0" encoding="UTF-8"?>`,
		`<testsuite name="check full &#34;x&#34;" tests="8" failures="2" skipped="4" time="5.000">`,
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
	got := JUnit(mustParse(t, empty), "normal")
	if !strings.Contains(got, `<testsuite name="check normal" tests="0" failures="0" skipped="0" time="0.057">`) {
		t.Errorf("got\n%s", got)
	}
}
