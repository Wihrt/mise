package app

import (
	"fmt"
	"io"

	"github.com/Wihrt/mise/harness/internal/domain"
)

// Worktree is one working tree of the clone.
type Worktree = domain.Worktree

// Workspace is the clone the cleanup tidies: its worktrees, branches and remote.
type Workspace interface {
	Fetch() error
	Worktrees() ([]Worktree, error)
	Branches() ([]string, error)
	// Remote is the commit of a branch of origin, and whether origin has it.
	Remote(branch string) (string, bool, error)
	RemoveWorktree(path string) error
	DeleteBranch(branch string) error
	DeleteRemote(branch string) error
}

// CleanupForge is what the cleanup asks of the forge.
type CleanupForge interface {
	// WasHead finds the latest request that came from a branch, in any state.
	WasHead(branch string) (domain.PullRequest, bool, error)
	// Default is the default branch of the repository.
	Default() (string, error)
}

// Cleanup removes the worktree, the branch and the remote branch of merged requests.
type Cleanup struct {
	forge CleanupForge
	ws    Workspace
	out   io.Writer
}

// NewCleanup builds the use case.
func NewCleanup(forge CleanupForge, ws Workspace, out io.Writer) *Cleanup {
	return &Cleanup{forge: forge, ws: ws, out: out}
}

// Run tidies the given branches, every local branch when none is given; true means PASS.
func (c *Cleanup) Run(branches []string) bool {
	ok, err := c.tidyAll(branches)
	if err != nil {
		_, _ = fmt.Fprintf(c.out, "FAIL %v\n", err)
		return false
	}
	if !ok {
		_, _ = fmt.Fprintln(c.out, "FAIL")
		return false
	}
	_, _ = fmt.Fprintln(c.out, "PASS")
	return true
}

func (c *Cleanup) tidyAll(branches []string) (bool, error) {
	if err := c.ws.Fetch(); err != nil {
		return false, err
	}
	def, err := c.forge.Default()
	if err != nil {
		return false, err
	}
	trees, err := c.ws.Worktrees()
	if err != nil {
		return false, err
	}
	if len(branches) == 0 {
		if branches, err = c.ws.Branches(); err != nil {
			return false, err
		}
	}
	ok := true
	for _, b := range branches {
		if err := c.tidy(b, def, trees); err != nil {
			_, _ = fmt.Fprintf(c.out, "FAIL %s: %v\n", b, err)
			ok = false
		}
	}
	return ok, nil
}

// tidy removes one branch when its request is merged into the default branch.
func (c *Cleanup) tidy(branch, def string, trees []Worktree) error {
	pr, found, err := c.forge.WasHead(branch)
	if err != nil {
		return err
	}
	if !found || pr.MergedAt.IsZero() || pr.Base != def {
		return nil
	}
	for _, t := range trees {
		if t.Branch != branch {
			continue
		}
		if err := c.ws.RemoveWorktree(t.Path); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(c.out, "REMOVED worktree %s\n", t.Path)
	}
	if err := c.ws.DeleteBranch(branch); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(c.out, "REMOVED branch %s\n", branch)
	_, present, err := c.ws.Remote(branch)
	if err != nil || !present {
		return err
	}
	if err := c.ws.DeleteRemote(branch); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(c.out, "REMOVED remote %s\n", branch)
	return nil
}
