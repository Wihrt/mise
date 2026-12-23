package acceptance

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// checkRepo is a clean repository whose `quality-gate` task runs script. The task also touches
// <parent>/marker, outside the repository, so that a test can tell whether it ran.
func checkRepo(t *testing.T, script string) (*repo, string) {
	t.Helper()
	r := newRepo(t)
	r.wiring = files{}
	marker := filepath.Join(r.parent, "marker")
	toml := fmt.Sprintf("[tasks.quality-gate]\nrun = \"touch %s; echo known last line; %s\"\n", marker, script)
	r.commit(files{"mise.toml": toml, ".gitignore": ".tdd/\n", "a.txt": "a\n"}, "fixture")
	return r, marker
}

func checkCmd(t *testing.T, r *repo, env []string, args ...string) (int, string) {
	t.Helper()
	code, out, errOut := runBoth(t, r.dir, env, harness, append([]string{"check"}, args...)...)
	return code, out + errOut
}

// [CHK-001]
func TestCHK001_ValidProofPasses(t *testing.T) {
	r, _ := checkRepo(t, "exit 0")
	code, out := checkCmd(t, r, nil, "run")
	if code != 0 || !strings.HasPrefix(last(out), "PROOF") {
		t.Errorf("run: exit %d, last %q, want 0 and PROOF...\n%s", code, last(out), out)
	}
	code, out = checkCmd(t, r, nil, "verify")
	ends(t, code, out, 0, "PASS")
}

// [CHK-002]
func TestCHK002_ProofOfAnotherCommitIsRefused(t *testing.T) {
	r, _ := checkRepo(t, "exit 0")
	checkCmd(t, r, nil, "run")
	r.commit(files{"b.txt": "b\n"}, "next")
	code, out := checkCmd(t, r, nil, "verify")
	with(t, out, "STALE")
	ends(t, code, out, 1, "FAIL")
}

// [CHK-003]
func TestCHK003_FailingCheckProvesNothing(t *testing.T) {
	r, _ := checkRepo(t, "exit 3")
	code, out := checkCmd(t, r, nil, "run")
	if code != 3 {
		t.Errorf("run: exit %d, want 3\n%s", code, out)
	}
	code, out = checkCmd(t, r, nil, "verify")
	with(t, out, "CHECK FAILED")
	ends(t, code, out, 1, "FAIL")
}

// [CHK-004]
func TestCHK004_DirtyTreeGivesNoProofAndInvalidatesOne(t *testing.T) {
	r, marker := checkRepo(t, "exit 0")
	r.write("a.txt", "changed\n")
	code, out := checkCmd(t, r, nil, "run")
	with(t, out, "DIRTY")
	ends(t, code, out, 1, "FAIL")
	if exists(marker) {
		t.Errorf("mise run quality-gate was launched on a dirty tree")
	}

	r2, _ := checkRepo(t, "exit 0")
	if code, out := checkCmd(t, r2, nil, "run"); code != 0 {
		t.Fatalf("run: exit %d\n%s", code, out)
	}
	r2.write("a.txt", "changed\n")
	code, out = checkCmd(t, r2, nil, "verify")
	with(t, out, "DIRTY")
	ends(t, code, out, 1, "FAIL")
}

// [CHK-005]
func TestCHK005_ProofOfAnotherBaseIsRefused(t *testing.T) {
	r, _ := checkRepo(t, "exit 0")
	if code, out := checkCmd(t, r, []string{"CHECK_BASE=a"}, "run"); code != 0 {
		t.Fatalf("run: exit %d\n%s", code, out)
	}
	code, out := checkCmd(t, r, nil, "verify", "--mutation-base", "b")
	with(t, out, "BASE")
	ends(t, code, out, 1, "FAIL")
}

// [CHK-008]
func TestCHK008_DirectoryOutsideGitGivesAnErrorNotAPanic(t *testing.T) {
	dir := t.TempDir()
	code, out, errOut := runBoth(t, dir, nil, harness, "check", "run", "--repo", dir)
	out += errOut
	with(t, out, "ERROR:")
	without(t, out, "panic")
	ends(t, code, out, 2, "FAIL")
}

// [CHK-010]
func TestCHK010_ProofWithoutSHAGivesAnErrorNotAPanic(t *testing.T) {
	r, _ := checkRepo(t, "exit 0")
	r.write(".tdd/check-proof.json", "{}")
	code, out := checkCmd(t, r, nil, "verify")
	without(t, out, "panic")
	if (code != 1 && code != 2) || last(out) != "FAIL" {
		t.Errorf("exit %d, last line %q; want 1 or 2, FAIL:\n%s", code, last(out), out)
	}
}
