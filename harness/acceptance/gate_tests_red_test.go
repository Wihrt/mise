package acceptance

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Slug preuve-du-rouge: RGE-001 to RGE-008. Same throwaway repository as PRF-003 (specRepo, test:a the only suite). The
// suite reads what it reports from the file a/code.txt, tracked by the repository: "new" writes a passed test named
// TestABC001_x, "old" writes it failed, "crash" exits in error without any JUnit file. A commit of the range that
// changes a/code.txt therefore changes the result of the suite at that commit, which the gate replays in `quality-gate`.

const (
	redSuite = "#!/usr/bin/env bash\n#MISE description=\"Fake test suite\"\n#MISE sources=[\"a/**\"]\n" +
		"cd \"$(dirname \"$0\")/../..\"\n" +
		"state=$(cat a/code.txt 2>/dev/null || echo old)\n" +
		"[ \"$state\" != crash ] || exit 1\n" +
		"if [ \"$state\" = new ]; then printf '%s' \"$PASSED\" > \"$CHECK_REPORT_DIR/test-a.xml\"; else printf '%s' \"$FAILED\" > \"$CHECK_REPORT_DIR/test-a.xml\"; exit 1; fi\n"
	junitRedFailed = `<testsuites><testsuite name="s" tests="1" failures="1" skipped="0"><testcase classname="c" name="%s"><failure message="boom"/></testcase></testsuite></testsuites>`
	acceptanceBoth = "test(x): acceptance\n\nCriteres: ABC-001\nCaracterisation: ABC-001"
	featABC1       = "feat(x): y\n\nCriteres: ABC-001"
)

func junitFailedOf(name string) string { return strings.Replace(junitRedFailed, "%s", name, 1) }

// redRepo is a specRepo whose suite follows a/code.txt, set to state before the acceptance commit. The suite sets its
// own JUnit fixtures through PASSED and FAILED in the environment of redGate.
func redRepo(t *testing.T, state string) *levels {
	t.Helper()
	l := specRepo(t)
	l.commit(files{"mise-tasks/test/a": redSuite, "a/code.txt": state + "\n"}, "chore(x): suite")
	return l
}

// redGate runs `mise run quality-gate`, which replays the acceptance commits, or `mise run check <level>`.
func redGate(l *levels, level string, extra ...string) (code int, out string) {
	l.t.Helper()
	env := summaryEnv(append([]string{"CHECK_QG=" + qg, "PASSED=" + junitOf("TestABC001_x"), "FAILED=" + junitFailedOf("TestABC001_x")}, extra...)...)
	code, o, e := l.split(l.base, env, level)
	return code, o + e
}

var redWord = regexp.MustCompile(`\bRED\b`)

// [RGE-001]
func TestRGE001_ARedTestAtTheAcceptanceCommitIsProved(t *testing.T) {
	l := redRepo(t, "old")
	sha := l.commit(files{"a/t_test": "t\n"}, "test(x): acceptance\n\nCriteres: ABC-001")
	l.commit(files{"a/code.txt": "new\n"}, featABC1)
	code, out := redGate(l, qualityGate)
	if code != 0 {
		t.Errorf("exit %d, want 0\n%s", code, out)
	}
	if want := "RED ABC-001 " + sha[:7]; !strings.Contains(out, want) {
		t.Errorf("output lacks %q:\n%s", want, out)
	}
}

// [RGE-002]
func TestRGE002_ATestAlreadyGreenAtTheAcceptanceCommitIsRefused(t *testing.T) {
	l := redRepo(t, "new")
	l.commit(files{"a/t_test": "t\n"}, "test(x): acceptance\n\nCriteres: ABC-001")
	l.commit(files{"a/y.txt": "y\n"}, featABC1)
	code, out := redGate(l, qualityGate)
	if code != 1 {
		t.Errorf("exit %d, want 1\n%s", code, out)
	}
	if !strings.Contains(out, "NOT RED ABC-001") {
		t.Errorf("output lacks NOT RED ABC-001:\n%s", out)
	}
}

