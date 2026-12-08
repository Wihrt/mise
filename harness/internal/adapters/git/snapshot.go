package git

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// IndexSnapshot exports the git index of a repository to a temporary repository.
type IndexSnapshot struct{}

// NewIndexSnapshot builds the adapter.
func NewIndexSnapshot() *IndexSnapshot { return &IndexSnapshot{} }

// Snapshot writes the files of the index of repo (what a commit would hold, not the worktree) into a
// temporary git repository and returns its directory with the function that removes it.
func (s *IndexSnapshot) Snapshot(repo string) (string, func(), error) {
	dir, err := os.MkdirTemp("", "harness-index-")
	if err != nil {
		return "", nil, fmt.Errorf("snapshot of the index: %w", err)
	}
	release := func() { _ = os.RemoveAll(dir) }
	for _, args := range [][]string{
		{"-C", repo, "checkout-index", "-a", "--prefix=" + dir + "/"},
		{"-C", dir, "init", "-q"},
		{"-C", dir, "add", "-f", "-A"},
	} {
		if out, err := exec.CommandContext(context.Background(), "git", args...).CombinedOutput(); err != nil { //nolint:gosec // G204: fixed git subcommands
			release()
			return "", nil, fmt.Errorf("snapshot of the index: git %s: %w: %s", args[2], err, strings.TrimSpace(string(out)))
		}
	}
	return dir, release, nil
}
