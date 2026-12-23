package acceptance

import (
	"strings"
	"testing"
)

// Slug preuve: PRF-002. Same throwaway repository as PRF-001 (gateRepo): test:a is the only suite and writes the
// JUnit of JUNIT_A. The exception is committed in stack.toml, at the root of the repository.

const (
	junitOneSkipped = `<testsuites><testsuite name="s" tests="2" failures="0" skipped="1"><testcase classname="c" name="T1"/>` +
		`<testcase classname="c" name="T2"><skipped/></testcase></testsuite></testsuites>`
	junitTwoPassed = `<testsuites><testsuite name="s" tests="2" failures="0" skipped="0"><testcase classname="c" name="T1"/>` +
		`<testcase classname="c" name="T2"/></testsuite></testsuites>`
	exceptionT2 = "[exceptions.tests]\n\"test:a T2\" = \"needs a service absent from the CI\"\n"
)

// [PRF-002]
func TestPRF002_ASkippedTestFailsTheGateUnlessExcepted(t *testing.T) {
	l := gateRepo(t)

	code, out, errOut := gatePass(l, qualityGate, junitOneSkipped)
	if code == 0 || !strings.Contains(out+errOut, "SKIPPED test:a T2") {
		t.Errorf("test:a skipped T2 without exception: exit %d\n%s%s", code, out, errOut)
	}

	l.change(files{"stack.toml": exceptionT2})

	code, out, errOut = gatePass(l, qualityGate, junitOneSkipped)
	if code != 0 {
		t.Errorf("test:a skipped T2 with an exception: exit %d\n%s%s", code, out, errOut)
	}

	code, out, errOut = gatePass(l, qualityGate, junitTwoPassed)
	if code == 0 || !strings.Contains(out+errOut, "STALE EXCEPTION") {
		t.Errorf("exception on a T2 that is no longer skipped: exit %d\n%s%s", code, out, errOut)
	}
}
