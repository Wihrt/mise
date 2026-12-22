package acceptance

import (
	"path/filepath"
	"strings"
	"testing"
)

// [FAB-023] a task is delivered once the agent committed something other than its tests.
func TestFAB023_DeliveredWhenSomethingBeyondTheTestsIsCommitted(t *testing.T) {
	r := fgRepo(t)
	write(t, filepath.Join(r.dir, ".git", "factory-current"), "alpha\n")
	r.commit(files{"acc.txt": "test"}, "test(alpha): acceptance")

	check := func(step string, wantCode int, wantWord string) {
		t.Helper()
		code, out := fgFactory(t, r, "delivered")
		if code != wantCode || !strings.HasPrefix(strings.TrimSpace(out), wantWord) {
			t.Errorf("%s: exit %d, output %q, want exit %d and output starting with %s", step, code, out, wantCode, wantWord)
		}
		if wantWord == "PENDING" && strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(out), "PENDING")) == "" {
			t.Errorf("%s: PENDING without a reason: %q", step, out)
		}
	}
	check("last commit is the acceptance commit", 1, "PENDING")
	r.commit(files{"code.txt": "code"}, "feat(alpha): livraison")
	check("after a feat commit", 0, "DELIVERED")
	r.write("code.txt", "modifié sans commit")
	check("with a modified file", 1, "PENDING")
}
