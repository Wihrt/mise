package acceptance

import "testing"

// Slug criteria-check: CRT-008. A throwaway repository tooled with the template task `check` holds a registry whose
// only entry is proved, and a citation of an unknown ID committed in a non-Markdown file.

// [CRT-008]
func TestCRT008_TheCriteriaControlRunsAtNormalAndInTheGateNotAtLite(t *testing.T) {
	l := levelRepo(t, "")
	l.sound()
	l.change(files{
		"TESTS.md":          crtRegistryHead + "## `docs/specs/abc.md`\n\n" + crtEntry("ABC-001", implBy("tests/abc_test.go")),
		"tests/abc_test.go": "// [ABC-001]\n",
		"notes/todo.txt":    "see [ABC-099]\n",
	})

	for _, level := range []string{"normal", qualityGate} {
		code, out := l.check(l.base, nil, level)
		if code == 0 {
			t.Errorf("check %s passed despite the orphan citation:\n%s", level, out)
		}
		with(t, out, "ABC-099")
	}

	code, out := l.check(l.base, nil, "lite")
	if code != 0 {
		t.Errorf("check lite failed, it did not run:\n%s", out)
	}
	without(t, out, "ABC-099")
}
