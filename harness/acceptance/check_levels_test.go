package acceptance

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Slug check: NIV-001, NIV-002, NIV-003, NIV-004, NIV-005, NIV-006, NIV-007. A throwaway git repository is
// assembled from the template tree of claude/skills/repo-tooling/templates (fromTemplates), then given two fake
// suites, suite-a (sources a/**) and suite-b (sources b/**, depends on the start task up), and a stop task down.
// Each of them is a task file that appends its name to a journal kept outside the repository, so that the tree
// stays clean; `mise run check <level>` is run in the repository and the journal says what ran, in which order.

var (
	fakeSuiteA = "#!/usr/bin/env bash\n#MISE description=\"Fake suite A\"\n#MISE sources=[\"a/**\"]\n" +
		"echo suite-a >> \"$JOURNAL\"\n" + reportHook("A") + "[ \"${FAIL:-}\" != suite-a ]\n"
	fakeSuiteB = "#!/usr/bin/env bash\n#MISE description=\"Fake suite B\"\n#MISE sources=[\"b/**\"]\n#MISE depends=[\"up\"]\n" +
		"echo suite-b >> \"$JOURNAL\"\n" + reportHook("B") + "[ \"${FAIL:-}\" != suite-b ]\n"
	fakeUp   = "#!/usr/bin/env bash\n#MISE description=\"Fake start\"\necho \"up ${FAKE_SERVICE:-}\" >> \"$JOURNAL\"\n"
	fakeDown = "#!/usr/bin/env bash\n#MISE description=\"Fake stop\"\necho down >> \"$JOURNAL\"\n"
	// levelHooks keeps prek fast and offline: one builtin hook, which the files of the fixture satisfy.
	levelHooks = "repos:\n  - repo: builtin\n    hooks:\n      - id: trailing-whitespace\n"
)

// reportHook is what a fake suite prints (OUT_<X> on stdout, ERR_<X> on stderr, escapes interpreted) and does with the report
// folder of the pass: it logs where the folder is when
// DIR_LOG_<X> names a file, and writes the JUnit content of JUNIT_<X> to $CHECK_REPORT_DIR/<name>.xml, <name> being
// JUNIT_NAME_<X> (default: the suite name).
func reportHook(x string) string {
	suite := "suite-" + strings.ToLower(x)
	return "[ -z \"${OUT_" + x + ":-}\" ] || printf '%b\\n' \"$OUT_" + x + "\"\n" +
		"[ -z \"${ERR_" + x + ":-}\" ] || printf '%b\\n' \"$ERR_" + x + "\" >&2\n" +
		"[ -z \"${DIR_LOG_" + x + ":-}\" ] || echo \"${CHECK_REPORT_DIR:-unset}\" > \"$DIR_LOG_" + x + "\"\n" +
		"[ -z \"${JUNIT_" + x + ":-}\" ] || printf '%s' \"$JUNIT_" + x + "\" > \"$CHECK_REPORT_DIR/${JUNIT_NAME_" + x + ":-" + suite + "}.xml\"\n"
}

// levels is a repository whose first commit is the base of the pass.
type levels struct {
	*repo
	journal string
	base    string
}

// levelRepo builds the repository with the fragment merged into its mise.toml, and commits it as the base.
func levelRepo(t *testing.T, fragment string) *levels {
	t.Helper()
	r := newRepo(t)
	r.wiring = files{".pre-commit-config.yaml": levelHooks}
	fromTemplates(t, r.dir)
	mergeMise(t, r.dir, "[env]\nCHECK_TASKS = \"suite-a suite-b\"\n"+fragment)
	l := &levels{repo: r, journal: filepath.Join(r.parent, "journal")}
	l.base = r.commit(files{
		"mise-tasks/suite-a": fakeSuiteA,
		"mise-tasks/suite-b": fakeSuiteB,
		"mise-tasks/up":      fakeUp,
		"mise-tasks/down":    fakeDown,
		".gitignore":         ".tdd/\n",
		"a/x.txt":            "a\n",
		"a/w.txt":            "a\n",
		"b/y.txt":            "b\n",
		"other/z.txt":        "z\n",
	}, "base")
	return l
}

// change commits the files and returns the new commit.
func (l *levels) change(f files) string {
	l.t.Helper()
	return l.commit(f, "change")
}

