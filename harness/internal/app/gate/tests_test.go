package gate

import (
	"bytes"
	"testing"
)

const passedReport = `{"version":1,"status":"passed","tasks":[{"name":"test:a","status":"passed"},{"name":"lint","status":"passed"}]}` //nolint:gosec // G101: a report fixture, not a credential

const junitOne = `<testsuite><testcase name="T1"/></testsuite>`

func runTests(files fakeFiles, o TestsOptions) (int, string) {
	var out bytes.Buffer
	code := New(nil, files, nil, &out).Tests(o)
	return code, out.String()
}

func TestTestsPassesAFullPassWhoseSuiteWroteATest(t *testing.T) {
	files := fakeFiles{"r.json": passedReport, "d/test-a.xml": junitOne}
	code, out := runTests(files, TestsOptions{Report: "r.json", Reports: "d", Level: "full", CheckTasks: []string{"lint", "test:a"}})
	if code != 0 || out != "PASS\n" {
		t.Errorf("exit %d, output %q", code, out)
	}
}

func TestTestsWithoutAReportsFolderNamesEachSuiteThatWroteNothing(t *testing.T) {
	files := fakeFiles{"r.json": passedReport, "d/test-a.xml": junitOne}
	code, out := runTests(files, TestsOptions{Report: "r.json", Level: "full", CheckTasks: []string{"test:a"}})
	if code != 1 || out != "NO REPORT test:a\nFAIL\n" {
		t.Errorf("exit %d, output %q", code, out)
	}
}

func TestTestsFailsAFullPassWhoseSuiteDidNotRun(t *testing.T) {
	files := fakeFiles{"r.json": passedReport, "d/test-b.xml": junitOne}
	code, out := runTests(files, TestsOptions{Report: "r.json", Reports: "d", Level: "full", CheckTasks: []string{"test:b"}})
	if code != 1 || out != "NOT RUN test:b\nFAIL\n" {
		t.Errorf("exit %d, output %q", code, out)
	}
	code, out = runTests(files, TestsOptions{Report: "r.json", Reports: "d", Level: "normal", CheckTasks: []string{"test:b"}})
	if code != 0 || out != "PASS\n" {
		t.Errorf("normal: exit %d, output %q", code, out)
	}
}

func TestTestsAnswers2ForAReportItCannotRead(t *testing.T) {
	code, out := runTests(fakeFiles{}, TestsOptions{Report: "r.json", Level: "full"})
	if code != 2 || out != "ERROR: cannot read the report r.json: no such file\nFAIL\n" {
		t.Errorf("exit %d, output %q", code, out)
	}
	code, out = runTests(fakeFiles{"r.json": "{}"}, TestsOptions{Report: "r.json", Level: "full"})
	if code != 2 || out != "ERROR: r.json: not a mise report: no version\nFAIL\n" {
		t.Errorf("exit %d, output %q", code, out)
	}
}
