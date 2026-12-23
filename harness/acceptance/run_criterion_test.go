package acceptance

import (
	"slices"
	"testing"
)

// Slug critere-du-diff: JUG-013. `qg run` on the throwaway repository of run_test.go, given a Go module. The range adds one
// production function and its asserting test, and declares no criterion: every other control of the fixture passes.

const (
	criterionFunction = "package a\n\n// Add adds two integers.\nfunc Add(x, y int) int {\n\treturn x + y\n}\n"
	criterionTest     = "package a\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 2) != 3 {\n\t\tt.Fatal(\"sum\")\n\t}\n}\n"
	// The refusal of the production file of the range, a whole line of the output.
	criterionRefusal = "NO CRITERION a/add.go"
)

// newCriterionRepo is the fixture of `qg run` whose base already is a Go module.
func newCriterionRepo(t *testing.T) *runRepo {
	t.Helper()
	l := newRunRepo(t, "new", gateMutationSuite)
	l.base = l.commit(files{"go.mod": "module fixture\n\ngo 1.24\n"}, "chore(x): module")
	return l
}

// [JUG-013]
func TestJUG013_ProductionCodeRequiresACriterion(t *testing.T) {
	added := files{"a/add.go": criterionFunction, "a/add_test.go": criterionTest}

	t.Run("a fix commit is refused", func(t *testing.T) {
		l := newCriterionRepo(t)
		l.commit(added, "fix(x): add two integers")

		code, out, all := l.gateRun(l.base)
		if !slices.Contains(lines(all), criterionRefusal) {
			t.Errorf("no line %q:\n%s", criterionRefusal, all)
		}
		if code == 0 {
			t.Errorf("exit 0 although no criterion is declared, last line %q:\n%s", last(out), all)
		}
	})

	// Not subtests: the next two cases are green before the code, and the gate refuses a passing subtest of the criterion.

	// Sans-critere removes the refusal.
	declared := newCriterionRepo(t)
	declared.commit(added, "fix(x): add two integers\n\nSans-critere: no behaviour to accept")

	code, out, all := declared.gateRun(declared.base)
	if slices.Contains(lines(all), criterionRefusal) {
		t.Errorf("Sans-critere removes the refusal: %q although the absence of criterion is declared:\n%s", criterionRefusal, all)
	}
	// The gate did reach its verdict, and no other control of this range is red.
	if code != 0 || last(out) != "PASS" {
		t.Errorf("Sans-critere removes the refusal: exit %d, last line %q; want 0, %q:\n%s", code, last(out), "PASS", out)
	}

	// A documentation range is not refused.
	docs := newCriterionRepo(t)
	docs.commit(files{"docs/guide.md": "# Guide\n\nRun the gate before a merge request.\n"}, "docs(x): guide")

	code, out, _ = docs.gateRun(docs.base)
	if code != 0 || last(out) != "PASS" {
		t.Errorf("a documentation range is not refused: exit %d, last line %q; want 0, %q:\n%s", code, last(out), "PASS", out)
	}
}
