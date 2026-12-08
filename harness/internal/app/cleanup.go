package app

import (
	"errors"
	"fmt"
	"io"
	"strings"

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
	// Tip is the commit of a local branch, or domain.ErrNoBranch.
	Tip(branch string) (string, error)
	RemoveWorktree(path string) error
	DeleteBranch(branch string) error
	DeleteRemote(branch string) error
}

// CleanupForge is what the cleanup asks of the forge.
type CleanupForge interface {
	// WasHead finds the latest request that came from a branch, in any state.
	WasHead(branch string) (domain.PullRequest, bool, error)
	// ByBase lists the open requests that target a branch.
	ByBase(branch string) ([]domain.PullRequest, error)
	Retarget(number int, base string) error
	// Default is the default branch of the repository.
	Default() (string, error)
}

// Cleanup removes the worktree, the branch and the remote branch of merged requests.
type Cleanup struct {
	forge CleanupForge
	ws    Workspace
	cwd   string
	out   io.Writer
	// notLanded is set when a merged request's code did not reach the default branch.
	notLanded bool
	// quiet leaves the verdict to the caller.
	quiet bool
}

// NewCleanup builds the use case.
func NewCleanup(forge CleanupForge, ws Workspace, cwd string, out io.Writer) *Cleanup {
	return &Cleanup{forge: forge, ws: ws, cwd: cwd, out: out}
}

// WithoutVerdict makes Run print no PASS nor bare FAIL line: the caller states the verdict.
func (c *Cleanup) WithoutVerdict() *Cleanup {
	c.quiet = true
	return c
}

// Run tidies the given branches, every local branch when none is given; true means PASS.
func (c *Cleanup) Run(branches []string) bool {
	ok, err := c.tidyAll(branches)
	if err != nil {
		_, _ = fmt.Fprintf(c.out, "FAIL %v\n", err)
		return false
	}
	if !ok || c.notLanded {
		c.verdict("FAIL")
		return false
	}
	c.verdict("PASS")
	return true
}

func (c *Cleanup) verdict(line string) {
	if !c.quiet {
		_, _ = fmt.Fprintln(c.out, line)
	}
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

// landed tells whether the code of a merged request reached the default branch, going up the bases.
// Dates, not ancestry: a squash merge leaves no ancestor.
func landed(pr domain.PullRequest, def string, forge CleanupForge) (bool, error) {
	for pr.Base != def {
		base, found, err := forge.WasHead(pr.Base)
		if err != nil {
			return false, err
		}
		if !found || !base.MergedAt.After(pr.MergedAt) {
			return false, nil
		}
		pr = base
	}
	return true, nil
}

func (c *Cleanup) kept(format string, args ...any) {
	_, _ = fmt.Fprintf(c.out, "KEPT "+format+"\n", args...)
}

// inside tells whether the directory the command runs in is the path or below it.
func (c *Cleanup) inside(path string) bool {
	return c.cwd == path || strings.HasPrefix(c.cwd, path+"/")
}

// tidy removes one branch when its request is merged and its code reached the default branch.
func (c *Cleanup) tidy(branch, def string, trees []Worktree) error {
	pr, found, err := c.forge.WasHead(branch)
	if err != nil {
		return err
	}
	if !found || pr.MergedAt.IsZero() {
		return nil
	}
	reached, err := landed(pr, def, c.forge)
	if err != nil {
		return err
	}
	if !reached {
		_, _ = fmt.Fprintf(c.out, "NOT LANDED #%d: merged into %s, not in %s\n", pr.Number, pr.Base, def)
		c.notLanded = true
		return nil
	}
	tip, err := c.ws.Tip(branch)
	if err != nil && !errors.Is(err, domain.ErrNoBranch) {
		return err
	}
	if err == nil {
		if proceed, err := c.tidyLocal(branch, tip, pr, trees); err != nil || !proceed {
			return err
		}
	}
	sha, present, err := c.ws.Remote(branch)
	if err != nil || !present {
		return err
	}
	if sha != pr.SHA {
		c.kept("remote %s: commits after the merged head", branch)
		return nil
	}
	retargeted, err := c.retarget(branch, def)
	if err != nil || !retargeted {
		return err
	}
	if err := c.ws.DeleteRemote(branch); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(c.out, "REMOVED remote %s\n", branch)
	return nil
}

// retarget moves the open requests based on a branch about to go to the default branch;
// false means one could not be moved, so the remote branch stays.
func (c *Cleanup) retarget(branch, def string) (bool, error) {
	open, err := c.forge.ByBase(branch)
	if err != nil {
		return false, err
	}
	for _, pr := range open {
		if err := c.forge.Retarget(pr.Number, def); err != nil {
			c.kept("remote %s: !%d could not be retargeted to %s: %v", branch, pr.Number, def, err)
			return false, nil
		}
		_, _ = fmt.Fprintf(c.out, "RETARGETED #%d -> %s\n", pr.Number, def)
	}
	return true, nil
}

// tidyLocal removes the worktrees and the local branch; false means the branch is kept, so is its remote.
func (c *Cleanup) tidyLocal(branch, tip string, pr domain.PullRequest, trees []Worktree) (bool, error) {
	if tip != pr.SHA {
		c.kept("%s: local commits after the merged head", branch)
		return false, nil
	}
	for _, t := range trees {
		if t.Branch != branch {
			continue
		}
		switch {
		case t.Main:
			c.kept("%s: checked out in the main worktree", branch)
		case t.Dirty:
			c.kept("%s: uncommitted changes", t.Path)
		case c.inside(t.Path):
			c.kept("%s: current directory", t.Path)
		default:
			continue
		}
		return false, nil
	}
	for _, t := range trees {
		if t.Branch != branch {
			continue
		}
		if err := c.ws.RemoveWorktree(t.Path); err != nil {
			return false, err
		}
		_, _ = fmt.Fprintf(c.out, "REMOVED worktree %s\n", t.Path)
	}
	if err := c.ws.DeleteBranch(branch); err != nil {
		return false, err
	}
	_, _ = fmt.Fprintf(c.out, "REMOVED branch %s\n", branch)
	return true, nil
}
