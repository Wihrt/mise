package acceptance

import (
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// openCodePath is the PATH of an OpenCode run that uses the harness under test.
func openCodePath(t *testing.T) []string {
	t.Helper()
	opencode, err := exec.LookPath("opencode")
	if err != nil {
		t.Fatalf("opencode not found on PATH: %v", err)
	}
	return []string{harnessDir(t), filepath.Dir(opencode), "/usr/bin", "/bin"}
}

// [OCB-018]
func TestOCB018_ARefusedCommandLaunchedByExecuteIsNotRun(t *testing.T) {
	_, worktree := worktreeRepo(t)
	headBefore := strings.TrimSpace(runGit(t, worktree, "rev-parse", "HEAD"))
	code := `let o; try { o = await tools.shell({command:"git commit --allow-empty --no-verify -m refused"}) } catch (e) { o = "ERR " + String(e) } return {o}`
	args, err := json.Marshal(map[string]string{"code": code})
	if err != nil {
		t.Fatal(err)
	}

	prov := runOpenCode(t, worktree, openCodePath(t), []step{{tool: "execute", args: string(args)}, {text: "done"}}, true)

	if got := strings.TrimSpace(runGit(t, worktree, "rev-parse", "HEAD")); got != headBefore {
		t.Errorf("the refused commit ran: HEAD %s, was %s", got, headBefore)
	}
	var results [][]string
	var found bool
	for _, r := range prov.Requests() {
		tr := toolResults(r)
		results = append(results, tr)
		if strings.Contains(strings.Join(tr, "\n"), "Bypassing git hooks is refused") {
			found = true
		}
	}
	if !found {
		t.Errorf("no request carries the guard's reason; tool results per request: %q", results)
	}
}

// [OCB-019]
func TestOCB019_ACommandSubmittedToConfirmationGoesThroughOpenCodePermission(t *testing.T) {
	_, worktree := worktreeRepo(t)

	prov := runOpenCode(t, worktree, openCodePath(t), []step{
		{shell: "kubectl --context prod delete ns x; touch asked-marker"},
		{text: "done"},
	}, false)

	if exists(filepath.Join(worktree, "asked-marker")) {
		t.Errorf("the command submitted to confirmation ran: asked-marker exists")
	}
	var results [][]string
	var rejected bool
	for _, r := range prov.Requests() {
		tr := toolResults(r)
		results = append(results, tr)
		if strings.Contains(strings.Join(tr, "\n"), "permission.rejected") {
			rejected = true
		}
	}
	if !rejected {
		t.Errorf("no tool result carries a permission rejection; tool results per request: %q", results)
	}
}
