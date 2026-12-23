package acceptance

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Slug check: RES-001 to RES-011. The fixture is the one of check_levels_test.go (suite-a, suite-b that depends on
// the start task up, FAIL=<suite> makes a suite fail); the built harness is put on the PATH of the pass so that
// `check` can call `harness check summary`.

// ciVars are the variables a CI sets that the summary reads; a run on a CI runner must not leak them into a fixture.
var ciVars = []string{"GITHUB_ACTIONS=", "GITHUB_STEP_SUMMARY=", "GITLAB_CI=", "CHECK_JUNIT=", "CHECK_REPORT_DIR=", "CHECK_QG="}

// summaryEnv puts the harness under test first on the PATH of the pass, and clears the CI variables the summary
// reads (the extra ones come last, so they win).
func summaryEnv(extra ...string) []string {
	env := append([]string{"PATH=" + filepath.Dir(harness) + string(os.PathListSeparator) + os.Getenv("PATH")}, ciVars...)
	return append(env, extra...)
}

// pathWithoutHarness is the PATH of the caller, where every folder that holds a harness binary is replaced, at the
// same place, by a temporary folder of symlinks to its other entries: only harness is hidden, not the tools (mise)
// that live beside it.
func pathWithoutHarness(t *testing.T) string {
	t.Helper()
	var dirs []string
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if _, err := os.Stat(filepath.Join(dir, "qg")); err != nil { //nolint:gosec // G703: a folder of the PATH of the test run, only probed
			dirs = append(dirs, dir)
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		shadow := t.TempDir()
		for _, e := range entries {
			if e.Name() == "qg" {
				continue
			}
			if err := os.Symlink(filepath.Join(dir, e.Name()), filepath.Join(shadow, e.Name())); err != nil {
				t.Fatal(err)
			}
		}
		dirs = append(dirs, shadow)
	}
	return strings.Join(dirs, string(os.PathListSeparator))
}

// split runs `mise run check <args>` like levels.check but keeps the two streams apart.
func (l *levels) split(base string, extra []string, args ...string) (code int, out, errOut string) {
	l.t.Helper()
	l.reset()
	env := append(checkEnv(base, l.journal), extra...)
	return runBoth(l.t, l.dir, env, "mise", miseRun(args)...)
}

// line is the first line of out that starts with name once its leading spaces are cut.
func line(out, name string) string {
	for _, l := range lines(out) {
		if strings.HasPrefix(l, name+" ") {
			return l
		}
	}
	return ""
}

// [RES-001]
func TestRES001_AFailedSuiteIsNamedAndThePassKeepsItsExitCode(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()

	code, out, errOut := l.split("HEAD", summaryEnv("FAIL=suite-a"), qualityGate)
	if code == 0 {
		t.Errorf("quality-gate succeeded although suite-a failed:\n%s%s", out, errOut)
	}
	a, b := line(out, "suite-a"), line(out, "suite-b")
	if !regexp.MustCompile(`^suite-a\s+failed\s+\S+\s+exit 1$`).MatchString(a) {
		t.Errorf("suite-a line %q, in:\n%s", a, out)
	}
	if !regexp.MustCompile(`^suite-b\s+passed\s+\S+$`).MatchString(b) {
		t.Errorf("suite-b line %q, in:\n%s", b, out)
	}
	if strings.Index(out, a) > strings.Index(out, b) {
		t.Errorf("the failure does not come first:\n%s", out)
	}
	if !strings.Contains(out, "total: 1 failed, 3 passed (4 tasks)") && !strings.Contains(out, "total: 1 failed, 2 passed") {
		t.Errorf("no total line:\n%s", out)
	}

	// Paired positive: the same pass without a failure sums up as passed and exits 0.
	code, out, errOut = l.split("HEAD", summaryEnv(), qualityGate)
	if code != 0 || !regexp.MustCompile(`(?m)^suite-a\s+passed`).MatchString(out) {
		t.Errorf("green quality-gate: exit %d\n%s%s", code, out, errOut)
	}
}

// [RES-002]
func TestRES002_AGreenPassListsOnlyTheSuitesItPlayed(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()
	l.change(files{"a/x.txt": "a2\n"})

	code, out, errOut := l.split(l.base, summaryEnv(), "normal")
	if code != 0 {
		t.Fatalf("check normal exit %d:\n%s%s", code, out, errOut)
	}
	if !regexp.MustCompile(`(?m)^suite-a\s+passed`).MatchString(out) {
		t.Errorf("suite-a is not listed as passed:\n%s", out)
	}
	if strings.Contains(out, "suite-b") {
		t.Errorf("the suite the diff did not select is listed:\n%s", out)
	}
	if !strings.Contains(out, "total: 1 passed (1 tasks)") || !strings.HasSuffix(strings.TrimSpace(out), "passed") {
		t.Errorf("the total line does not say the pass succeeded:\n%s", out)
	}
}

// [RES-003]
func TestRES003_APassThatSelectsNothingSaysSo(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()
	l.change(files{"other/z.txt": "z2\n"})

	code, out, errOut := l.split(l.base, summaryEnv(), "normal")
	if code != 0 {
		t.Fatalf("check normal exit %d:\n%s%s", code, out, errOut)
	}
	if !strings.Contains(out, "check normal: no task ran, passed") || strings.Contains(out, "suite-") {
		t.Errorf("summary of an empty pass:\n%s", out)
	}
}

// [RES-004]
func TestRES004_ADependencyIsMarked(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()

	code, out, errOut := l.split("HEAD", summaryEnv(), qualityGate)
	if code != 0 {
		t.Fatalf("quality-gate exit %d:\n%s%s", code, out, errOut)
	}
	if up := line(out, "up"); !strings.Contains(up, "(dependency)") {
		t.Errorf("the start task is not marked: %q in\n%s", up, out)
	}
	for _, suite := range []string{"suite-a", "suite-b"} {
		if strings.Contains(line(out, suite), "dependency") {
			t.Errorf("%s is marked as a dependency:\n%s", suite, out)
		}
	}
}

// [RES-005]
func TestRES005_TheStepSummaryReceivesAMarkdownTable(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()
	step := filepath.Join(l.parent, "step.md")
	write(t, step, "earlier step\n")

	code, out, errOut := l.split("HEAD", summaryEnv("FAIL=suite-a", "GITHUB_STEP_SUMMARY="+step), qualityGate)
	if code == 0 {
		t.Errorf("quality-gate succeeded although suite-a failed:\n%s%s", out, errOut)
	}
	md := read(t, step)
	for _, want := range []string{"earlier step\n", "### quality-gate\n", "| Suite | Result | Duration | Tests |\n|---|---|---|---|\n"} {
		if !strings.Contains(md, want) {
			t.Errorf("the step summary lacks %q:\n%s", want, md)
		}
	}
	if !regexp.MustCompile(`(?m)^\| suite-a \| failed \| \S+ \|\s*\|$`).MatchString(md) || !regexp.MustCompile(`(?m)^\| suite-b \| passed \| \S+ \|\s*\|$`).MatchString(md) {
		t.Errorf("one line per suite is missing:\n%s", md)
	}

	// Paired negative: without the variable nothing is written.
	if err := os.Remove(step); err != nil {
		t.Fatal(err)
	}
	l.split("HEAD", summaryEnv("FAIL=suite-a"), qualityGate)
	if exists(step) {
		t.Error("a step summary was written without GITHUB_STEP_SUMMARY")
	}
}

// [RES-006]
func TestRES006_TheErrorAnnotationAppearsOnlyUnderGitHubActions(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()

	_, out, _ := l.split("HEAD", summaryEnv("FAIL=suite-a", "GITHUB_ACTIONS=true"), qualityGate)
	annotations := regexp.MustCompile(`(?m)^::error title=quality-gate::suite-a failed \(exit 1, \S+\)$`).FindAllString(out, -1)
	if len(annotations) != 1 || strings.Count(out, "::error") != 1 {
		t.Errorf("want one annotation for suite-a, got %q in\n%s", annotations, out)
	}

	_, out, _ = l.split("HEAD", summaryEnv("FAIL=suite-a", "GITHUB_ACTIONS=false"), qualityGate)
	if strings.Contains(out, "::error") {
		t.Errorf("annotation outside GitHub Actions:\n%s", out)
	}
}

// [RES-007]
func TestRES007_WithoutHarnessThePassFailsAtTheCriteriaCheck(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()
	noHarness := []string{"PATH=" + pathWithoutHarness(t)}

	code, out, errOut := l.split("HEAD", noHarness, qualityGate)
	if code == 0 || !strings.Contains(out+errOut, "qg") {
		t.Errorf("quality-gate without harness: exit %d\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
	}

	l.change(files{"a/x.txt": "a2\n"})
	code, out, errOut = l.split(l.base, noHarness, "normal")
	if code == 0 || !strings.Contains(out+errOut, "qg") {
		t.Errorf("normal without harness: exit %d\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
	}
}

// [RES-008]
func TestRES008_TheTemporaryReportIsRemoved(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()
	tmp := filepath.Join(l.parent, "tmp")
	mkdir(t, tmp)

	for _, run := range []struct {
		extra []string
		level string
	}{{[]string{"FAIL=suite-a"}, qualityGate}, {nil, "normal"}} {
		l.change(files{"a/x.txt": "a" + run.level + "\n"})
		l.split("HEAD~1", summaryEnv(append(run.extra, "TMPDIR="+tmp)...), run.level)
		if left, _ := os.ReadDir(tmp); len(left) != 0 {
			t.Errorf("check %s left %d file(s) in TMPDIR", run.level, len(left))
		}
	}
}

// [RES-009]
func TestRES009_LiteAndPlanProduceNoSummary(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()
	step := filepath.Join(l.parent, "step.md")
	l.change(files{"a/x.txt": "a2\n"})

	for _, args := range [][]string{{"lite"}, {"normal", "--plan"}} {
		_, out, errOut := l.split(l.base, summaryEnv("GITHUB_STEP_SUMMARY="+step, "GITHUB_ACTIONS=true"), args...)
		if strings.Contains(out, "SUITE") || strings.Contains(out, "total:") || strings.Contains(errOut, "no summary") {
			t.Errorf("check %v printed a summary:\n%s%s", args, out, errOut)
		}
	}
	if exists(step) {
		t.Error("lite or --plan wrote the step summary")
	}
}

// summarize runs `harness check summary` on a report file with the content.
func summarize(t *testing.T, content string, env ...string) (code int, out, errOut string) {
	t.Helper()
	return summarizeWith(t, content, nil, env...)
}

// summarizeWith is summarize with more arguments for `harness check summary`.
func summarizeWith(t *testing.T, content string, more []string, env ...string) (code int, out, errOut string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "report.json")
	write(t, path, content)
	env = append(append([]string{"CHECK_TASKS="}, ciVars...), env...)
	args := append([]string{"check", "summary", "--report", path, "--level", "full"}, more...)
	return runBoth(t, filepath.Dir(path), env, qg, args...)
}

// [RES-010]
func TestRES010_AnUnreadableReportFailsTheSummary(t *testing.T) {
	for name, content := range map[string]string{"not json": "{nope", "no tasks": `{"version":1,"status":"passed"}`, "empty": ""} {
		code, out, errOut := summarize(t, content)
		if code == 0 || out != "" || !strings.Contains(errOut, "report.json") {
			t.Errorf("%s: exit %d\nstdout %q\nstderr %q", name, code, out, errOut)
		}
	}
	code, out, errOut := runBoth(t, t.TempDir(), nil, qg, "check", "summary", "--report", "absent.json", "--level", "full")
	if code == 0 || out != "" || !strings.Contains(errOut, "absent.json") {
		t.Errorf("absent: exit %d\nstdout %q\nstderr %q", code, out, errOut)
	}
}

// [RES-011]
func TestRES011_DurationsAreReadableFailuresComeFirstUnknownStatusesStay(t *testing.T) {
	report := `{"version":1,"status":"failed","duration_ms":210000,"tasks":[
{"name":"t1","status":"passed","exit_code":0,"duration_ms":400},
{"name":"t2","status":"cancelled","exit_code":null,"duration_ms":194000},
{"name":"t3","status":"exotic","exit_code":null,"duration_ms":null},
{"name":"t4","status":"failed","exit_code":2,"duration_ms":4000}]}`
	code, out, errOut := summarize(t, report)
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	rows := lines(out)
	if len(rows) < 2 || !strings.HasPrefix(rows[1], "t4") {
		t.Errorf("the failure is not the first line:\n%s", out)
	}
	for name, want := range map[string]*regexp.Regexp{
		"t1": regexp.MustCompile(`^t1\s+passed\s+0\.4s$`),
		"t2": regexp.MustCompile(`^t2\s+cancelled\s+3m14s$`),
		"t3": regexp.MustCompile(`^t3\s+exotic\s+-$`),
		"t4": regexp.MustCompile(`^t4\s+failed\s+4\.0s\s+exit 2$`),
	} {
		if got := line(out, name); !want.MatchString(got) {
			t.Errorf("%s line %q does not match %s", name, got, want)
		}
	}
}

const junitReport = `{"version":1,"status":"failed","duration_ms":1,"tasks":[
{"name":"lint & <fmt>","status":"passed","exit_code":0,"duration_ms":400},
{"name":"t2","status":"failed","exit_code":2,"duration_ms":4000},
{"name":"t3","status":"not_run","exit_code":null,"duration_ms":null}]}`

// junitSuite is the part of a JUnit file the tests read.
type junitSuite struct {
	Name  string `xml:"name,attr"`
	Cases []struct {
		Name    string `xml:"name,attr"`
		Time    string `xml:"time,attr"`
		Failure *struct {
			Message string `xml:"message,attr"`
		} `xml:"failure"`
		Skipped *struct {
			Message string `xml:"message,attr"`
		} `xml:"skipped"`
	} `xml:"testcase"`
}

// readJUnit parses the file, which must be well-formed XML.
func readJUnit(t *testing.T, path string) junitSuite {
	t.Helper()
	var doc struct {
		Suites []junitSuite `xml:"testsuite"`
	}
	if err := xml.Unmarshal([]byte(read(t, path)), &doc); err != nil || len(doc.Suites) != 1 {
		t.Fatalf("%s is not a JUnit file of one suite: %v\n%s", path, err, read(t, path))
	}
	return doc.Suites[0]
}

// [RES-012]
func TestRES012_UnderGitLabCIAJUnitFileHasOneTestcasePerTask(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()

	code, out, errOut := l.split("HEAD", summaryEnv("FAIL=suite-a", "GITLAB_CI=true"), qualityGate)
	if code == 0 {
		t.Errorf("quality-gate succeeded although suite-a failed:\n%s%s", out, errOut)
	}
	if !strings.Contains(out, "SUITE") {
		t.Errorf("the text table is missing under GitLab CI:\n%s", out)
	}
	suite := readJUnit(t, filepath.Join(l.dir, ".tdd", "check-report", "check.xml"))
	if suite.Name != "quality-gate" || len(suite.Cases) != 3 {
		t.Fatalf("suite %q with %d testcases, want \"quality-gate\" with 3", suite.Name, len(suite.Cases))
	}
	for _, c := range suite.Cases {
		failed := c.Name == "suite-a"
		if (c.Failure != nil) != failed {
			t.Errorf("testcase %s: failure %v, want %v", c.Name, c.Failure != nil, failed)
		}
		if failed && c.Failure.Message != "exit 1" {
			t.Errorf("failure message %q, want \"exit 1\"", c.Failure.Message)
		}
	}
}

// [RES-013]
func TestRES013_NoJUnitFileOutsideGitLabCIUnlessAskedFor(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()
	def := filepath.Join(l.dir, ".tdd", "check-report", "check.xml")

	l.split("HEAD", summaryEnv("GITHUB_ACTIONS=true"), qualityGate)
	l.split("HEAD", summaryEnv(), qualityGate)
	if exists(def) {
		t.Error("a JUnit file was written without GITLAB_CI")
	}

	asked := filepath.Join(l.parent, "asked.xml")
	l.split("HEAD", summaryEnv("CHECK_JUNIT="+asked), qualityGate)
	if readJUnit(t, asked).Name != "quality-gate" {
		t.Error("CHECK_JUNIT was not honoured")
	}
	if exists(def) {
		t.Error("the default path was written although CHECK_JUNIT named another")
	}

	flagged := filepath.Join(t.TempDir(), "sub", "flag.xml")
	if code, _, errOut := summarizeWith(t, junitReport, []string{"--junit", flagged}); code != 0 {
		t.Fatalf("--junit: exit %d\n%s", code, errOut)
	}
	if readJUnit(t, flagged).Name != "check full" {
		t.Error("--junit was not honoured")
	}
}

// [RES-014]
func TestRES014_TheJUnitFileIsEscapedAndKeepsTheMiseStatus(t *testing.T) {
	path := filepath.Join(t.TempDir(), "j.xml")
	if code, _, errOut := summarizeWith(t, junitReport, []string{"--junit", path}); code != 0 {
		t.Fatalf("exit %d\n%s", code, errOut)
	}
	suite := readJUnit(t, path)
	if len(suite.Cases) != 3 || suite.Cases[0].Name != "lint & <fmt>" || suite.Cases[0].Time != "0.400" {
		t.Errorf("first testcase: %+v", suite.Cases)
	}
	if f := suite.Cases[1].Failure; f == nil || f.Message != "exit 2" {
		t.Errorf("failed testcase: %+v", suite.Cases[1])
	}
	if s := suite.Cases[2].Skipped; s == nil || s.Message != "not_run" {
		t.Errorf("not_run testcase: %+v", suite.Cases[2])
	}
}

// [RES-015]
func TestRES015_AJUnitFileLeftByAPreviousPassDoesNotDirtyTheTree(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()
	l.change(files{"a/x.txt": "a2\n"})

	for pass := 1; pass <= 2; pass++ {
		code, out, errOut := l.split(l.base, summaryEnv("GITLAB_CI=true"), "normal")
		if code != 0 {
			t.Fatalf("pass %d: exit %d\n%s%s", pass, code, out, errOut)
		}
	}
	if !exists(filepath.Join(l.dir, ".tdd", "check-report", "check.xml")) {
		t.Error("no JUnit file after the passes")
	}
}

const (
	failingJUnit = `<testsuites><testsuite name="s"><testcase classname="pkg" name="TestOk" time="0.001"/>` +
		`<testcase classname="pkg" name="TestBad" time="0.012" file="bad_test.go" line="12"><failure message="want 1, got 2">first line` + "\n" + `second line</failure></testcase></testsuite></testsuites>`
	passingJUnit = `<testsuite name="s"><testcase classname="pkg" name="TestFine" time="0.001"/></testsuite>`
)

// reportsDir is the report folder of the fixture, away from the repository.
func (l *levels) reportsDir() string { return filepath.Join(l.parent, "reports") }

// [RES-016]
func TestRES016_CheckGivesEachPassAFreshReportFolder(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()
	logged := filepath.Join(l.parent, "dir.txt")
	def := filepath.Join(l.dir, ".tdd", "check-report")
	mkdir(t, def)
	write(t, filepath.Join(def, "stale.xml"), "<testsuite/>")

	code, out, errOut := l.split("HEAD", summaryEnv("DIR_LOG_A="+logged), qualityGate)
	if code != 0 {
		t.Fatalf("quality-gate exit %d\n%s%s", code, out, errOut)
	}
	if got := strings.TrimSpace(read(t, logged)); got != def {
		t.Errorf("the suite saw CHECK_REPORT_DIR=%q, want %q", got, def)
	}
	if exists(filepath.Join(def, "stale.xml")) {
		t.Error("a report of a previous pass was kept")
	}
	if out := l.sh("git", "status", "--porcelain"); out != "" {
		t.Errorf("the report folder dirties the tree:\n%s", out)
	}

	custom := l.reportsDir()
	l.split("HEAD", summaryEnv("DIR_LOG_A="+logged, "CHECK_REPORT_DIR="+custom), qualityGate)
	if got := strings.TrimSpace(read(t, logged)); got != custom || !exists(custom) {
		t.Errorf("CHECK_REPORT_DIR was not honoured: %q", got)
	}

	l.reset()
	_ = os.Remove(logged)
	l.split("HEAD", summaryEnv("DIR_LOG_A="+logged), "lite")
	if exists(logged) {
		t.Error("check lite ran a suite")
	}
}

// [RES-031]
// [RES-017]
func TestRES017_TheFailedTestIsNamedUnderItsSuiteAndInTheGitHubSummary(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()
	step := filepath.Join(l.parent, "step.md")

	code, out, errOut := l.split("HEAD", summaryEnv("FAIL=suite-a", "JUNIT_A="+failingJUnit, "JUNIT_B="+passingJUnit,
		"GITHUB_ACTIONS=true", "GITHUB_STEP_SUMMARY="+step), qualityGate)
	if code == 0 {
		t.Errorf("quality-gate succeeded although suite-a failed:\n%s%s", out, errOut)
	}
	rows := lines(out)
	at := slices.IndexFunc(rows, func(r string) bool { return strings.HasPrefix(r, "suite-a ") })
	if at < 0 || at+2 >= len(rows) || !strings.HasPrefix(rows[at+1], "  FAIL pkg › TestBad (12ms)") || strings.TrimSpace(rows[at+2]) != "want 1, got 2" {
		t.Errorf("the failed test is not under suite-a:\n%s", out)
	}
	if !regexp.MustCompile(`(?m)^suite-b\s+passed\s+\S+\s+1 test$`).MatchString(out) || !regexp.MustCompile(`(?m)^suite-a\s+failed\s+\S+\s+exit 1, 2 tests, 1 failed$`).MatchString(out) {
		t.Errorf("the count notes are missing:\n%s", out)
	}
	md := read(t, step)
	if !regexp.MustCompile(`(?m)^\| suite-b \| passed \| \S+ \| 1 test \|$`).MatchString(md) || !regexp.MustCompile(`(?m)^\| suite-a \| failed \| \S+ \| 2 tests, 1 failed \|$`).MatchString(md) {
		t.Errorf("the Tests column is missing:\n%s", md)
	}
	for _, want := range []string{"#### Failed tests of suite-a", "<summary>pkg › TestBad (12ms)</summary>", "second line"} {
		if !strings.Contains(md, want) {
			t.Errorf("the step summary lacks %q:\n%s", want, md)
		}
	}
	if !strings.Contains(out, "::error file=bad_test.go,line=12,title=quality-gate::suite-a › pkg › TestBad failed: want 1, got 2\n") {
		t.Errorf("no annotation for the failed test:\n%s", out)
	}
}

// [RES-018]
func TestRES018_AFailedSuiteWithoutAReportFileSaysSo(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()

	code, out, _ := l.split("HEAD", summaryEnv("FAIL=suite-a", "JUNIT_B="+passingJUnit), qualityGate)
	rows := lines(out)
	at := slices.IndexFunc(rows, func(r string) bool { return strings.HasPrefix(r, "suite-a ") })
	if code == 0 || at < 0 || at+1 >= len(rows) || rows[at+1] != "  no test report: see the log" {
		t.Errorf("exit %d, no 'no test report' line under suite-a:\n%s", code, out)
	}
}

// [RES-019]
func TestRES019_AMalformedReportFileIsOneWarningAndTheOthersStay(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()

	code, out, _ := l.split("HEAD", summaryEnv("FAIL=suite-a", "JUNIT_A="+failingJUnit, "JUNIT_B=<truncated", "JUNIT_NAME_B=suite-b-broken"), qualityGate)
	if code == 0 || strings.Count(out, "warning: suite-b-broken.xml: ") != 1 || !strings.Contains(out, "  FAIL pkg › TestBad") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

// [RES-020]
func TestRES020_NoReportFilesLeavesTheSuiteLevelAlone(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()

	code, out, _ := l.split("HEAD", summaryEnv("FAIL=suite-a"), qualityGate)
	// The summary of the suites only: around it, the gate prints the output of lint and the list of its controls.
	_, table, found := strings.Cut(out, "\nSUITE ")
	table, _, ended := strings.Cut(table, "\nqg run:\n")
	if code == 0 || !found || !ended || strings.Contains(table, "no test report") || strings.Contains(table, "tests") || strings.Contains(table, "warning") {
		t.Errorf("exit %d, test-level output without any report file:\n%s", code, out)
	}
}

// [RES-021]
func TestRES021_AFileIsAttributedByItsNameAndTheOthersAreListedApart(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()

	_, out, _ := l.split("HEAD", summaryEnv("FAIL=suite-a", "JUNIT_A="+failingJUnit, "JUNIT_NAME_A=suite-a-chromium", "JUNIT_B="+failingJUnit, "JUNIT_NAME_B=elsewhere"), qualityGate)
	rows := lines(out)
	at := slices.IndexFunc(rows, func(r string) bool { return strings.HasPrefix(r, "suite-a ") })
	if at < 0 || at+1 >= len(rows) || !strings.HasPrefix(rows[at+1], "  FAIL pkg › TestBad") {
		t.Errorf("suite-a-chromium.xml is not attributed to suite-a:\n%s", out)
	}
	if !regexp.MustCompile(`(?m)^other reports: 2 tests, 1 failed$`).MatchString(out) {
		t.Errorf("elsewhere.xml is not listed apart:\n%s", out)
	}
	if regexp.MustCompile(`(?m)^suite-b\s+passed\s+\S+\s+\d+ test`).MatchString(out) {
		t.Errorf("elsewhere.xml was counted for suite-b:\n%s", out)
	}
}

// [RES-022]
func TestRES022_TheSuiteJUnitSitsNextToTheSuitesOwnFiles(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()
	dir := l.reportsDir()

	l.split("HEAD", summaryEnv("FAIL=suite-a", "JUNIT_A="+failingJUnit, "GITLAB_CI=true", "CHECK_REPORT_DIR="+dir), qualityGate)
	if !exists(filepath.Join(dir, "suite-a.xml")) || readJUnit(t, filepath.Join(dir, "check.xml")).Name != "quality-gate" {
		t.Errorf("the folder holds %v", lines(l.sh("ls", dir)))
	}
	if exists(filepath.Join(l.dir, ".tdd", "check-junit.xml")) {
		t.Error("the default path of a folder-less summary was written")
	}
}

// bigOut is the output of a suite that cannot write JUnit: forty lines, the last one in colour.
func bigOut(prefix string) string {
	var b strings.Builder
	for i := 1; i <= 39; i++ {
		fmt.Fprintf(&b, "%s line %d\\n", prefix, i)
	}
	return b.String() + `\033[31m` + prefix + ` error TS2322: bad type\033[0m`
}

// [RES-023]
func TestRES023_AFailedSuiteWithoutReportShowsTheEndOfItsOwnOutput(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()
	step := filepath.Join(l.parent, "step.md")

	code, out, errOut := l.split("HEAD", summaryEnv("FAIL=suite-a", "OUT_A="+bigOut("alpha"), "ERR_A=alpha-stderr-end", "OUT_B="+bigOut("beta"),
		"GITHUB_STEP_SUMMARY="+step), qualityGate)
	if code == 0 {
		t.Errorf("quality-gate succeeded although suite-a failed:\n%s%s", out, errOut)
	}
	rows := lines(out)
	at := slices.IndexFunc(rows, func(r string) bool { return strings.HasPrefix(r, "suite-a ") })
	if at < 0 || at+31 >= len(rows) || rows[at+1] != "  last 30 lines of its output:" {
		t.Fatalf("no tail under suite-a:\n%s", out)
	}
	quoted := rows[at+2 : at+32]
	if quoted[29] != "    | alpha-stderr-end" || quoted[28] != "    | alpha error TS2322: bad type" || quoted[0] != "    | alpha line 12" {
		t.Errorf("the quoted lines are not the last 30 of suite-a (stderr last, colours stripped): first %q, last two %q", quoted[0], quoted[28:])
	}
	for _, line := range quoted {
		if strings.Contains(line, "beta") || strings.Contains(line, "\x1b") {
			t.Errorf("the tail holds another suite's output or an escape: %q", line)
		}
	}
	// The suites' output is still shown live, and the passed suite gets no tail.
	if !strings.Contains(out, "beta line 1\n") || regexp.MustCompile(`(?m)^suite-b .*\n  last`).MatchString(out) {
		t.Errorf("live output or passed-suite tail wrong:\n%s", out)
	}
	md := read(t, step)
	if !strings.Contains(md, "<details><summary>Output of suite-a (last 30 lines)</summary>") || !strings.Contains(md, "alpha-stderr-end") || strings.Contains(md, "beta line") {
		t.Errorf("step summary:\n%s", md)
	}
}

// [RES-024]
func TestRES024_TheTailIsNotShownWhenTheReportNamesTheFailedTests(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()

	_, out, _ := l.split("HEAD", summaryEnv("FAIL=suite-a", "OUT_A=raw-failure-line", "JUNIT_A="+failingJUnit), qualityGate)
	if !strings.Contains(out, "  FAIL pkg › TestBad") || strings.Contains(out, "of its output") {
		t.Errorf("tail doubled the test list:\n%s", out)
	}
	// A suite that failed with a JUnit file showing no failed test gets the tail.
	_, out, _ = l.split("HEAD", summaryEnv("FAIL=suite-a", "OUT_A=raw-failure-line", "JUNIT_A="+passingJUnit), qualityGate)
	if !strings.Contains(out, "  no failed test in the report: see the log\n  last 1 line of its output:\n    | raw-failure-line\n") {
		t.Errorf("no tail for a failed suite whose report shows no failure:\n%s", out)
	}
}

// [RES-025]
func TestRES025_TheSuiteJUnitCarriesTheTailAndThePassKeepsItsOutputAndStatus(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()
	dir := l.reportsDir()

	code, out, _ := l.split("HEAD", summaryEnv("FAIL=suite-a", "OUT_A=the failing line", "GITLAB_CI=true", "CHECK_REPORT_DIR="+dir), qualityGate)
	if code == 0 {
		t.Error("the status of the pass was lost")
	}
	if xml := read(t, filepath.Join(dir, "check.xml")); !strings.Contains(xml, `<failure message="exit 1">the failing line</failure>`) {
		t.Errorf("check.xml:\n%s", xml)
	}
	if log := read(t, filepath.Join(dir, "check.log")); !strings.Contains(log, "suite-a") || !strings.Contains(log, "the failing line") {
		t.Errorf("check.log:\n%s", log)
	}
	if !strings.Contains(out, "the failing line\n") {
		t.Errorf("the output of the suite is not shown live:\n%s", out)
	}

	code, out, _ = l.split("HEAD", summaryEnv(), qualityGate)
	if code != 0 || strings.Contains(out, "of its output") {
		t.Errorf("green pass: exit %d\n%s", code, out)
	}
}

// [RES-026]
func TestRES026_TheSummaryAttributesTheLogAndCapsTheTail(t *testing.T) {
	report := `{"version":1,"status":"failed","duration_ms":1,"tasks":[
{"name":"quiet","status":"failed","exit_code":1,"duration_ms":1},
{"name":"loud","status":"failed","exit_code":2,"duration_ms":1}]}`
	log := "[loud] $ /r/loud\nl1\n\x1b[31ml2\x1b[0m\n[up] $ /r/up\nDEP output\n[loud] $ /r/loud 2\nl3\n" + strings.Repeat("x", 400) + "\nl4\n" +
		"[quiet] $ /r/quiet\nFinished in 4ms\nERROR 2 task(s) failed:\n[loud] exited with status 2\n"
	logPath := filepath.Join(t.TempDir(), "check.log")
	write(t, logPath, log)

	code, out, errOut := summarizeWith(t, report, []string{"--log", logPath, "--tail", "3"})
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if !strings.Contains(out, "  last 3 lines of its output:\n    | l3\n    | "+strings.Repeat("x", 300)+"…\n    | l4\n") {
		t.Errorf("tail of loud:\n%s", out)
	}
	for _, bad := range []string{"DEP output", "exited with status", "\x1b"} {
		if strings.Contains(out, bad) {
			t.Errorf("the summary quotes %q:\n%s", bad, out)
		}
	}
	if strings.Count(out, "of its output") != 1 {
		t.Errorf("the silent suite has a tail:\n%s", out)
	}
}

// [RES-027]
func TestRES027_APassNeverDeletesWhatItDidNotWrite(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()
	logged := filepath.Join(l.parent, "dir.txt")

	foreign := filepath.Join(l.parent, "results")
	write(t, filepath.Join(foreign, "x.xml"), "<project/>")
	write(t, filepath.Join(foreign, "check.log"), "mine")
	untouched := func() {
		t.Helper()
		if read(t, filepath.Join(foreign, "x.xml")) != "<project/>" || read(t, filepath.Join(foreign, "check.log")) != "mine" {
			t.Error("a file the pass did not write was removed or replaced")
		}
	}

	// The gate cannot conclude without its report folder: it fails before any suite, and says why once.
	code, out, errOut := l.split("HEAD", summaryEnv("CHECK_REPORT_DIR="+foreign), qualityGate)
	if code == 0 || len(l.ran()) != 0 {
		t.Errorf("quality-gate with a folder it does not own: exit %d, journal %q\n%s%s", code, l.ran(), out, errOut)
	}
	if n := strings.Count(out+errOut, "no report folder"); n != 1 {
		t.Errorf("want one line about the folder, got %d:\n%s%s", n, out, errOut)
	}
	untouched()

	// `check normal` plays the suites without test reports.
	l.change(files{"a/x.txt": "a2\n"})
	code, out, errOut = l.split(l.base, summaryEnv("CHECK_REPORT_DIR="+foreign, "DIR_LOG_A="+logged, "FAIL=suite-a"), "normal")
	if code == 0 {
		t.Errorf("the pass lost its status:\n%s%s", out, errOut)
	}
	untouched()
	if got := strings.TrimSpace(read(t, logged)); got != "unset" {
		t.Errorf("the suites were given %q for a folder the pass does not own", got)
	}
	if n := strings.Count(errOut, "check: no test reports"); n != 1 {
		t.Errorf("want one line about the folder, got %d:\n%s", n, errOut)
	}
	if !strings.Contains(out, "SUITE") {
		t.Errorf("the suite-level summary is gone:\n%s", out)
	}

	// An empty folder is adopted, and then cleaned of what the pass wrote before.
	adopted := filepath.Join(l.parent, "adopted")
	mkdir(t, adopted)
	l.split("HEAD", summaryEnv("CHECK_REPORT_DIR="+adopted, "JUNIT_A="+passingJUnit), qualityGate)
	if !exists(filepath.Join(adopted, "suite-a.xml")) {
		t.Fatal("an empty folder was not used")
	}
	write(t, filepath.Join(adopted, "stale.xml"), "<testsuite/>")
	l.split("HEAD", summaryEnv("CHECK_REPORT_DIR="+adopted), qualityGate)
	if exists(filepath.Join(adopted, "stale.xml")) || exists(filepath.Join(adopted, "suite-a.xml")) {
		t.Error("the files of an earlier pass were kept")
	}
}

// [RES-028]
func TestRES028_ReportPlumbingNeverChangesTheStatusOfThePass(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()
	blocker := filepath.Join(l.parent, "a-file")
	write(t, blocker, "x")
	// A mktemp that fails, as on a full or read-only temporary folder (mise itself needs a working TMPDIR, so the
	// fault is put in front of check's call only).
	stubs := filepath.Join(l.parent, "stubs", "mise-tasks") // write makes files under mise-tasks executable
	write(t, filepath.Join(stubs, "mktemp"), "#!/bin/sh\nexit 1\n")
	failingMktemp := "PATH=" + stubs + string(os.PathListSeparator) + filepath.Dir(harness) + string(os.PathListSeparator) + os.Getenv("PATH")
	l.change(files{"a/x.txt": "a2\n", "b/y.txt": "b2\n"})
	for name, env := range map[string][]string{
		"folder under a file": {"CHECK_REPORT_DIR=" + filepath.Join(blocker, "sub")},
		"no temporary file":   {failingMktemp},
		"both":                {failingMktemp, "CHECK_REPORT_DIR=" + filepath.Join(blocker, "sub")},
	} {
		code, out, errOut := l.split(l.base, summaryEnv(append(env, "FAIL=suite-b")...), "normal")
		if code == 0 || !strings.Contains(errOut, "check: no ") || count(l.ran(), "suite-b") != 1 {
			t.Errorf("%s (suite failing): exit %d, journal %q\n%s%s", name, code, l.ran(), out, errOut)
		}
		code, out, errOut = l.split(l.base, summaryEnv(env...), "normal")
		if code != 0 || count(l.ran(), "suite-a") != 1 {
			t.Errorf("%s (suites passing): exit %d\n%s%s", name, code, out, errOut)
		}
	}

	// The verdict of a merge request is stricter: without its report folder it cannot conclude, and fails.
	code, out, errOut := l.split("HEAD", summaryEnv("CHECK_REPORT_DIR="+filepath.Join(blocker, "sub")), qualityGate)
	if code == 0 || !strings.Contains(out+errOut, "no report folder") {
		t.Errorf("quality-gate with a folder under a file: exit %d\n%s%s", code, out, errOut)
	}
}

// [RES-030]
func TestRES030_TheQgCommandIsCHECK_QGAndItsFailureFailsThePass(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()
	stubs := filepath.Join(l.parent, "stubs", "mise-tasks") // write makes files under mise-tasks executable
	broken := filepath.Join(stubs, "broken")
	write(t, filepath.Join(broken, "qg"), "#!/bin/sh\necho 'shim: no version is set' >&2\nexit 1\n")
	recorder := filepath.Join(stubs, "recorder", "qg")
	args := filepath.Join(l.parent, "args")
	write(t, recorder, "#!/bin/sh\necho \"$@\" >>"+args+"\n")
	onPath := "PATH=" + broken + string(os.PathListSeparator) + os.Getenv("PATH")

	// A harness on the PATH that fails (a mise shim with no version) fails the pass, even when the suites pass.
	code, _, errOut := l.split("HEAD", []string{onPath, "FAIL=suite-a"}, qualityGate)
	if code == 0 {
		t.Errorf("failing harness, suite failing: exit %d\n%s", code, errOut)
	}
	// The gate fails with it (exit 1), so the pass fails too.
	code, _, errOut = l.split("HEAD", []string{onPath}, qualityGate)
	if code == 0 {
		t.Errorf("failing harness, suites passing: exit %d\n%s", code, errOut)
	}

	// CHECK_QG wins over the PATH and receives the command of the gate.
	l.split("HEAD", []string{onPath, "CHECK_QG=" + recorder}, qualityGate)
	got, err := os.ReadFile(args) //nolint:gosec // G304: a file of the test's own temporary folder
	if err != nil || !strings.Contains(string(got), "run --base HEAD") {
		t.Errorf("CHECK_QG: args %q, err %v", got, err)
	}

	// A CHECK_QG that does not exist fails the pass, and the output names it.
	code, out, errOut := l.split("HEAD", []string{"CHECK_QG=" + filepath.Join(l.parent, "absent")}, qualityGate)
	if code == 0 || !strings.Contains(out+errOut, "absent") {
		t.Errorf("absent CHECK_QG: exit %d\n%s%s", code, out, errOut)
	}
}
