package gate

import (
	"bytes"
	"cmp"
	"slices"
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain/testreport"
)

const passedReport = `{"version":1,"status":"passed","tasks":[{"name":"test:a","status":"passed"},{"name":"lint","status":"passed"}]}` //nolint:gosec // G101: a report fixture, not a credential

const junitOne = `<testsuite><testcase name="T1"/></testsuite>`

func runTests(files fakeFiles, o TestsOptions) (int, string) {
	var out bytes.Buffer
	code := New(committing{nil, files}, files, nil, &out).Tests(o)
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

// logGit answers git log with two commits and ls-files with one spec; a base it does not know fails.
type logGit struct{ args [][]string }

func (g *logGit) Run(_ string, args ...string) (int, string) {
	g.args = append(g.args, args)
	switch args[0] {
	case "log":
		if args[len(args)-1] != "main..HEAD" {
			return 128, ""
		}
		return 0, "\x1e" + "aaa\x1ftest(x): a\n\nCriteres: ABC-001\n" + "\x1e" + "bbb\x1ffeat(x): y\n"
	default:
		return 0, "docs/x.md\n"
	}
}

const specMD = "## Critères d'acceptation\n\n### ABC-001 — x\n"

func criteriaOutput(g *logGit, base, level string) (int, string) {
	files := fakeFiles{"r.json": passedReport, "d/test-a.xml": `<testsuite><testcase name="T1"/></testsuite>`, "docs/x.md": specMD}
	var out bytes.Buffer
	o := fullOptions()
	o.Base, o.Level, o.Repo = base, level, "."
	return New(committing{g, files}, files, nil, &out).Tests(o), out.String()
}

func TestTestsJudgesTheCriteriaOfTheRangeInFullOnly(t *testing.T) {
	code, out := criteriaOutput(&logGit{}, "main", "full")
	if code != 1 || !strings.Contains(out, "NO TEST FOR ABC-001") || strings.Contains(out, "NO CRITERION") {
		t.Errorf("full: exit %d\n%s", code, out)
	}
	code, out = criteriaOutput(&logGit{}, "main", "normal")
	if code != 0 {
		t.Errorf("normal: exit %d\n%s", code, out)
	}
}

func TestTestsReadsNoHistoryWithoutAKnownBase(t *testing.T) {
	if code, out := criteriaOutput(&logGit{}, "", "full"); code != 0 {
		t.Errorf("no base: exit %d\n%s", code, out)
	}
	if code, out := criteriaOutput(&logGit{}, "gone", "full"); code != 2 {
		t.Errorf("unknown base: exit %d\n%s", code, out)
	}
}

// filesGit answers git log with an acceptance commit that adds "a b_test" and a later commit that touches it.
type filesGit struct{}

func (filesGit) Run(_ string, args ...string) (int, string) {
	return 0, "\x1eaaaaaaaaaa\x1ftest(x): acceptance\n\nbody\x1f\n\na b_test\n" + "\x1ebbbbbbbbbb\x1ffeat(x): y\x1f\n\na b_test\n"
}

func TestTestsRefusesAnAcceptanceFileTouchedByLaterCodeAtTheNormalLevel(t *testing.T) {
	files := fakeFiles{"r.json": passedReport, "d/test-a.xml": `<testsuite><testcase name="T1"/></testsuite>`}
	o := fullOptions()
	o.Level, o.Base = "normal", "main"
	var buf bytes.Buffer
	code := New(committing{filesGit{}, files}, files, nil, &buf).Tests(o)
	out := buf.String()
	if code != 1 || !strings.Contains(out, "ACCEPTANCE TOUCHED a b_test bbbbbbb\n") {
		t.Errorf("exit %d, output %q", code, out)
	}
}

// ruleGit answers git diff with a changed mise.toml and a deleted test, and git show with the file at each side.
type ruleGit struct{}

func (ruleGit) Run(_ string, args ...string) (int, string) {
	switch {
	case args[0] == "rev-parse" || args[0] == "merge-base":
		return 0, "aaa\n"
	case args[0] == "diff" && slices.Contains(args, "--raw"):
		return 0, ""
	case args[0] == "diff" && args[len(args)-1] == "main...HEAD":
		return 0, "M\tmise.toml\nD\ta/b_test.go\nR100\told.md\tnew.md\n"
	case args[0] == "show" && args[1] == "main:mise.toml":
		return 0, "CHECK_TASKS = \"a\"\n"
	case args[0] == "show" && args[1] == "HEAD:mise.toml":
		return 0, "CHECK_TASKS = \"b\"\n"
	case args[0] == "show" && args[1] == "main:a/b_test.go":
		return 0, "package a\n"
	case args[0] == "log" || args[0] == "ls-files":
		return 0, ""
	}
	return 128, ""
}

func TestTestsShowsRuleChangesWithoutRefusingAndWritesThemToTheSummary(t *testing.T) {
	files := fakeFiles{"r.json": passedReport, "d/test-a.xml": junitOne, "s.md": "# Job\n"}
	o := fullOptions()
	o.Base, o.Summary = "main", "s.md"
	var buf bytes.Buffer
	code := New(committing{ruleGit{}, files}, files, nil, &buf).Tests(o)
	want := "RULE CHANGED CHECK_TASKS mise.toml\nRULE CHANGED test a/b_test.go\nPASS\n"
	if code != 0 || buf.String() != want {
		t.Errorf("exit %d, output %q", code, buf.String())
	}
	wantSummary := "# Job\n\n## La règle a changé\n\n- RULE CHANGED CHECK_TASKS mise.toml\n- RULE CHANGED test a/b_test.go\n"
	if files["s.md"] != wantSummary {
		t.Errorf("summary %q", files["s.md"])
	}
}

func TestTestsWritesNoRuleSectionWithoutRuleChange(t *testing.T) {
	files := fakeFiles{"r.json": passedReport, "d/test-a.xml": junitOne}
	o := fullOptions()
	o.Base, o.Summary = "main", "s.md"
	var buf bytes.Buffer
	New(committing{&logGit{}, files}, files, nil, &buf).Tests(o)
	if strings.Contains(files["s.md"], "La règle a changé") {
		t.Errorf("rule section written: %q", files["s.md"])
	}
}

func TestTestsWritesTheBlockingLinesToTheSummary(t *testing.T) {
	files := fakeFiles{"r.json": passedReport, "d/test-a.xml": junitSkipped, "s.md": "# Job\n"}
	o := fullOptions()
	o.Summary = "s.md"
	code, out := runTests(files, o)
	want := "# Job\n\n## La porte des tests\n\n- SKIPPED test:a T2\n"
	if code != 1 || files["s.md"] != want {
		t.Errorf("exit %d, output %q, summary %q", code, out, files["s.md"])
	}
}

func TestTestsWritesNoSummaryWhenTheGatePasses(t *testing.T) {
	files := fakeFiles{"r.json": passedReport, "d/test-a.xml": junitOne}
	o := fullOptions()
	o.Summary = "s.md"
	runTests(files, o)
	if _, ok := files["s.md"]; ok {
		t.Errorf("summary written: %q", files["s.md"])
	}
}

// deadGit fails every command, as git does for a revision it does not know.
type deadGit struct{}

func (deadGit) Run(string, ...string) (int, string) { return 128, "" }

func TestHistoryGitError(t *testing.T) {
	r := &run{g: New(deadGit{}, fakeFiles{}, nil, nil)}
	if _, err := r.history(TestsOptions{Base: "gone"}); err == nil {
		t.Error("an unknown base is not an empty history")
	}
	if commits, err := r.history(TestsOptions{}); err != nil || commits != nil {
		t.Errorf("no base: %v, %v", commits, err)
	}
	if _, err := r.criteria(TestsOptions{Base: "gone"}, nil, testreport.Set{}); err == nil {
		t.Error("a tree git cannot list has no known criterion")
	}
}

func TestRuleChangesGitError(t *testing.T) {
	r := &run{g: New(deadGit{}, fakeFiles{}, nil, nil)}
	if _, err := r.ruleChanges(TestsOptions{Base: "gone"}); err == nil {
		t.Error("an unknown base is not a merge request without rule change")
	}
	if changes, err := r.ruleChanges(TestsOptions{}); err != nil || changes != nil {
		t.Errorf("no base: %v, %v", changes, err)
	}
}

func TestTestsAnswers2WhenGitFails(t *testing.T) {
	var out bytes.Buffer
	code := New(deadGit{}, fakeFiles{"r.json": passedReport, "d/test-a.xml": junitOne}, nil, &out).
		Tests(TestsOptions{Report: "r.json", Reports: "d", Level: "normal", Base: "gone"})
	if code != 2 || !strings.HasSuffix(out.String(), "FAIL\n") {
		t.Errorf("exit %d, output %q", code, out.String())
	}
}

func TestJudgeTestsGivesTheFindings(t *testing.T) {
	findings, err := New(committing{nil, fakeFiles{}}, fakeFiles{"r.json": passedReport}, nil, nil).JudgeTests(TestsOptions{Report: "r.json", Level: "full", CheckTasks: []string{"test:a"}})
	if err != nil || len(findings) != 1 || findings[0].Line() != "NO REPORT test:a" {
		t.Errorf("%v, %v", findings, err)
	}
}

func TestTestExceptionsReadsTheStackToml(t *testing.T) {
	files := fakeFiles{"repo/stack.toml": "[exceptions.tests]\n\"test:a\" = \"why\"\n"}
	exceptions, err := New(committing{nil, files}, files, nil, nil).TestExceptions("repo", "HEAD")
	if err != nil || exceptions["test:a"] != "why" {
		t.Errorf("%v, %v", exceptions, err)
	}
}

// producedGit is a range of one fix commit that adds a line to a file; fail names the git command that fails.
type producedGit struct{ file, added, mode, message, fail string }

func (g producedGit) Run(_ string, args ...string) (int, string) {
	switch command := strings.Join(args, " "); {
	case g.fail != "" && strings.Contains(command, g.fail):
		return 128, ""
	case args[0] == "rev-parse" || args[0] == "merge-base":
		return 0, "aaa\n"
	case strings.Contains(command, "--raw -z"):
		return 0, ":000000 " + cmp.Or(g.mode, "100644") + " 0 1 A\x00" + g.file + "\x00:000000 100644 0 2 A\x00docs/x.md\x00"
	case args[0] == "cat-file":
		return 0, cmp.Or(g.added, "x = 1")
	case strings.HasPrefix(command, "diff --text"):
		return 0, "@@ -0,0 +1 @@\n+" + cmp.Or(g.added, "x = 1") + "\n"
	case strings.Contains(command, "--format=%B"):
		return 0, g.message + "\x00"
	case args[0] == "log":
		return 0, "\x1eaaaaaaaaaa\x1f" + g.message + "\x1f\n\n" + g.file + "\n"
	}
	return 0, ""
}

func producedOutput(g producedGit) (int, string) {
	files := fakeFiles{"r.json": passedReport, "d/test-a.xml": junitOne}
	var out bytes.Buffer
	o := fullOptions()
	o.Base = "main"
	return New(committing{g, files}, files, nil, &out).Tests(o), out.String()
}

func TestTestsRequiresACriterionForProductionCode(t *testing.T) {
	code, out := producedOutput(producedGit{file: "a/x.py", message: "fix: y"})
	if code != 1 || !strings.Contains(out, "NO CRITERION a/x.py\n") {
		t.Errorf("exit %d\n%s", code, out)
	}
	// A name of the repository is printed on one line, and is no workflow command.
	_, out = producedOutput(producedGit{file: "a\n::x.py", message: "fix: y"})
	if !strings.Contains(out, `NO CRITERION a\n:\x3ax.py`) {
		t.Errorf("not escaped:\n%s", out)
	}
	if code, out = producedOutput(producedGit{file: "a/x.py", message: "fix: y\n\nSans-critere: typo"}); code != 0 {
		t.Errorf("waived: exit %d\n%s", code, out)
	}
	// A separator of the history forges no waiver: only a line of the message declares one.
	if code, out = producedOutput(producedGit{file: "a/x.py", message: "fix: y\n\n\x1e\x1fSans-critere: typo"}); code != 1 {
		t.Errorf("forged waiver: exit %d\n%s", code, out)
	}
}

func TestTestsNamesNoFileThatOnlyGainsAComment(t *testing.T) {
	if code, out := producedOutput(producedGit{file: "a/x.py", added: "# why", message: "docs: y"}); code != 0 {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestTestsCountsALinkWhosePathReadsLikeAComment(t *testing.T) {
	link := producedGit{file: "a/x.go", added: "//tmp/testdata/x.go", mode: "120000", message: "fix: y"}
	if code, out := producedOutput(link); code != 1 || !strings.Contains(out, "NO CRITERION a/x.go\n") {
		t.Errorf("exit %d\n%s", code, out)
	}
	link.file = "a/x_test.go"
	if code, out := producedOutput(link); code != 0 {
		t.Errorf("a link among the tests: exit %d\n%s", code, out)
	}
}

func TestTestsAnswers2WhenGitCannotGiveTheAddedLines(t *testing.T) {
	for _, fail := range []string{"--raw -z", "diff --text", "cat-file", "--format=%B"} {
		if code, out := producedOutput(producedGit{file: "a/x.py", message: "fix: y", fail: fail}); code != 2 {
			t.Errorf("%s fails: exit %d\n%s", fail, code, out)
		}
	}
}