// remove deletes the file and commits the deletion.
func (l *levels) remove(name string) string {
	l.t.Helper()
	l.sh("git", "rm", "-q", name)
	l.sh("git", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--no-verify", "-m", "remove")
	return l.sh("git", "rev-parse", "HEAD")
}

// ran returns what the fake tasks journaled since the last reset, in order.
func (l *levels) ran() []string {
	l.t.Helper()
	if !exists(l.journal) {
		return nil
	}
	return lines(read(l.t, l.journal))
}

func (l *levels) reset() {
	l.t.Helper()
	if err := os.Remove(l.journal); err != nil && !os.IsNotExist(err) {
		l.t.Fatal(err)
	}
}

// checkEnv is the environment every run of the template `check` starts from: the harness built for the test run
// comes first on the PATH, so that `harness criteria` is never an older one installed on the workstation. A test
// that removes or replaces the harness puts its own PATH in extra, which comes last and wins.
func checkEnv(base, journal string) []string {
	return []string{"PATH=" + filepath.Dir(harness) + string(os.PathListSeparator) + os.Getenv("PATH"), "CHECK_BASE=" + base, "JOURNAL=" + journal}
}

// qualityGate is the verdict of a merge request, `mise run quality-gate`: passed where a level of `check` is, it
// runs that task instead.
const qualityGate = "quality-gate"

// miseRun is the mise command line for the arguments of check: the gate, or a level of `check`.
func miseRun(args []string) []string {
	if len(args) == 1 && args[0] == qualityGate {
		return []string{"run", qualityGate}
	}
	return append([]string{"run", "check"}, args...)
}

// check runs `mise run check <args>` (or `mise run quality-gate`) against the base, with a fresh journal, and returns the exit code and the
// output of both streams. extra is added to the environment of the caller.
func (l *levels) check(base string, extra []string, args ...string) (int, string) {
	l.t.Helper()
	l.reset()
	env := append(checkEnv(base, l.journal), extra...)
	code, out, errOut := runBoth(l.t, l.dir, env, "mise", miseRun(args)...)
	return code, out + errOut
}

// sound proves the fixture: the fake suites run when called directly, so a test cannot fail for a fixture reason.
func (l *levels) sound() {
	l.t.Helper()
	l.reset()
	for _, task := range []string{"suite-a", "suite-b"} {
		code, out, errOut := runBoth(l.t, l.dir, []string{"JOURNAL=" + l.journal}, "mise", "run", task)
		if code != 0 {
			l.t.Fatalf("fixture: mise run %s: exit %d\n%s%s", task, code, out, errOut)
		}
	}
	if got, want := l.ran(), []string{"suite-a", "up ", "suite-b"}; !slices.Equal(got, want) {
		l.t.Fatalf("fixture: the suites journaled %q, want %q", got, want)
	}
	l.reset()
	if out := l.sh("git", "status", "--porcelain"); out != "" {
		l.t.Fatalf("fixture: running the suites dirtied the tree:\n%s", out)
	}
}

// count is how many times the journal holds the line.
func count(journal []string, line string) int {
	n := 0
	for _, l := range journal {
		if l == line {
			n++
		}
	}
	return n
}

// [NIV-001]
func TestNIV001_NormalRunsOnlyTheSuitesTheDiffTouches(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()

	first := l.change(files{"a/x.txt": "a2\n"})
	code, out := l.check(l.base, nil, "normal")
	if code != 0 {
		t.Fatalf("check normal exit %d:\n%s", code, out)
	}
	if got := l.ran(); count(got, "suite-a") != 1 {
		t.Errorf("the first suite did not run once: journal %q\n%s", got, out)
	}
	if got := l.ran(); count(got, "suite-b") != 0 {
		t.Errorf("the second suite ran: journal %q\n%s", got, out)
	}

	l.change(files{"other/z.txt": "z2\n"})
	code, out = l.check(first, nil, "normal")
	if code != 0 {
		t.Fatalf("check normal on a change outside every source: exit %d:\n%s", code, out)
	}
	if got := l.ran(); len(got) != 0 {
		t.Errorf("a change outside every source ran %q\n%s", got, out)
	}
}

// [NIV-002]
func TestNIV002_ADeletionAloneSelectsTheSuite(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()

	l.remove("a/w.txt")
	code, out := l.check(l.base, nil, "normal")
	if code != 0 {
		t.Fatalf("check normal exit %d:\n%s", code, out)
	}
	if got := l.ran(); count(got, "suite-a") != 1 {
		t.Errorf("the suite whose source was deleted did not run once: journal %q\n%s", got, out)
	}
}

// [NIV-003]
func TestNIV003_TheGateRunsEverythingEvenWhatJustPassed(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()
	// The gate of the tests needs a working harness: the built binary.
	working := []string{"CHECK_QG=" + qg}

	code, out := l.check("HEAD", working, qualityGate)
	if code != 0 {
		t.Fatalf("first quality-gate exit %d:\n%s", code, out)
	}
	code, out = l.check("HEAD", working, qualityGate)
	if code != 0 {
		t.Fatalf("second quality-gate exit %d:\n%s", code, out)
	}
	got := l.ran()
	if count(got, "suite-a") != 1 {
		t.Errorf("the first suite did not run again: journal %q\n%s", got, out)
	}
	if count(got, "suite-b") != 1 {
		t.Errorf("the second suite did not run again: journal %q\n%s", got, out)
	}

	code, out = l.check("HEAD", append([]string{"FAIL=suite-a"}, working...), qualityGate)
	if got := l.ran(); count(got, "suite-b") != 1 {
		t.Errorf("a failed first suite stopped the second: journal %q\n%s", got, out)
	}
	if code == 0 {
		t.Errorf("quality-gate succeeded although a suite failed:\n%s", out)
	}

	// The level `full` is gone: `check` refuses it and runs no suite.
	code, out = l.check("HEAD", working, "full")
	if code == 0 {
		t.Errorf("mise run check full was not refused:\n%s", out)
	}
	if got := l.ran(); len(got) != 0 {
		t.Errorf("mise run check full ran %q\n%s", got, out)
	}
}

// [NIV-004]
func TestNIV004_NormalRefusesToJudgeWhatItCannotSee(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()
	l.change(files{"a/x.txt": "a2\n"})

	// Paired positive: the same repository, clean and with a base that resolves, is judged.
	if code, out := l.check(l.base, nil, "normal"); code != 0 || count(l.ran(), "suite-a") != 1 {
		t.Fatalf("check normal on a clean tree: exit %d, journal %q\n%s", code, l.ran(), out)
	}

	l.write("a/x.txt", "a3\n")
	code, out := l.check(l.base, nil, "normal")
	if code == 0 {
		t.Errorf("check normal succeeded with an uncommitted change:\n%s", out)
	}
	if got := l.ran(); len(got) != 0 {
		t.Errorf("a suite ran with an uncommitted change: %q\n%s", got, out)
	}

	l.sh("git", "checkout", "-q", "--", "a/x.txt")
	code, out = l.check("no-such-ref", nil, "normal")
	if code == 0 {
		t.Errorf("check normal succeeded with a base that does not resolve:\n%s", out)
	}
	if got := l.ran(); len(got) != 0 {
		t.Errorf("a suite ran with a base that does not resolve: %q\n%s", got, out)
	}
}

// [NIV-005]
func TestNIV005_PlanSaysWhatThePassWouldRunWithoutRunningIt(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()

	prev := l.base
	for _, change := range []struct {
		name string
		f    files
	}{{"a", files{"a/x.txt": "a2\n"}}, {"b", files{"b/y.txt": "b2\n"}}} {
		l.change(change.f)

		code, plan := l.check(prev, nil, "normal", "--plan")
		if code != 0 {
			t.Fatalf("check normal --plan (change of %s) exit %d:\n%s", change.name, code, plan)
		}
		if got := l.ran(); len(got) != 0 {
			t.Errorf("the plan (change of %s) ran %q\n%s", change.name, got, plan)
		}

		code, out := l.check(prev, nil, "normal")
		if code != 0 {
			t.Fatalf("check normal (change of %s) exit %d:\n%s", change.name, code, out)
		}
		got := l.ran()
		for _, suite := range []string{"suite-a", "suite-b"} {
			if ran, planned := count(got, suite) > 0, strings.Contains(plan, suite); ran != planned {
				t.Errorf("%s (change of %s): ran %v, named by the plan %v\nplan:\n%s\njournal %q", suite, change.name, ran, planned, plan, got)
			}
		}
		prev = l.sh("git", "rev-parse", "HEAD")
	}
}

// [NIV-006]
func TestNIV006_WhatASuiteAsksForStartsOnlyIfChosenAndAlwaysStops(t *testing.T) {
	l := levelRepo(t, "CHECK_DOWN = \"down\"\n")
	l.sound()

	l.change(files{"a/x.txt": "a2\n"})
	prev := l.sh("git", "rev-parse", "HEAD")
	code, out := l.check(l.base, nil, "normal")
	if code != 0 {
		t.Fatalf("check normal on a change of the first suite: exit %d:\n%s", code, out)
	}
	if got := l.ran(); count(got, "suite-a") != 1 || count(got, "up ") != 0 {
		t.Errorf("a change of the first suite: journal %q, want suite-a and no start\n%s", got, out)
	}

	l.change(files{"b/y.txt": "b2\n"})
	code, out = l.check(prev, nil, "normal")
	if code != 0 {
		t.Fatalf("check normal on a change of the second suite: exit %d:\n%s", code, out)
	}
	got := l.ran()
	if up, suite := slices.Index(got, "up "), slices.Index(got, "suite-b"); up < 0 || up > suite {
		t.Errorf("the start did not run before the second suite: journal %q\n%s", got, out)
	}
	if n := len(got); n == 0 || got[n-1] != "down" {
		t.Errorf("what was started was not stopped after a success: journal %q\n%s", got, out)
	}

	code, out = l.check(prev, []string{"FAIL=suite-b"}, "normal")
	got = l.ran()
	if code == 0 || count(got, "suite-b") != 1 {
		t.Fatalf("the failing suite did not fail the pass: exit %d, journal %q\n%s", code, got, out)
	}
	if n := len(got); got[n-1] != "down" {
		t.Errorf("what was started was not stopped after a failure: journal %q\n%s", got, out)
	}
}

// [NIV-007]
func TestNIV007_ThePassStackDoesNotDependOnTheCallersEnvironment(t *testing.T) {
	l := levelRepo(t, "CHECK_ENV = \"FAKE_SERVICE=fake\"\n")
	l.sound()

	// Paired positive: called directly, the start sees the caller's value, so the variable does reach it.
	l.reset()
	if code, out, errOut := runBoth(t, l.dir, []string{"JOURNAL=" + l.journal, "FAKE_SERVICE=paid"}, "mise", "run", "up"); code != 0 {
		t.Fatalf("fixture: mise run up: exit %d\n%s%s", code, out, errOut)
	}
	if got := l.ran(); !slices.Equal(got, []string{"up paid"}) {
		t.Fatalf("fixture: the start journaled %q, want the caller's value", got)
	}

	l.change(files{"b/y.txt": "b2\n"})
	code, out := l.check(l.base, []string{"FAKE_SERVICE=paid"}, "normal")
	if code != 0 {
		t.Fatalf("check normal exit %d:\n%s", code, out)
	}
	if got := l.ran(); count(got, "up fake") != 1 {
		t.Errorf("the start did not receive the fake value: journal %q\n%s", got, out)
	}
}

// On GitHub Actions mise takes GITHUB_SHA, the merge commit, as the head of --affected: a commit the checkout may not
// hold. The pass judges CHECK_BASE...HEAD everywhere, so the CI's metadata must change nothing.
func TestNIV007_TheJudgedHeadIsHeadWhateverTheCIAnnounces(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()
	l.change(files{"b/y.txt": "b2\n"})
	ci := []string{"GITHUB_ACTIONS=true", "GITHUB_SHA=7895a65af0e1fd7a51590378b1af5ecfe4cc928b"}

	for _, args := range [][]string{{"normal", "--plan"}, {"normal"}} {
		wantCode, want := l.check(l.base, nil, args...)
		wantRan := l.ran()
		gotCode, got := l.check(l.base, ci, args...)
		got, want = planJSON(got), planJSON(want)
		if gotCode != wantCode || got != want || !slices.Equal(l.ran(), wantRan) {
			t.Errorf("check %v changed with the CI's metadata:\nexit %d, want %d\nran %q, want %q\nselection %s\nwant:\n%s",
				args, gotCode, wantCode, l.ran(), wantRan, got, want)
		}
	}
}

// planJSON keeps the selection `--plan` prints, without the logging around it: mise colours and words that differently
// on a CI.
func planJSON(out string) string {
	start, end := strings.Index(out, "{"), strings.LastIndex(out, "}")
	if start < 0 || end < start {
		return ""
	}
	return out[start : end+1]
}
