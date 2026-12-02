package git

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain"
)

func TestWorktreesLeavesOutAnOrphan(t *testing.T) {
	w, base := workspaceRepo(t)
	orphan := filepath.Join(base, "orphan")
	if out, err := execGit("-C", w.dir, "worktree", "add", "-q", "-b", "feat/o", orphan); err != nil {
		t.Fatal(out, err)
	}
	if err := os.RemoveAll(orphan); err != nil {
		t.Fatal(err)
	}
	trees, err := w.Worktrees()
	if err != nil || len(trees) != 1 || trees[0].Path != w.dir {
		t.Fatalf("trees %+v err %v", trees, err)
	}
}

func TestTipIsEmptyWithoutLocalBranch(t *testing.T) {
	w, _ := workspaceRepo(t)
	if _, err := w.Tip("feat/none"); !errors.Is(err, domain.ErrNoBranch) {
		t.Fatalf("err %v", err)
	}
	main, err := w.Tip("main")
	if err != nil || len(main) != 40 {
		t.Fatalf("tip %q err %v", main, err)
	}
}
