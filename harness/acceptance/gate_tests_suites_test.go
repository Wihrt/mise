package acceptance

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Slug preuve: PRF-001, PRF-006. A throwaway repository is built from the templates (levelRepo) with CHECK_TASKS
// reduced to one test suite, test:a, a task file that can fail (FAIL=test:a) and writes the JUnit of JUNIT_A to
// $CHECK_REPORT_DIR/test-a.xml. `mise run quality-gate` or `mise run check` runs with the built harness given through CHECK_QG.

const (
	suiteTestA = "#!/usr/bin/env bash\n#MISE description=\"Fake test suite\"\n#MISE sources=[\"a/**\"]\n" +
		"JUNIT_NAME_A=test-a\n" + "[ -z \"${JUNIT_A:-}\" ] || printf '%s' \"$JUNIT_A\" > \"$CHECK_REPORT_DIR/test-a.xml\"\n" +
		"[ \"${FAIL:-}\" != test:a ]\n"
	junitOnePassed = `<testsuites><testsuite name="s" tests="1" failures="0" skipped="0"><testcase classname="c" name="T1"/></testsuite></testsuites>` //nolint:gosec // G101: a JUnit fixture, not a credential
	junitNoTest    = `<testsuites><testsuite name="s" tests="0" failures="0" skipped="0"></testsuite></testsuites>`
)

// gateRepo is a levelRepo whose only suite is test:a, with a change under a/ so that `normal` selects it.
func gateRepo(t *testing.T) *levels {
	t.Helper()
	l := levelRepo(t, "")
	mergeMise(t, l.dir, "[env]\nCHECK_TASKS = \"test:a\"\n")
	l.change(files{"mise-tasks/test/a": suiteTestA, "mise.toml": read(t, filepath.Join(l.dir, "mise.toml"))})
	l.change(files{"a/x.txt": "a2\n"})
	return l
}

// gatePass runs `mise run quality-gate`, or `mise run check <level>`, with the harness under test as CHECK_QG, JUNIT_A as the report of test:a.
func gatePass(l *levels, level, junit string, extra ...string) (code int, out, errOut string) {
	l.t.Helper()
	env := summaryEnv(append([]string{"CHECK_QG=" + qg, "JUNIT_A=" + junit}, extra...)...)
	return l.split(l.base, env, level)
}

// [PRF-001]
func TestPRF001_ASuiteThatPlaysNoTestFailsTheGate(t *testing.T) {
	l := gateRepo(t)

	code, out, errOut := gatePass(l, qualityGate, junitOnePassed)
	if code != 0 {
		t.Errorf("test:a wrote one passed test: exit %d\n%s%s", code, out, errOut)
	}

	code, out, errOut = gatePass(l, qualityGate, junitNoTest)
	if code == 0 || !strings.Contains(out+errOut, "NO TESTS test:a") {
		t.Errorf("test:a wrote a JUnit without test: exit %d\n%s%s", code, out, errOut)
	}

	code, out, errOut = gatePass(l, qualityGate, "")
	if code == 0 || !strings.Contains(out+errOut, "NO REPORT test:a") {
		t.Errorf("test:a wrote no JUnit: exit %d\n%s%s", code, out, errOut)
	}
}

// [PRF-006]
func TestPRF006_TheGateNeverTurnsARedPassGreen(t *testing.T) {
	l := gateRepo(t)

	code, out, errOut := gatePass(l, qualityGate, junitOnePassed, "FAIL=test:a")
	if code == 0 {
		t.Errorf("quality-gate succeeded although test:a failed:\n%s%s", out, errOut)
	}
	if got := line(out, "test:a"); !regexp.MustCompile(`^test:a\s+failed\b`).MatchString(got) {
		t.Errorf("the summary does not name test:a as failed, line %q in:\n%s", got, out)
	}

	// The failing harness passes `criteria`, which runs before the suites (RES-030), and exits 1 on every other call.
	failing := filepath.Join(t.TempDir(), "failing-harness")
	if err := os.WriteFile(failing, []byte("#!/bin/sh\n[ \"$1\" != criteria ] || exit 0\nexit 1\n"), 0o700); err != nil { //nolint:gosec // G306: an executable fixture script
		t.Fatal(err)
	}
	for _, c := range []struct{ name, harness string }{
		{"an absent", filepath.Join(l.parent, "absent")},
		{"a failing", failing},
	} {
		run := func(level string) (int, string) {
			env := summaryEnv("JUNIT_A="+junitOnePassed, "CHECK_QG="+c.harness)
			code, _, e := l.split(l.base, env, level)
			return code, e
		}
		if c.name == "an absent" {
			// An absent harness fails both levels at the criteria step (RES-030).
			for _, level := range []string{qualityGate, "normal"} {
				if code, errOut := run(level); code == 0 {
					t.Errorf("%s with %s CHECK_QG: exit %d\n%s", level, c.name, code, errOut)
				}
			}
			continue
		}
		// The gate is that command itself: there is no second judge whose absence a pass would have to report.
		code, errOut := run(qualityGate)
		if code == 0 {
			t.Errorf("quality-gate with %s CHECK_QG: exit %d\n%s", c.name, code, errOut)
		}
		code, errOut = run("normal")
		if code != 0 || !strings.Contains(errOut, "no gate on the tests") {
			t.Errorf("normal with %s CHECK_QG: exit %d\n%s", c.name, code, errOut)
		}
	}
}
