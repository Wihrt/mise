package gate

import (
	"bytes"
	"strings"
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

const junitSkipped = `<testsuite><testcase name="T1"/><testcase name="T2"><skipped/></testcase></testsuite>`

func fullOptions() TestsOptions {
	return TestsOptions{Report: "r.json", Reports: "d", Level: "full", CheckTasks: []string{"test:a"}}
}

func TestTestsFailsAFullPassWhoseSuiteSkippedATest(t *testing.T) {
	files := fakeFiles{"r.json": passedReport, "d/test-a.xml": junitSkipped}
	code, out := runTests(files, fullOptions())
	if code != 1 || out != "SKIPPED test:a T2\nFAIL\n" {
		t.Errorf("exit %d, output %q", code, out)
	}
}

func TestTestsLetsAnExceptionOfTheRepositoryCoverASkippedTest(t *testing.T) {
	stack := "[project]\nlayout = 1\n\n[exceptions.tests]\n\"test:a T2\" = \"no service\"\n"
	files := fakeFiles{"r.json": passedReport, "d/test-a.xml": junitSkipped, "repo/stack.toml": stack}
	o := fullOptions()
	o.Repo = "repo"
	code, out := runTests(files, o)
	if code != 0 || out != "PASS\n" {
		t.Errorf("exit %d, output %q", code, out)
	}
}

func TestTestsNamesAnExceptionThatCoveredNothingInFullOnly(t *testing.T) {
	stack := "[exceptions.tests]\n\"test:a T2\" = \"no service\"\n"
	files := fakeFiles{"r.json": passedReport, "d/test-a.xml": junitOne, "repo/stack.toml": stack}
	o := fullOptions()
	o.Repo = "repo"
	code, out := runTests(files, o)
	if code != 1 || out != "STALE EXCEPTION test:a T2\nFAIL\n" {
		t.Errorf("full: exit %d, output %q", code, out)
	}
	o.Level = "normal"
	code, out = runTests(files, o)
	if code != 0 || out != "PASS\n" {
		t.Errorf("normal: exit %d, output %q", code, out)
	}
}

func TestTestsDoesNotNameASkippedTestInANormalPass(t *testing.T) {
	files := fakeFiles{"r.json": passedReport, "d/test-a.xml": junitSkipped}
	o := fullOptions()
	o.Level = "normal"
	code, out := runTests(files, o)
	if code != 0 || out != "PASS\n" {
		t.Errorf("exit %d, output %q", code, out)
	}
}

func TestTestsAnswers2ForAStackTomlThatIsNotTOML(t *testing.T) {
	files := fakeFiles{"r.json": passedReport, "d/test-a.xml": junitOne, "repo/stack.toml": "[exceptions\n"}
	o := fullOptions()
	o.Repo = "repo"
	code, out := runTests(files, o)
	if code != 2 || !strings.HasPrefix(out, "ERROR: repo/stack.toml: ") || !strings.HasSuffix(out, "\nFAIL\n") {
		t.Errorf("exit %d, output %q", code, out)
	}
}
