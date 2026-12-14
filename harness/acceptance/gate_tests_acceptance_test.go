package acceptance

import (
	"strings"
	"testing"
)

// Slug preuve: PRF-004. The repository of gateRepo gets a commit `test(x): acceptance` that adds a_test, then a
// later commit; `mise run check` runs at the `normal` level.

// [PRF-004]
func TestPRF004_AnAcceptanceTestTouchedByACodeCommitFailsThePass(t *testing.T) {
	const acceptance = "test(x): acceptance"
	cases := []struct {
		name    string
		subject string
		touch   bool
		pass    bool
	}{
		{"feat commit leaves a_test alone", "feat(x): y", false, true},
		{"feat commit modifies a_test", "feat(x): y", true, false},
		{"second acceptance commit modifies a_test", acceptance, true, true},
	}
	for _, c := range cases {
		l := gateRepo(t)
		l.commit(files{"a_test": "one\n"}, acceptance)
		change := files{"a/code.txt": "code\n"}
		if c.touch {
			change = files{"a_test": "two\n"}
		}
		l.commit(change, c.subject)
		code, out, errOut := gatePass(l, "normal", junitOnePassed)
		if c.pass && code != 0 {
			t.Errorf("%s: want success, got exit %d\n%s%s", c.name, code, out, errOut)
		}
		if !c.pass && (code == 0 || !strings.Contains(out+errOut, "ACCEPTANCE TOUCHED a_test")) {
			t.Errorf("%s: want failure naming ACCEPTANCE TOUCHED a_test, got exit %d\n%s%s", c.name, code, out, errOut)
		}
	}
}

// [PRF-004]
func TestPRF004_ADocsCommitMayTouchTESTSmdAfterTheAcceptanceCommit(t *testing.T) {
	l := gateRepo(t)
	l.commit(files{"a_test": "one\n", "TESTS.md": "one\n"}, "test(x): acceptance")
	l.commit(files{"TESTS.md": "two\n"}, "docs(x): y")
	code, out, errOut := gatePass(l, "normal", junitOnePassed)
	if code != 0 {
		t.Errorf("want success, got exit %d\n%s%s", code, out, errOut)
	}
	if strings.Contains(out+errOut, "ACCEPTANCE TOUCHED TESTS.md") {
		t.Errorf("output names ACCEPTANCE TOUCHED TESTS.md:\n%s%s", out, errOut)
	}
}
