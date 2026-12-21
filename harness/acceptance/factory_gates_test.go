package acceptance

import (
	"path/filepath"
	"strings"
	"testing"
)

const fgPlanPath = "docs/superpowers/plans/2026-12-21-essai.md"

// fgRepo returns a clone prepared as factory:prepare leaves it: the base
// commit, and factory.spec, factory.base and factory.tree in the git config.
// The plan is added by the caller on top of the base.
func fgRepo(t *testing.T) *repo {
	t.Helper()
	r := newRepo(t)
	base := r.commit(files{"README.md": "base"}, "chore: base")
	r.sh("git", "config", "factory.spec", "docs/superpowers/specs/2026-12-21-essai-design.md")
	r.sh("git", "config", "factory.base", base)
	r.sh("git", "config", "factory.tree", r.sh("git", "rev-parse", "HEAD^{tree}"))
	return r
}

func fgFactory(t *testing.T, r *repo, verb string) (int, string) {
	t.Helper()
	return run(t, r.dir, nil, qg, "factory", verb, "--repo", r.dir)
}

// [FAB-016] an unreadable plan is not ready; a readable one names its file.
func TestFAB016_PlanReady(t *testing.T) {
	r := fgRepo(t)
	r.commit(files{fgPlanPath: "# Plan\n\n### Task 1: sans slug\n\ntexte\n"}, "docs: plan")
	code, out := fgFactory(t, r, "plan-ready")
	if code != 2 {
		t.Errorf("exit %d, want 2:\n%s", code, out)
	}
	if !strings.Contains(out, "sans slug") {
		t.Errorf("output does not name the task:\n%s", out)
	}
	r.commit(files{fgPlanPath: nxtPlan("alpha")}, "docs: plan avec slug")
	code, out = fgFactory(t, r, "plan-ready")
	if code != 0 {
		t.Errorf("exit %d, want 0:\n%s", code, out)
	}
	if !strings.Contains(out, "2026-12-21-essai.md") {
		t.Errorf("output does not name the plan file:\n%s", out)
	}
}

// [FAB-017] next names the second task and stores its slug in .git/factory-current.
func TestFAB017_NextNamesAndStoresSlug(t *testing.T) {
	r := fgRepo(t)
	r.commit(files{fgPlanPath: nxtPlan("alpha", "beta")}, "docs: plan")
	r.commit(files{"a.txt": "a"}, "feat(alpha): livraison")
	code, out := fgFactory(t, r, "next")
	if code != 0 {
		t.Errorf("exit %d, want 0:\n%s", code, out)
	}
	if !strings.Contains(out, "beta") || strings.Contains(out, "alpha") {
		t.Errorf("output does not name beta alone:\n%s", out)
	}
	if got := strings.TrimSpace(read(t, filepath.Join(r.dir, ".git", "factory-current"))); got != "beta" {
		t.Errorf(".git/factory-current = %q, want beta", got)
	}
}

// [FAB-018] done tells a remaining task, then completion, and an error is not completion.
func TestFAB018_DoneDistinguishesErrorFromCompletion(t *testing.T) {
	r := fgRepo(t)
	r.commit(files{fgPlanPath: nxtPlan("alpha", "beta")}, "docs: plan")
	r.commit(files{"a.txt": "a"}, "feat(alpha): livraison")
	code, out := fgFactory(t, r, "done")
	if code != 1 {
		t.Errorf("remaining: exit %d, want 1:\n%s", code, out)
	}
	if !strings.Contains(out, "beta") {
		t.Errorf("remaining: output does not name beta:\n%s", out)
	}
	r.commit(files{"b.txt": "b"}, "feat(beta): livraison")
	if code, out = fgFactory(t, r, "done"); code != 0 {
		t.Errorf("delivered: exit %d, want 0:\n%s", code, out)
	}
	r.sh("git", "config", "factory.base", strings.Repeat("0", 40))
	if code, out = fgFactory(t, r, "done"); code != 2 {
		t.Errorf("unknown base: exit %d, want 2:\n%s", code, out)
	}
}

// [FAB-019] review-clean sees a modified tracked file and a commit, whether committed or not.
func TestFAB019_ReviewCleanSeesWrites(t *testing.T) {
	r := fgRepo(t)
	r.commit(files{fgPlanPath: nxtPlan("alpha")}, "docs: plan")
	tree := r.sh("git", "rev-parse", "HEAD^{tree}")
	r.sh("git", "config", "factory.tree", tree)
	if code, out := fgFactory(t, r, "review-clean"); code != 0 {
		t.Errorf("unchanged: exit %d, want 0:\n%s", code, out)
	}
	r.write("README.md", "modifié par la revue")
	if code, out := fgFactory(t, r, "review-clean"); code != 1 {
		t.Errorf("modified, uncommitted: exit %d, want 1:\n%s", code, out)
	}
	r.sh("git", "add", "-A")
	r.sh("git", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--no-verify", "-m", "chore: revue")
	if code, out := fgFactory(t, r, "review-clean"); code != 1 {
		t.Errorf("committed: exit %d, want 1:\n%s", code, out)
	}
}

// [FAB-020] the published branch carries the name of the spec.
func TestFAB020_BranchNamedAfterSpec(t *testing.T) {
	r := fgRepo(t)
	r.sh("git", "config", "factory.spec", "docs/superpowers/specs/2026-12-21-poc-fabro-design.md")
	code, out := fgFactory(t, r, "branch")
	if code != 0 {
		t.Errorf("exit %d, want 0:\n%s", code, out)
	}
	if got := strings.TrimSpace(out); got != "factory/poc-fabro" {
		t.Errorf("output %q, want factory/poc-fabro", got)
	}
}
