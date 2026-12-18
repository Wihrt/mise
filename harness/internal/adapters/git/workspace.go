package git

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/Wihrt/mise/harness/internal/domain"
)

// Workspace is the clone seen as what the cleanup tidies: worktrees, branches, origin.
type Workspace struct {
	*Clone
	types FileTypes
}

// FileTypes tells the type of a file.
type FileTypes interface {
	IsCharDevice(path string) bool
}

// NewWorkspace builds the adapter for the clone at dir.
func NewWorkspace(dir string, types FileTypes) *Workspace {
	return &Workspace{Clone: NewClone(dir), types: types}
}

// Fetch updates the remote branches, and forgets those origin no longer has.
func (w *Workspace) Fetch() error {
	_, err := w.git(5*time.Minute, "fetch", "--quiet", "--prune", "origin")
	return err
}

// Worktrees lists the worktrees; the first one is the main one. A worktree whose directory is gone
// (prunable) is left out: there is nothing to remove nor to read in it.
func (w *Workspace) Worktrees() ([]domain.Worktree, error) {
	out, err := w.git(10*time.Second, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	var trees []domain.Worktree
	for block := range strings.SplitSeq(out, "\n\n") {
		var t domain.Worktree
		prunable := false
		for line := range strings.SplitSeq(block, "\n") {
			switch key, value, _ := strings.Cut(line, " "); key {
			case "worktree":
				t.Path = value
			case "branch":
				t.Branch = strings.TrimPrefix(value, "refs/heads/")
			case "prunable":
				prunable = true
			}
		}
		if prunable {
			continue
		}
		status, err := NewClone(t.Path).gitRaw(time.Minute, "status", "--porcelain", "-uall")
		if err != nil {
			return nil, err
		}
		dirty := domain.DirtyPaths(status, func(path string) bool { return w.types.IsCharDevice(filepath.Join(t.Path, path)) })
		t.Main, t.Dirty = len(trees) == 0, len(dirty) > 0
		trees = append(trees, t)
	}
	return trees, nil
}

// Branches lists the local branches.
func (w *Workspace) Branches() ([]string, error) {
	out, err := w.git(10*time.Second, "for-each-ref", "--format=%(refname:short)", "refs/heads")
	if err != nil {
		return nil, err
	}
	return strings.Fields(out), nil
}

// Remote is the commit of a branch of origin, and whether origin has it.
func (w *Workspace) Remote(branch string) (string, bool, error) {
	out, err := w.git(10*time.Second, "for-each-ref", "--format=%(objectname)", "refs/remotes/origin/"+branch)
	return out, out != "", err
}

// Tip is the commit of a local branch.
func (w *Workspace) Tip(branch string) (string, error) {
	tip, err := w.git(10*time.Second, "for-each-ref", "--format=%(objectname)", "refs/heads/"+branch)
	if err == nil && tip == "" {
		return "", domain.ErrNoBranch
	}
	return tip, err
}

// RemoveWorktree removes a worktree, refusing when it holds changes.
func (w *Workspace) RemoveWorktree(path string) error {
	_, err := w.git(time.Minute, "worktree", "remove", path)
	return err
}

// DeleteBranch deletes a local branch, merged or not.
func (w *Workspace) DeleteBranch(branch string) error {
	_, err := w.git(10*time.Second, "branch", "-D", branch)
	return err
}

// DeleteRemote deletes a branch of origin.
func (w *Workspace) DeleteRemote(branch string) error {
	_, err := w.git(5*time.Minute, "push", "--quiet", "origin", "--delete", branch)
	return err
}
