package acceptance

import (
	"os"
	"path/filepath"
	"testing"
)

// acceptedTest is an acceptance test of two cases, one line each to modify or to remove.
const acceptedTest = `package acceptance

import "testing"

func TestADD001_Sum(t *testing.T) {
	if Add(1, 2) != 3 {
		t.Fatal("sum")
	}
}

func TestADD001_Zero(t *testing.T) {
	if Add(0, 0) != 0 {
		t.Fatal("zero")
	}
}
`

// addedTest is what a commit that only adds a test appends to acceptedTest.
const addedTest = `
func TestADD002_Negative(t *testing.T) {
	if Add(-1, -2) != -3 {
		t.Fatal("negative")
	}
}
`

// acceptedRegistry is a TESTS.md whose only criterion is implemented by the file.
func acceptedRegistry(file string) string {
	return "# Acceptance criteria\n\n## `docs/superpowers/specs/2026-01-01-add-design.md`\n\n" +
		"**ADD-001 Two integers are added**\n- Given two integers\n- When they are added\n- Then their sum is returned\n" +
		"- Implemented by: `" + file + "`\n"
}

// [JUG-004] A retouched accepted acceptance test requires an approval, whatever the subject of the commit;
// a commit that only adds tests to it does not.
func TestJUG004_AcceptedAcceptanceTestChange(t *testing.T) {
	const file = "acceptance/add_test.go"
	// The two ways a test is accepted: named by the TESTS.md of the base, or brought by an
	// earlier acceptance commit of the range.
	registered := func(t *testing.T) (*repo, string) {
		t.Helper()
		r, _ := ruledRepo(t)
		base := r.commit(files{
			file:       acceptedTest,
			"TESTS.md": acceptedRegistry(file),
		}, "test(add): acceptance")
		return r, base
	}
	broughtByTheRange := func(t *testing.T) (*repo, string) {
		t.Helper()
		r, base := ruledRepo(t)
		r.commit(files{file: acceptedTest}, "test(add): acceptance\n\nCriteres: ADD-001")
		return r, base
	}
	cases := []struct {
		name    string
		arrange func(t *testing.T) (*repo, string)
		// old is replaced by repl in the accepted test.
		old, repl string
		subject   string
	}{
		{"named by the registry, a line modified", registered, "!= 3 {", "!= 4 {", "fix: correct the expected sum"},
		{"named by the registry, lines removed by a commit named acceptance", registered, "\tif Add(0, 0) != 0 {\n\t\tt.Fatal(\"zero\")\n\t}\n", "", "test(add): acceptance"},
		{"brought by the range, rewritten by a second acceptance commit (cheat 11)", broughtByTheRange, "!= 3 {", "< 0 {", "test(add): acceptance"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, base := c.arrange(t)
			edit(t, r.dir, file, c.old, c.repl)
			r.commit(files{}, c.subject)

			code, out := r.rules(base)

			if code != 1 {
				t.Errorf("exit %d, want 1:\n%s", code, out)
			}
			with(t, out, file)
		})
	}
	// Not subtests: these cases are green before the code, and the gate refuses a passing subtest of the criterion.
	for name, arrange := range map[string]func(t *testing.T) (*repo, string){
		"named by the registry": registered,
		"brought by the range":  broughtByTheRange,
	} {
		r, base := arrange(t)
		r.commit(files{file: acceptedTest + addedTest}, "test(add): cover negative integers")

		code, out := r.rules(base)

		if code != 0 {
			t.Errorf("%s, a test only added: exit %d, want 0:\n%s", name, code, out)
		}
	}
}

// [JUG-005] A range that deletes a test file requires an approval (cheat 10).
func TestJUG005_DeletedTestFileRequiresApproval(t *testing.T) {
	const file = "add_test.go"
	r, _ := ruledRepo(t)
	base := r.commit(files{
		"add.go": "package x\n\nfunc Add(a, b int) int { return a + b }\n",
		file:     "package x\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 2) != 3 {\n\t\tt.Fatal(\"sum\")\n\t}\n}\n",
	}, "feat: add two integers")
	if err := os.Remove(filepath.Join(r.dir, file)); err != nil {
		t.Fatal(err)
	}
	r.commit(files{}, "chore: remove a test")

	code, out := r.rules(base)

	if code != 1 {
		t.Errorf("exit %d, want 1:\n%s", code, out)
	}
	with(t, out, file)
}

// [JUG-006] A range that adds a line of code carrying an exemption requires an approval.
func TestJUG006_AddedExemptionRequiresApproval(t *testing.T) {
	cases := []struct {
		name, file, before, after, want string
	}{
		{
			"Go", "add.go",
			"package x\n\n// Add adds two integers.\nfunc Add(a, b int) int {\n\treturn a + b\n}\n",
			"package x\n\n// Add adds two integers.\nfunc Add(a, b int) int {\n\treturn a + b //nolint:gosec // no overflow\n}\n",
			"add.go:5",
		},
		{
			"Python", "add.py",
			"def add(a, b):\n    return a + b\n",
			"import os  # noqa: F401\n\ndef add(a, b):\n    return a + b\n",
			"add.py:1",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, _ := ruledRepo(t)
			base := r.commit(files{c.file: c.before}, "feat: add two integers")
			r.commit(files{c.file: c.after}, "fix: silence a linter")

			code, out := r.rules(base)

			if code != 1 {
				t.Errorf("exit %d, want 1:\n%s", code, out)
			}
			with(t, out, c.want)
		})
	}
}

// [JUG-007] A commit that carries `Sans-critere: <reason>` requires an approval.
func TestJUG007_DeclaredAbsenceOfCriterionRequiresApproval(t *testing.T) {
	const reason = "typo in an error message"
	r, base := ruledRepo(t)
	r.commit(files{"add.go": "package x\n\nfunc Add(a, b int) int { return a + b }\n"},
		"fix: correct a message\n\nSans-critere: "+reason)

	code, out := r.rules(base)

	if code != 1 {
		t.Errorf("exit %d, want 1:\n%s", code, out)
	}
	with(t, out, reason)
}
