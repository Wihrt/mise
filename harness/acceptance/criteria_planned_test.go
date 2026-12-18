package acceptance

import "testing"

// Slug critere-prevu: PLN-001 to PLN-004. A criterion defined by a spec may be planned (`- Planned by:` names a
// tracked plan that names it) instead of proved.

const (
	plnSpec = "docs/superpowers/specs/s-design.md"
	plnPlan = "docs/superpowers/plans/p.md"
)

func plannedBy(path string) string { return "- Planned by: `" + path + "`" }

// plnRepo is a repository whose spec defines ABC-001 and whose TESTS.md carries the entry with the given extra lines.
func plnRepo(t *testing.T, planText string, extra files, entryLines ...string) string {
	t.Helper()
	base := files{
		plnSpec:    crtSpec("ABC-001"),
		plnPlan:    planText,
		"TESTS.md": crtRegistryHead + crtEntry("ABC-001", nil, entryLines...),
	}
	return gitRepo(t, merge(base, extra))
}

// [PLN-001]
func TestPLN001_CriterionPlannedByATrackedPlanThatNamesItPasses(t *testing.T) {
	dir := plnRepo(t, "# Plan\n\nTask 1 covers ABC-001.\n", nil, plannedBy(plnPlan))
	code, out := criteria(t, dir)
	crtWantExit(t, code, 0, out)
	if !naming(out, "PLANNED 1") {
		t.Errorf("no line PLANNED 1:\n%s", out)
	}
}

// [PLN-002]
func TestPLN002_PlannedByAFileThatIsNotATrackedPlanFails(t *testing.T) {
	plan := "# Plan\n\nABC-001\n"

	// Tracked, but outside a plans folder.
	dir := plnRepo(t, plan, files{"docs/notes.md": plan}, plannedBy("docs/notes.md"))
	code, out := criteria(t, dir)
	crtWantExit(t, code, 1, out)
	if !naming(out, "ABC-001", "docs/notes.md") {
		t.Errorf("no line names ABC-001 and docs/notes.md:\n%s", out)
	}

	// Under a plans folder, but not tracked.
	dir = plnRepo(t, plan, nil, plannedBy("docs/superpowers/plans/absent.md"))
	code, out = criteria(t, dir)
	crtWantExit(t, code, 1, out)
	if !naming(out, "ABC-001", "docs/superpowers/plans/absent.md") {
		t.Errorf("no line names ABC-001 and absent.md:\n%s", out)
	}
}

// [PLN-003]
func TestPLN003_PlanThatDoesNotNameTheCriterionDoesNotPlanIt(t *testing.T) {
	dir := plnRepo(t, "# Plan\n\nNothing here.\n", nil, plannedBy(plnPlan))
	code, out := criteria(t, dir)
	crtWantExit(t, code, 1, out)
	if !naming(out, "ABC-001", plnPlan) {
		t.Errorf("no line names ABC-001 and %s:\n%s", plnPlan, out)
	}
}

// [PLN-004]
func TestPLN004_CriterionBothProvedAndPlannedFails(t *testing.T) {
	dir := gitRepo(t, files{
		plnSpec:           crtSpec("ABC-001"),
		plnPlan:           "# Plan\n\nABC-001\n",
		"tests/a_test.go": "// [ABC-001]\n",
		"TESTS.md":        crtRegistryHead + crtEntry("ABC-001", implBy("tests/a_test.go"), plannedBy(plnPlan)),
	})
	code, out := criteria(t, dir)
	crtWantExit(t, code, 1, out)
	if !naming(out, "ABC-001") {
		t.Errorf("no line names ABC-001:\n%s", out)
	}
}
