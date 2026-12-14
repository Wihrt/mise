package acceptance

import "testing"

const miseWithTest = "[tasks.\"test:go\"]\nrun = \"true\"\n[tasks.mutation]\nrun = \"true\"\n"

// goStack is a stack.toml for a Go project; entries is the [tests.*] part.
func goStack(entries, extra string) string {
	return "[project]\ntools = [\"go\"]\nlayout = \"single\"\n\n" + entries + extra
}

const (
	unitEntry         = "[tests.go.unit]\ntask = \"test:go\"\n"
	architectureEntry = "[tests.go.architecture]\ntask = \"test:go\"\n"
	acceptanceEntry   = "[tests.go.acceptance]\ntask = \"test:go\"\n"
	mutationEntry     = "[tests.go.mutation]\ntask = \"mutation\"\n"
)

// [OUT-001]
func TestOUT001_RepoWithoutDeclarationIsNotTooled(t *testing.T) {
	dir := gitRepo(t, files{"README.md": "x\n"})

	code, out := tooling(t, dir)
	if !hasLine(out, "MISSING", "stack.toml") {
		t.Errorf("no MISSING line names stack.toml:\n%s", out)
	}
	ends(t, code, out, 1, "FAIL")
}

// [OUT-004]
func TestOUT004_RemovingANeedFromTheDeclarationDoesNotPass(t *testing.T) {
	dir := gitRepo(t, files{
		"go.mod":     "module x\n",
		"mise.toml":  miseWithTest,
		"stack.toml": goStack(unitEntry+architectureEntry+acceptanceEntry, ""),
	})

	_, out := tooling(t, dir)
	if !requirementLine(out, "MISSING go/mutation:") {
		t.Errorf("no MISSING line is about the requirement mutation:\n%s", out)
	}
}

// [OUT-005]
func TestOUT005_DeclarationContradictingTheRepoIsRefused(t *testing.T) {
	dir := gitRepo(t, files{
		"go.mod":        "module x\n",
		"internal/a.go": "package a\n",
		"stack.toml":    "[project]\ntools = []\nlayout = \"single\"\n",
	})

	code, out := tooling(t, dir)
	if !hasLine(out, "MISSING", "go.mod", "tools") {
		t.Errorf("no MISSING line names the go.mod / tools inconsistency:\n%s", out)
	}
	ends(t, code, out, 1, "FAIL")
}

// [OUT-006]
func TestOUT006_ExceptionIsVisibleAndOnlyForARequiredNeed(t *testing.T) {
	const reason = "bibliotheque a paquets racine"
	exception := "\n[exceptions.go]\narchitecture = \"" + reason + "\"\n"

	t.Run("required need is accepted with its reason", func(t *testing.T) {
		dir := gitRepo(t, files{
			"go.mod":     "module x\n",
			"mise.toml":  miseWithTest,
			"stack.toml": goStack(unitEntry+acceptanceEntry+mutationEntry, exception),
		})

		_, out := tooling(t, dir)
		if !hasLine(out, "ACCEPTED", "architecture", reason) {
			t.Errorf("no ACCEPTED line carries architecture and its reason:\n%s", out)
		}
		if hasLine(out, "MISSING", "architecture") {
			t.Errorf("a MISSING line names architecture:\n%s", out)
		}
	})

	t.Run("stale exception in a repo without code is an error", func(t *testing.T) {
		dir := gitRepo(t, files{
			"stack.toml": "[project]\ntools = []\nlayout = \"single\"\n" + exception,
		})

		code, out := tooling(t, dir)
		if code != 2 {
			t.Errorf("exit = %d, want 2:\n%s", code, out)
		}
		if !hasLine(out, "ERROR", "architecture") {
			t.Errorf("no ERROR line names the stale exception architecture:\n%s", out)
		}
	})
}

// [OUT-007]
func TestOUT007_NeedIsFilledByAnyTool(t *testing.T) {
	build := func(tool string) (int, string) {
		dir := gitRepo(t, files{
			"go.mod":    "module x\n",
			"mise.toml": miseWithTest,
			"stack.toml": goStack("[tests.go.unit]\ntool = \""+tool+"\"\ntask = \"test:go\"\n"+
				architectureEntry+acceptanceEntry+mutationEntry, ""),
		})
		return tooling(t, dir)
	}

	codeA, outA := build("gotestsum")
	codeB, outB := build("autre-chose")
	if l := last(outA); l != "PASS" && l != "FAIL" {
		t.Errorf("last line %q, want PASS or FAIL:\n%s", l, outA)
	}
	if codeA != codeB || outA != outB {
		t.Errorf("outputs differ:\nexit %d:\n%s\nexit %d:\n%s", codeA, outA, codeB, outB)
	}
}

// run1 runs a command that must succeed in dir and returns its output.
func run1(t *testing.T, dir, name string, args ...string) string {
	t.Helper()
	code, out := run(t, dir, nil, name, args...)
	if code != 0 {
		t.Fatalf("%s %v: exit %d\n%s", name, args, code, out)
	}
	return out
}
