package acceptance

import (
	"strings"
	"testing"
)

// nxtPlan is a plan whose tasks carry the given slugs.
func nxtPlan(slugs ...string) string {
	s := "# Plan\n\n"
	for i, slug := range slugs {
		n := string(rune('1' + i))
		s += "### Task " + n + ": titre " + n + "\n\n**Slug** `" + slug + "`, préfixe `ABC`.\n\n"
	}
	return s
}

// nxtRepo returns a repository holding the plan on a base commit, and that base.
func nxtRepo(t *testing.T, plan string) (*repo, string) {
	t.Helper()
	r := newRepo(t)
	base := r.commit(files{"plan.md": plan}, "chore: base")
	return r, base
}

func nxtRun(t *testing.T, r *repo, base string) (int, string) {
	t.Helper()
	return run(t, r.dir, nil, qg, "plan", "next", "--plan", "plan.md", "--base", base, "--repo", r.dir)
}

// [FAB-004] plan next names the first task not delivered.
func TestFAB004_PlanNextNamesFirstUndelivered(t *testing.T) {
	r, base := nxtRepo(t, nxtPlan("alpha", "beta", "gamma"))
	r.commit(files{"a.txt": "a"}, "test(alpha): acceptance")
	r.commit(files{"b.txt": "b"}, "feat(alpha): livraison")
	code, out := nxtRun(t, r, base)
	if code != 0 {
		t.Errorf("exit %d, want 0:\n%s", code, out)
	}
	if !strings.Contains(out, "beta") {
		t.Errorf("output does not name beta:\n%s", out)
	}
	if strings.Contains(out, "alpha") || strings.Contains(out, "gamma") {
		t.Errorf("output names another task:\n%s", out)
	}
}

// [FAB-005] a task that has only acceptance commits (with or without clause) is not delivered.
func TestFAB005_AcceptanceOnlyIsNotDelivered(t *testing.T) {
	r, base := nxtRepo(t, nxtPlan("alpha", "beta"))
	r.commit(files{"a.txt": "a"}, "test(alpha): acceptance")
	r.commit(files{"a2.txt": "a2"}, "test(alpha): acceptance, clause")
	code, out := nxtRun(t, r, base)
	if code != 0 {
		t.Errorf("exit %d, want 0:\n%s", code, out)
	}
	if !strings.Contains(out, "alpha") {
		t.Errorf("output does not name alpha:\n%s", out)
	}
}

// [FAB-006] plan next says nothing remains when every task is delivered.
func TestFAB006_PlanNextDone(t *testing.T) {
	r, base := nxtRepo(t, nxtPlan("alpha", "beta"))
	r.commit(files{"a.txt": "a"}, "feat(alpha): livraison")
	r.commit(files{"b.txt": "b"}, "fix(beta): livraison")
	code, out := nxtRun(t, r, base)
	if code != 1 {
		t.Errorf("exit %d, want 1:\n%s", code, out)
	}
}
