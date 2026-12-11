package acceptance

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// Slug gremlins-080: GRM-006. A fake gremlins writes a given report to its -o path, then exits
// with a given code; the Go template task `mutation:go` runs it on a diff.

func fakeGremlinsTask(t *testing.T, report string, exit int) (int, string) {
	t.Helper()
	spy := t.TempDir()
	script := "#!/usr/bin/env bash\n" +
		"while [ $# -gt 0 ]; do\n" +
		"  if [ \"$1\" = \"-o\" ]; then out=$2; fi\n" +
		"  shift\n" +
		"done\n" +
		"[ -n \"$out\" ] && cp '" + report + "' \"$out\"\n" +
		"exit " + strconv.Itoa(exit) + "\n"
	if err := os.WriteFile(filepath.Join(spy, "gremlins"), []byte(script), 0o755); err != nil { //nolint:gosec // G306: test executable
		t.Fatal(err)
	}
	harnessDir := filepath.Dir(harness)

	r := newRepo(t)
	goMise(t, r.dir)
	r.write("mise.local.toml", "[env]\n_.path = [\""+spy+"\", \""+harnessDir+"\"]\n")
	r.write("go.mod", goMod)
	r.write("calc.go", condBase)
	r.write("calc_test.go", unitBase)
	r.write(".gitignore", ".tdd\nmise.local.toml\n")
	r.sh("git", "add", "-A")
	r.sh("git", "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "base")
	base := r.sh("git", "rev-parse", "HEAD")
	r.write("calc.go", condPos)
	r.write("calc_test.go", condTest)
	r.sh("git", "add", "-A")
	r.sh("git", "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "change")
	code, out, errOut := runBoth(t, r.dir, []string{"CHECK_BASE=" + base}, "mise", "run", "mutation:go")
	t.Logf("stderr:\n%s", errOut)
	return code, out
}

// [GRM-006]
// condPos puts Pos on line 5 of calc.go.
func TestGRM006_NoVerdictCodeLetsTheGateJudge(t *testing.T) {
	t.Run("only NOT VIABLE on a changed line passes", func(t *testing.T) {
		report := gremlinsReport(t, mutant{"calc.go", "ARITHMETIC_BASE", "NOT VIABLE", 5})
		code, out := fakeGremlinsTask(t, report, 19)
		ends(t, code, out, 0, "PASS")
	})
	t.Run("TIMED OUT on a changed line fails", func(t *testing.T) {
		report := gremlinsReport(t, mutant{"calc.go", "CONDITIONALS_BOUNDARY", "TIMED OUT", 5})
		code, out := fakeGremlinsTask(t, report, 19)
		ends(t, code, out, 1, "FAIL")
	})
	t.Run("another non-zero code fails the task", func(t *testing.T) {
		report := gremlinsReport(t, mutant{"calc.go", "ARITHMETIC_BASE", "NOT VIABLE", 5})
		code, out := fakeGremlinsTask(t, report, 11)
		if code == 0 {
			t.Errorf("exit 0, want non-zero\n%s", out)
		}
	})
}
