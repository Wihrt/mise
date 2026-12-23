package acceptance

import (
	"strings"
	"testing"
)

// Slug preuve: PRF-003 and PRF-007. Same throwaway repository as PRF-001 (gateRepo): test:a is the only suite and writes the
// JUnit of JUNIT_A. A spec tracked by git carries the criterion ABC-001; the commits of the range declare criteria.

const (
	criteriaSpec    = "# Spec\n\n## Critères d'acceptation\n\n### ABC-001 — x\n- **Étant donné** a\n"
	junitNamed      = `<testsuites><testsuite name="s" tests="1" failures="0" skipped="0"><testcase classname="c" name="%s"/></testsuite></testsuites>`
	acceptanceABC1  = "test(x): acceptance\n\nCriteres: ABC-001"
	acceptanceABC99 = "test(x): acceptance\n\nCriteres: ABC-999"
	// The registry of the throwaway repository: `harness criteria` runs before the suites and wants ABC-001 registered (RES-030).
	criteriaRegistry = "# Registry\n\n## `docs/specs/x-design.md`\n\n**ABC-001 x**\n- Given a\n- Implemented by: `docs/specs/x-proof.txt`\n"
	criteriaProof    = "[ABC-001]\n"
)

func junitOf(name string) string { return strings.Replace(junitNamed, "%s", name, 1) }

// specRepo is a gateRepo whose range carries a spec with ABC-001 and its registry entry.
func specRepo(t *testing.T) *levels {
	t.Helper()
	l := gateRepo(t)
	l.commit(files{"docs/specs/x-design.md": criteriaSpec, "docs/specs/x-proof.txt": criteriaProof, "TESTS.md": criteriaRegistry}, "docs(x): spec")
	return l
}

// [PRF-003]
func TestPRF003_ACriterionDeliveredWithoutAPassedTestFailsTheGate(t *testing.T) {
	// The declared test is red at the acceptance commit and passed at HEAD (a later fix turns a/code.txt green).
	l := redRepo(t, "old")
	l.commit(files{"a/t.txt": "t\n"}, acceptanceABC1)
	l.commit(files{"a/code.txt": "new\n"}, "fix(x): green")

	for _, name := range []string{"TestABC001_x", "ABC-001 x"} {
		code, out := redGate(l, qualityGate, "PASSED="+junitOf(name), "FAILED="+junitFailedOf(name))
		if code != 0 {
			t.Errorf("test:a passed %q: exit %d\n%s", name, code, out)
		}
	}

	code, out := redGate(l, qualityGate, "PASSED="+junitOf("T1"), "FAILED="+junitFailedOf("T1"))
	if code == 0 || !strings.Contains(out, "NO TEST FOR ABC-001") {
		t.Errorf("no passed test carries ABC-001: exit %d\n%s", code, out)
	}

	l.commit(files{"a/u.txt": "u\n"}, acceptanceABC99)
	code, out = redGate(l, qualityGate)
	if code == 0 || !strings.Contains(out, "UNKNOWN CRITERION ABC-999") {
		t.Errorf("the message declares ABC-999: exit %d\n%s", code, out)
	}
}

// [PRF-007]
func TestPRF007_AFeatureWithoutDeclaredCriterionFailsTheGate(t *testing.T) {
	l := redRepo(t, "old")
	l.commit(files{"a/code.txt": "new\n"}, "feat(x): y")
	code, out := redGate(l, qualityGate)
	if code == 0 || !strings.Contains(out, "NO CRITERION") {
		t.Errorf("feat without Criteres: exit %d\n%s", code, out)
	}

	// With a declared criterion: red at the acceptance commit, then the feat commit turns it green.
	l = redRepo(t, "old")
	l.commit(files{"a/t.txt": "t\n"}, acceptanceABC1)
	l.commit(files{"a/code.txt": "new\n"}, "feat(x): y")
	code, out = redGate(l, qualityGate)
	if code != 0 {
		t.Errorf("feat with a declared criterion and a passed test: exit %d\n%s", code, out)
	}

	for _, subject := range []string{"fix(x): y", "chore(tooling): y"} {
		l := specRepo(t)
		l.commit(files{"a/f.txt": "f\n"}, subject)
		code, out, errOut := gatePass(l, qualityGate, junitOf("T1"))
		if code != 0 {
			t.Errorf("range with only %q: exit %d\n%s%s", subject, code, out, errOut)
		}
	}
}
