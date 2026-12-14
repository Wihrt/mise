package acceptance

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// Slug monorepo-tooling: MNR-004. The template tree of claude/skills/repo-tooling/templates is assembled
// into a throwaway monorepo: monorepo.toml at the root, a Go service in services/a, a Python service in services/b. `mise run check` is run at the root against CHECK_BASE.

const (
	monoGoUnit = unitBase + "\nfunc TestDouble(t *testing.T) {\n\tif Double(2) != 6 {\n\t\tt.Fatal(\"double\")\n\t}\n}\n"
	monoGoBare = unitBase + "\nfunc TestDouble(t *testing.T) {\n\tDouble(2)\n}\n"
	monoPyUnit = "from demo.calc import double, name\n\n\ndef test_name():\n    assert name() == \"calc\"\n" +
		"\n\ndef test_double():\n    assert double(2) == 6\n"
	monoPyBare = "from demo.calc import double, name\n\n\ndef test_name():\n    assert name() == \"calc\"\n" +
		"\n\ndef test_double():\n    double(2)\n"
)

func monoTemplate(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "claude", "skills", "repo-tooling", "templates", name))
	if err != nil {
		t.Fatalf("fragment %s: %v", name, err)
	}
	return string(b)
}

// monoServiceCheck gives a service the check it had before the levels: lint, test, mutation. `mise run --affected`
// selects nothing under a monorepo root (spec 2026-12-09, open question 1), so the levels of mise-tasks/check would
// pass a service without running a suite; until they are wired for a monorepo, a service defines its own check.
func monoServiceCheck(t *testing.T, dir string) {
	t.Helper()
	if err := os.Remove(filepath.Join(dir, "mise-tasks", "check")); err != nil {
		t.Fatal(err)
	}
	mergeMise(t, dir, "[tasks.check]\ndescription = \"lint, test and mutation\"\nrun = [{ tasks = [\"lint\", \"test\"] }, { task = \"mutation\" }]\n")
}

// monoGoService assembles dir as a Go service of the template tree (mutation and go parts) with the go pin
// of this repository and the gotestsum pin its test task needs.
func monoGoService(t *testing.T, dir string) {
	t.Helper()
	goMise(t, dir)
	mergeMise(t, dir, "[tools]\ngotestsum = \"1.13.0\"\n")
	monoServiceCheck(t, dir)
}

// monoPyService assembles dir as a Python service of the template tree (mutation and py parts, package src/demo).
func monoPyService(t *testing.T, dir string) {
	t.Helper()
	pyMise(t, dir)
	monoServiceCheck(t, dir)
}

// monorepoCheck builds a monorepo whose first commit is CHECK_BASE, adds a Double function to the Go
// service and a double function to the Python service in a second commit, with the given unit tests, and
// runs `mise run check` at the root.
func monorepoCheck(t *testing.T, goUnit, pyUnitTest string) (int, string) {
	t.Helper()
	_, c, o := monorepoCheckIn(t, goUnit, pyUnitTest)
	return c, o
}

// monorepoCheckIn is monorepoCheck that also returns the root directory of the monorepo.
func monorepoCheckIn(t *testing.T, goUnit, pyUnitTest string) (string, int, string) {
	t.Helper()
	root := monoTemplate(t, "monorepo.toml")
	roots := regexp.MustCompile(`(?m)^(\s*config_roots\s*=\s*)\[[^\]]*\]`)
	if !roots.MatchString(root) {
		t.Fatal("monorepo.toml declares no config_roots")
	}
	root = roots.ReplaceAllString(root, `${1}["services/a", "services/b"]`)

	r := newRepo(t)
	r.write("mise.toml", root)
	r.write("mise-tasks/setup", monoTemplate(t, "mise-tasks/setup"))
	r.write(".gitignore", pyIgnore)
	monoGoService(t, filepath.Join(r.dir, "services", "a"))
	r.write("services/a/.pre-commit-config.yaml", monoTemplate(t, "pre-commit-config.service.yaml"))
	r.write("services/a/go.mod", goMod)
	r.write("services/a/calc.go", calcBase)
	r.write("services/a/calc_test.go", unitBase)
	monoPyService(t, filepath.Join(r.dir, "services", "b"))
	r.write("services/b/.pre-commit-config.yaml", monoTemplate(t, "pre-commit-config.service.yaml"))
	r.write("services/b/pyproject.toml", pyProject)
	r.write("services/b/src/demo/__init__.py", "")
	r.write("services/b/src/demo/calc.py", pyBase)
	r.write("services/b/tests/unit/test_calc.py", pyUnit)
	r.sh("git", "add", "-A")
	r.sh("git", "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "base")
	base := r.sh("git", "rev-parse", "HEAD")
	r.write("services/a/calc.go", calcDbl)
	r.write("services/a/calc_test.go", goUnit)
	r.write("services/b/src/demo/calc.py", pyDouble)
	r.write("services/b/tests/unit/test_calc.py", pyUnitTest)
	r.sh("git", "add", "-A")
	r.sh("git", "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "change")
	c, o, e := runBoth(t, r.dir, []string{"PATH=" + filepath.Dir(harness) + string(os.PathListSeparator) + os.Getenv("PATH"), "CHECK_BASE=" + base}, "mise", "run", "check")
	return r.dir, c, o + e
}

// [MNR-004]
func TestMNR004_CheckedResultsSucceed(t *testing.T) {
	code, out := monorepoCheck(t, monoGoUnit, monoPyUnit)
	if code != 0 {
		t.Errorf("check failed although both services' unit tests check their results (exit %d):\n%s", code, out)
	}
}

// [MNR-004]
func TestMNR004_PythonUncheckedResultFails(t *testing.T) {
	code, out := monorepoCheck(t, monoGoUnit, monoPyBare)
	if code == 0 {
		t.Errorf("check succeeded although the Python unit test does not check the result:\n%s", out)
	}
}

// [MNR-004]
func TestMNR004_GoUncheckedResultFails(t *testing.T) {
	code, out := monorepoCheck(t, monoGoBare, monoPyUnit)
	if code == 0 {
		t.Errorf("check succeeded although the Go unit test does not check the result:\n%s", out)
	}
}
