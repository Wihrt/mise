package acceptance

import (
	"bytes"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// frVerb runs `qg factory <verb> --repo <repo>` with the given standard input.
func frVerb(t *testing.T, r *repo, stdin, verb string) (int, string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), qg, "factory", verb, "--repo", r.dir) //nolint:gosec // G204: the tests choose the command
	var out bytes.Buffer
	cmd.Dir, cmd.Stdout, cmd.Stderr, cmd.Env = r.dir, &out, &out, inheritedEnv()
	cmd.Stdin = strings.NewReader(stdin)
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0, out.String()
	case errors.As(err, &exit):
		return exit.ExitCode(), out.String()
	default:
		t.Fatalf("qg factory %s: %v", verb, err)
		return 0, ""
	}
}

// frTask returns a clone whose current task is the given slug.
func frTask(t *testing.T, slug string) *repo {
	t.Helper()
	r := fgRepo(t)
	write(t, filepath.Join(r.dir, ".git", "factory-current"), slug+"\n")
	return r
}

const (
	frKO = "Un test manque.\necart: il manque un test pour le cas vide\nREVUE KO\n"
	frOK = "Tout est conforme.\nREVUE OK\n"
)

// [FAB-026] the review's answer gives the verdict, and a refusal becomes the instruction.
func TestFAB026_VerdictAndFeedback(t *testing.T) {
	r := frTask(t, "alpha")

	code, out := frVerb(t, r, frKO, "review-verdict")
	if code != 1 || strings.TrimSpace(out) != "REJECTED 1" {
		t.Errorf("first verdict: exit %d, output %q, want exit 1 and REJECTED 1", code, out)
	}
	code, out = frVerb(t, r, "", "feedback")
	if code != 0 || !strings.Contains(out, "il manque un test pour le cas vide") {
		t.Errorf("feedback after the refusal: exit %d, output %q, want the refused answer with its gap", code, out)
	}

	code, out = frVerb(t, r, frOK, "review-verdict")
	if code != 0 || strings.TrimSpace(out) != "APPROVED" {
		t.Errorf("second verdict: exit %d, output %q, want exit 0 and APPROVED", code, out)
	}
	code, out = frVerb(t, r, "", "feedback")
	if code != 0 || strings.TrimSpace(out) != "NONE" {
		t.Errorf("feedback after the approval: exit %d, output %q, want NONE", code, out)
	}
}

// [FAB-027] an answer without a verdict is a refusal.
func TestFAB027_AnswerWithoutVerdictIsRefused(t *testing.T) {
	r := frTask(t, "alpha")
	code, out := frVerb(t, r, "J'ai lu le diff, tout me semble correct.\n", "review-verdict")
	if code != 1 || strings.TrimSpace(out) != "REJECTED 1" {
		t.Errorf("exit %d, output %q, want exit 1 and REJECTED 1", code, out)
	}
}

// [FAB-028] the third refusal of a task exhausts the budget.
func TestFAB028_ThirdRefusalExhaustsTheBudget(t *testing.T) {
	r := frTask(t, "alpha")
	for i := 0; i < 2; i++ {
		if code, out := frVerb(t, r, frKO, "review-verdict"); code != 1 {
			t.Fatalf("refusal %d: exit %d, want 1\n%s", i+1, code, out)
		}
	}
	code, out := frVerb(t, r, "", "review-budget")
	if code != 0 || strings.Join(strings.Fields(out), " ") != "REMAINING 1" {
		t.Errorf("after two refusals: exit %d, output %q, want exit 0 and REMAINING 1", code, out)
	}

	if code, out := frVerb(t, r, frKO, "review-verdict"); code != 1 {
		t.Fatalf("third refusal: exit %d, want 1\n%s", code, out)
	}
	code, out = frVerb(t, r, "", "review-budget")
	if code != 1 || strings.TrimSpace(out) != "EXHAUSTED" {
		t.Errorf("after three refusals: exit %d, output %q, want exit 1 and EXHAUSTED", code, out)
	}

	write(t, filepath.Join(r.dir, ".git", "factory-current"), "beta\n")
	code, out = frVerb(t, r, "", "review-budget")
	if code != 0 || !strings.HasPrefix(strings.TrimSpace(out), "REMAINING") {
		t.Errorf("for another task: exit %d, output %q, want exit 0 and REMAINING", code, out)
	}
}

// [FAB-029] the base of a task is the commit before its acceptance tests.
func TestFAB029_TaskBaseIsTheCommitBeforeItsAcceptanceTests(t *testing.T) {
	r := frTask(t, "beta")
	want := r.commit(files{"a.txt": "a"}, "feat(alpha): livraison")
	r.commit(files{"acc.txt": "t"}, "test(beta): acceptance")
	r.commit(files{"b.txt": "b"}, "feat(beta): livraison")
	r.commit(files{"acc2.txt": "t2"}, "test(beta): acceptance, retouche")

	code, out := frVerb(t, r, "", "task-base")
	if code != 0 || strings.TrimSpace(out) != want {
		t.Errorf("exit %d, output %q, want exit 0 and %s", code, out, want)
	}
}
