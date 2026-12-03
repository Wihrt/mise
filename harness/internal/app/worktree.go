package app

import (
	"path/filepath"

	"github.com/Wihrt/mise/harness/internal/domain"
)

// Checkout tells where a directory stands in a git repository.
type Checkout interface {
	Exists(dir string) bool
	InMainCheckout(dir string) bool
	Ignored(dir, path string) bool
}

// WorktreeLocator tells where linked worktrees belong.
type WorktreeLocator interface {
	// WorktreeHome is where linked worktrees of dir's repository belong, and whether dir is in one elsewhere.
	WorktreeHome(dir string) (home, root string, misplaced bool)
}

// RequireWorktree refuses edits and commits in the main checkout of a repository,
// and in a linked worktree that stands outside <main checkout>/.claude/worktrees/.
type RequireWorktree struct {
	parser   CommandParser
	checkout Checkout
	locator  WorktreeLocator
}

// NewRequireWorktree builds the policy.
func NewRequireWorktree(parser CommandParser, checkout Checkout, locator WorktreeLocator) *RequireWorktree {
	return &RequireWorktree{parser: parser, checkout: checkout, locator: locator}
}

// Evaluate implements Policy.
func (p *RequireWorktree) Evaluate(req domain.Request) domain.Decision {
	if req.EditsFile() {
		return p.edit(req.Path)
	}
	for _, inv := range gitCalls(p.parser, req, "commit") {
		dir := gitDir(inv, req.Cwd)
		if p.checkout.Exists(dir) && p.checkout.InMainCheckout(dir) {
			return domain.Denied("Commits from the main checkout are blocked: " + dir +
				". Create or enter a git worktree first, then commit there.")
		}
		if home, root, misplaced := p.locator.WorktreeHome(dir); misplaced {
			return domain.Denied(misplacedReason("Commits", dir, home, root))
		}
	}
	return domain.Allowed()
}

func (p *RequireWorktree) edit(path string) domain.Decision {
	if path == "" {
		return domain.Allowed()
	}
	dir := filepath.Dir(path)
	for !p.checkout.Exists(dir) && dir != "/" && dir != "." {
		dir = filepath.Dir(dir)
	}
	if !p.checkout.InMainCheckout(dir) {
		if home, root, misplaced := p.locator.WorktreeHome(dir); misplaced {
			return domain.Denied(misplacedReason("Edits", path, home, root))
		}
		return domain.Allowed()
	}
	if p.checkout.Ignored(dir, path) {
		return domain.Allowed()
	}
	return domain.Denied("Edits in the main checkout are blocked: " + path +
		". Create or enter a git worktree first, then edit the file there.")
}

func misplacedReason(what, where, home, root string) string {
	return what + " in a worktree outside " + home + " are blocked: " + where +
		". Create the worktree there: git worktree add " + home + "/<name> <branch>," +
		" or move this one: git worktree move " + root + " " + filepath.Join(home, filepath.Base(root)) + "."
}
