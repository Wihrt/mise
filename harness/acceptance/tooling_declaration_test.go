package acceptance

import "testing"

const miseWithTest = "[tasks.\"test:go\"]\nrun = \"true\"\n[tasks.mutation]\nrun = \"true\"\n"

// goStack is a stack.toml for a Go project; entries is the [tests.*] part.
func goStack(entries, extra string) string {
	return "[project]\nlanguages = [\"go\"]\nlayout = \"single\"\n\n" + entries + extra
}

const (
	unitEntry         = "[tests.unit]\ntask = \"test:go\"\n"
	architectureEntry = "[tests.architecture]\ntask = \"test:go\"\n"
	acceptanceEntry   = "[tests.acceptance]\ntask = \"test:go\"\n"
	mutationEntry     = "[tests.mutation]\ntask = \"mutation\"\n"
)

func TestOUT001_RepoWithoutDeclarationIsNotTooled(t *testing.T) {
	dir := gitRepo(t, files{"README.md": "x\n"})

	code, out := tooling(t, dir)
	if !hasLine(out, "MISSING", "stack.toml") {
		t.Errorf("no MISSING line names stack.toml:\n%s", out)
	}
	ends(t, code, out, 1, "FAIL")
}

func TestOUT004_RemovingANeedFromTheDeclarationDoesNotPass(t *testing.T) {
	dir := gitRepo(t, files{
		"go.mod":     "module x\n",
		"mise.toml":  miseWithTest,
		"stack.toml": goStack(unitEntry+architectureEntry+acceptanceEntry, ""),
	})

	_, out := tooling(t, dir)
	if !requirementLine(out, "MISSING mutation:") {
		t.Errorf("no MISSING line is about the requirement mutation:\n%s", out)
	}
}

func TestOUT005_DeclarationContradictingTheRepoIsRefused(t *testing.T) {
	t.Run("go.mod with production code and no language", func(t *testing.T) {
		dir := gitRepo(t, files{
			"go.mod":          "module x\n",
			"cmd/app/main.go": "package main\n\nfunc main() {}\n",
			"stack.toml":      "[project]\nlanguages = []\nlayout = \"single\"\n",
		})

		code, out := tooling(t, dir)
		if !hasLine(out, "MISSING", "go.mod", "languages") {
			t.Errorf("no MISSING line names the go.mod / languages inconsistency:\n%s", out)
		}
		ends(t, code, out, 1, "FAIL")
	})
	t.Run("go.mod alone, for a chart test suite, is not Go code", func(t *testing.T) {
		dir := gitRepo(t, files{
			"go.mod":             "module x\n",
			"test/chart_test.go": "package test\n",
			"chart/Chart.yaml":   "apiVersion: v2\nname: x\nversion: 0.1.0\n",
			"stack.toml":         "[project]\nlanguages = []\nlayout = \"single\"\npackages = [\"helm\"]\n",
		})

		_, out := tooling(t, dir)
		if !requirementLine(out, "OK declaration") {
			t.Errorf("the declaration row is not OK:\n%s", out)
		}
		if hasLine(out, "MISSING", "go.mod", "languages") || hasLine(out, "MISSING", "declaration", "go") {
			t.Errorf("a line asks for go in languages:\n%s", out)
		}
	})
}

func TestOUT006_ExceptionIsVisibleAndOnlyForARequiredNeed(t *testing.T) {
	const reason = "bibliotheque a paquets racine"
	exception := "\n[exceptions]\narchitecture = \"" + reason + "\"\n"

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
			"stack.toml": "[project]\nlanguages = []\nlayout = \"single\"\n" + exception,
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

func TestOUT007_NeedIsFilledByAnyTool(t *testing.T) {
	build := func(tool string) (int, string) {
		dir := gitRepo(t, files{
			"go.mod":    "module x\n",
			"mise.toml": miseWithTest,
			"stack.toml": goStack("[tests.unit]\ntool = \""+tool+"\"\ntask = \"test:go\"\n"+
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
