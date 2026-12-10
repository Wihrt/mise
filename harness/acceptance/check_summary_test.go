package acceptance

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Slug check: RES-001 to RES-011. The fixture is the one of check_levels_test.go (suite-a, suite-b that depends on
// the start task up, FAIL=<suite> makes a suite fail); the built harness is put on the PATH of the pass so that
// `check` can call `harness check summary`.

// summaryEnv puts the harness under test first on the PATH of the pass.
func summaryEnv(extra ...string) []string {
	return append([]string{"PATH=" + filepath.Dir(harness) + string(os.PathListSeparator) + os.Getenv("PATH")}, extra...)
}

// pathWithoutHarness is the PATH of the caller, without any folder that holds a harness binary.
func pathWithoutHarness(t *testing.T) string {
	t.Helper()
	var kept []string
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if _, err := os.Stat(filepath.Join(dir, "harness")); err != nil { //nolint:gosec // G703: a folder of the PATH of the test run, only probed
			kept = append(kept, dir)
		}
	}
	return strings.Join(kept, string(os.PathListSeparator))
}

// split runs `mise run check <args>` like levels.check but keeps the two streams apart.
func (l *levels) split(base string, extra []string, args ...string) (code int, out, errOut string) {
	l.t.Helper()
	l.reset()
	env := append([]string{"CHECK_BASE=" + base, "JOURNAL=" + l.journal}, extra...)
	return runBoth(l.t, l.dir, env, "mise", append([]string{"run", "check"}, args...)...)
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

func TestRES001_AFailedSuiteIsNamedAndThePassKeepsItsExitCode(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()

	code, out, errOut := l.split("HEAD", summaryEnv("FAIL=suite-a"), "full")
	if code == 0 {
		t.Errorf("check full succeeded although suite-a failed:\n%s%s", out, errOut)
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
	code, out, errOut = l.split("HEAD", summaryEnv(), "full")
	if code != 0 || !regexp.MustCompile(`(?m)^suite-a\s+passed`).MatchString(out) {
		t.Errorf("green full: exit %d\n%s%s", code, out, errOut)
	}
}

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

func TestRES004_ADependencyIsMarked(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()

	code, out, errOut := l.split("HEAD", summaryEnv(), "full")
	if code != 0 {
		t.Fatalf("check full exit %d:\n%s%s", code, out, errOut)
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

func TestRES005_TheStepSummaryReceivesAMarkdownTable(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()
	step := filepath.Join(l.parent, "step.md")
	write(t, step, "earlier step\n")

	code, out, errOut := l.split("HEAD", summaryEnv("FAIL=suite-a", "GITHUB_STEP_SUMMARY="+step), "full")
	if code == 0 {
		t.Errorf("check full succeeded although suite-a failed:\n%s%s", out, errOut)
	}
	md := read(t, step)
	for _, want := range []string{"earlier step\n", "### check full\n", "| Suite | Résultat | Durée |\n|---|---|---|\n"} {
		if !strings.Contains(md, want) {
			t.Errorf("the step summary lacks %q:\n%s", want, md)
		}
	}
	if !regexp.MustCompile(`(?m)^\| suite-a \| failed \| \S+ \|$`).MatchString(md) || !regexp.MustCompile(`(?m)^\| suite-b \| passed \| \S+ \|$`).MatchString(md) {
		t.Errorf("one line per suite is missing:\n%s", md)
	}

	// Paired negative: without the variable nothing is written.
	if err := os.Remove(step); err != nil {
		t.Fatal(err)
	}
	l.split("HEAD", summaryEnv("FAIL=suite-a"), "full")
	if exists(step) {
		t.Error("a step summary was written without GITHUB_STEP_SUMMARY")
	}
}

func TestRES006_TheErrorAnnotationAppearsOnlyUnderGitHubActions(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()

	_, out, _ := l.split("HEAD", summaryEnv("FAIL=suite-a", "GITHUB_ACTIONS=true"), "full")
	annotations := regexp.MustCompile(`(?m)^::error title=check full::suite-a failed \(exit 1, \S+\)$`).FindAllString(out, -1)
	if len(annotations) != 1 || strings.Count(out, "::error") != 1 {
		t.Errorf("want one annotation for suite-a, got %q in\n%s", annotations, out)
	}

	_, out, _ = l.split("HEAD", summaryEnv("FAIL=suite-a", "GITHUB_ACTIONS=false"), "full")
	if strings.Contains(out, "::error") {
		t.Errorf("annotation outside GitHub Actions:\n%s", out)
	}
}

func TestRES007_WithoutHarnessThePassKeepsItsExitCode(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()
	noHarness := []string{"PATH=" + pathWithoutHarness(t)}

	code, out, errOut := l.split("HEAD", append(noHarness, "FAIL=suite-a"), "full")
	if code == 0 || strings.Contains(out, "SUITE") || !strings.Contains(errOut, "check: no summary") {
		t.Errorf("full without harness: exit %d\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
	}
	if n := strings.Count(errOut, "no summary"); n != 1 {
		t.Errorf("want one line about the missing summary, got %d:\n%s", n, errOut)
	}

	l.change(files{"a/x.txt": "a2\n"})
	code, out, errOut = l.split(l.base, noHarness, "normal")
	if code != 0 || !strings.Contains(errOut, "check: no summary") {
		t.Errorf("normal without harness: exit %d\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
	}
}

func TestRES008_TheTemporaryReportIsRemoved(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()
	tmp := filepath.Join(l.parent, "tmp")
	mkdir(t, tmp)

	for _, run := range []struct {
		extra []string
		level string
	}{{[]string{"FAIL=suite-a"}, "full"}, {nil, "normal"}} {
		l.change(files{"a/x.txt": "a" + run.level + "\n"})
		l.split("HEAD~1", summaryEnv(append(run.extra, "TMPDIR="+tmp)...), run.level)
		if left, _ := os.ReadDir(tmp); len(left) != 0 {
			t.Errorf("check %s left %d file(s) in TMPDIR", run.level, len(left))
		}
	}
}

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
	path := filepath.Join(t.TempDir(), "report.json")
	write(t, path, content)
	return runBoth(t, filepath.Dir(path), env, harness, "check", "summary", "--report", path, "--level", "full")
}

func TestRES010_AnUnreadableReportFailsTheSummary(t *testing.T) {
	for name, content := range map[string]string{"not json": "{nope", "no tasks": `{"version":1,"status":"passed"}`, "empty": ""} {
		code, out, errOut := summarize(t, content)
		if code == 0 || out != "" || !strings.Contains(errOut, "report.json") {
			t.Errorf("%s: exit %d\nstdout %q\nstderr %q", name, code, out, errOut)
		}
	}
	code, out, errOut := runBoth(t, t.TempDir(), nil, harness, "check", "summary", "--report", "absent.json", "--level", "full")
	if code == 0 || out != "" || !strings.Contains(errOut, "absent.json") {
		t.Errorf("absent: exit %d\nstdout %q\nstderr %q", code, out, errOut)
	}
}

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
