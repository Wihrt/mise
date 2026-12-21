package acceptance

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// [OCB-020]
func TestOCB020_ACommandSubmittedToConfirmationLaunchedByExecuteIsNotRun(t *testing.T) {
	_, worktree := worktreeRepo(t)
	code := `let o; try { o = await tools.shell({command:"kubectl --context prod delete ns x; touch asked-marker"}) } catch (e) { o = "ERR " + String(e) } return {o}`
	args, err := json.Marshal(map[string]string{"code": code})
	if err != nil {
		t.Fatal(err)
	}

	prov := runOpenCode(t, worktree, openCodePath(t), []step{{tool: "execute", args: string(args)}, {text: "done"}}, false)

	if exists(filepath.Join(worktree, "asked-marker")) {
		t.Errorf("the command submitted to confirmation ran: asked-marker exists")
	}
	var results [][]string
	var found bool
	for _, r := range prov.Requests() {
		tr := toolResults(r)
		results = append(results, tr)
		if strings.Contains(strings.Join(tr, "\n"), "Cluster write: kubectl delete on context 'prod'") {
			found = true
		}
	}
	if !found {
		t.Errorf("no request carries the guard's reason; tool results per request: %q", results)
	}
}
