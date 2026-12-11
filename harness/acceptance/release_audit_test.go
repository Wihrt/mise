package acceptance

import (
	"strings"
	"testing"
)

const harnessKey = "github:Wihrt/mise"

// [REL-005]
func TestREL005_ChartRepoWithoutHarnessFailsTheAudit(t *testing.T) {
	dir := tooledRepo(t, "chart")
	mutate(t, dir, func(dir string) { editMise(t, dir, "\""+harnessKey+"\" = \"0.1.0\"\n", "") })

	code, out := tooling(t, dir)
	if !hasLine(out, "MISSING", harnessKey) {
		t.Errorf("no MISSING line names %s:\n%s", harnessKey, out)
	}
	ends(t, code, out, 1, "FAIL")
}

// [REL-006]
func TestREL006_DeclaredHarnessIsNoLongerRequested(t *testing.T) {
	dir := tooledRepo(t, "chart")

	_, out := tooling(t, dir)
	for _, l := range lines(out) {
		if strings.Contains(l, harnessKey) {
			t.Errorf("a line names %s: %s\n%s", harnessKey, l, out)
		}
	}
}