// [RGE-003]
func TestRGE003_ADeclaredCharacterizationPassesAndShows(t *testing.T) {
	l := redRepo(t, "new")
	l.commit(files{"a/t_test": "t\n"}, acceptanceBoth)
	summary := filepath.Join(t.TempDir(), "summary.md")
	code, out := redGate(l, qualityGate, "GITHUB_STEP_SUMMARY="+summary)
	if code != 0 {
		t.Errorf("exit %d, want 0\n%s", code, out)
	}
	if !strings.Contains(out, "CHARACTERIZATION ABC-001") {
		t.Errorf("output lacks CHARACTERIZATION ABC-001:\n%s", out)
	}
	data, err := os.ReadFile(summary) //nolint:gosec // G304: a file of the test's own temporary folder
	if err != nil {
		t.Fatalf("GITHUB_STEP_SUMMARY file not written: %v", err)
	}
	if !strings.Contains(string(data), "CHARACTERIZATION ABC-001") {
		t.Errorf("summary lacks CHARACTERIZATION ABC-001:\n%s", data)
	}
}

// [RGE-004]
func TestRGE004_ACriterionDeclaredOutsideAnAcceptanceCommitIsRefused(t *testing.T) {
	l := redRepo(t, "new")
	l.commit(files{"a/y.txt": "y\n"}, featABC1)
	code, out := redGate(l, qualityGate)
	if code != 1 {
		t.Errorf("exit %d, want 1\n%s", code, out)
	}
	if !strings.Contains(out, "NO ACCEPTANCE FOR ABC-001") {
		t.Errorf("output lacks NO ACCEPTANCE FOR ABC-001:\n%s", out)
	}
}

// [RGE-005]
func TestRGE005_LevelNormalReplaysNothing(t *testing.T) {
	l := redRepo(t, "new")
	l.commit(files{"a/t_test": "t\n"}, "test(x): acceptance\n\nCriteres: ABC-001")
	l.commit(files{"a/y.txt": "y\n"}, featABC1)
	_, out := redGate(l, qualityGate)
	if !strings.Contains(out, "NOT RED ABC-001") {
		t.Fatalf("quality-gate on the same repository lacks NOT RED ABC-001:\n%s", out)
	}
	_, out = redGate(l, "normal")
	if redWord.MatchString(out) || strings.Contains(out, "NOT RED") {
		t.Errorf("level normal prints RED or NOT RED:\n%s", out)
	}
}

// [RGE-006]
func TestRGE006_ASuiteFailingWithoutReportAtTheAcceptanceCommitIsRed(t *testing.T) {
	l := redRepo(t, "crash")
	l.commit(files{"a/t_test": "t\n"}, "test(x): acceptance\n\nCriteres: ABC-001")
	l.commit(files{"a/code.txt": "new\n"}, featABC1)
	code, out := redGate(l, qualityGate)
	if code != 0 {
		t.Errorf("exit %d, want 0\n%s", code, out)
	}
	if !strings.Contains(out, "RED ABC-001") {
		t.Errorf("output lacks RED ABC-001:\n%s", out)
	}
}

// [RGE-007]
func TestRGE007_TheGateLeavesNothingBehind(t *testing.T) {
	l := redRepo(t, "new")
	l.commit(files{"a/t_test": "t\n"}, "test(x): acceptance\n\nCriteres: ABC-001")
	l.commit(files{"a/y.txt": "y\n"}, featABC1)
	if st := l.sh("git", "status", "--short"); st != "" {
		t.Fatalf("fixture: tree not clean before the gate:\n%s", st)
	}
	_, out := redGate(l, qualityGate)
	if !strings.Contains(out, "NOT RED ABC-001") {
		t.Fatalf("the gate did not replay the acceptance commit:\n%s", out)
	}
	if st := l.sh("git", "status", "--short"); st != "" {
		t.Errorf("git status --short not empty after the gate:\n%s", st)
	}
	if wt := l.sh("git", "worktree", "list"); len(strings.Split(wt, "\n")) != 1 {
		t.Errorf("git worktree list has more than one line after the gate:\n%s", wt)
	}
}

// [RGE-008]
func TestRGE008_ACharacterizationBesideAFeatureIsRefused(t *testing.T) {
	l := redRepo(t, "new")
	l.commit(files{"a/t_test": "t\n"}, acceptanceBoth)
	l.commit(files{"a/y.txt": "y\n"}, featABC1)
	code, out := redGate(l, qualityGate)
	if code != 1 {
		t.Errorf("exit %d, want 1\n%s", code, out)
	}
	if !strings.Contains(out, "CHARACTERIZATION REFUSED ABC-001") {
		t.Errorf("output lacks CHARACTERIZATION REFUSED ABC-001:\n%s", out)
	}
}
