package acceptance

import (
	"fmt"
	"path/filepath"
	"testing"
)

// reuseRepo is a repository whose `check` task writes the coverage report (an uncovered
// block, so that the verdict on it is FAIL) and whose `test` task touches <parent>/marker,
// outside the repository, if it is run.
func reuseRepo(t *testing.T) (*repo, string) {
	t.Helper()
	r := newRepo(t)
	r.wiring = files{}
	marker := filepath.Join(r.parent, "marker")
	toml := fmt.Sprintf("[tasks.check]\nrun = \"mkdir -p .tdd/cover; cp report.txt %s\"\n[tasks.test]\nrun = \"touch %s\"\n", covReport, marker)
	r.commit(merge(covFiles(false), files{
		"mise.toml":  toml,
		".gitignore": ".tdd/\n",
		"report.txt": profile(false, hit, miss, hit),
	}), "fixture")
	return r, marker
}

func reuseGate(t *testing.T, r *repo) (int, string) {
	t.Helper()
	code, out, errOut := runBoth(t, r.dir, nil, harness, "gate", "coverage", "--reuse-check", "--task", "test", "--coverage", covReport, "--repo", r.dir)
	return code, out + errOut
}

func TestCHK007_ReuseJudgesTheExistingReportWithoutRunningTheTask(t *testing.T) {
	r, marker := reuseRepo(t)
	if code, out := checkCmd(t, r, nil, "run"); code != 0 {
		t.Fatalf("check run: exit %d\n%s", code, out)
	}
	code, out := reuseGate(t, r)
	if exists(marker) {
		t.Errorf("the test task ran: %s exists", marker)
	}
	with(t, out, "UNCOVERED internal/app/app.go:6-7")
	ends(t, code, out, 1, "FAIL")
}

func TestCHK007_ReuseRefusesAProofThatDoesNotHoldForHead(t *testing.T) {
	r, _ := reuseRepo(t)
	if code, out := checkCmd(t, r, nil, "run"); code != 0 {
		t.Fatalf("check run: exit %d\n%s", code, out)
	}
	r.commit(files{"b.txt": "b\n"}, "after the proof")
	code, out := reuseGate(t, r)
	with(t, out, "ERROR: no valid check proof")
	if code != 2 {
		t.Errorf("exit %d, want 2:\n%s", code, out)
	}
}
