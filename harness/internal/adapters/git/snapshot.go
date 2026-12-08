package git

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
)

// trustedPaths is the variable mise reads for the configurations it holds as trusted.
const trustedPaths = "MISE_TRUSTED_CONFIG_PATHS"

// IndexSnapshot exports the git index of a repository to a temporary repository.
type IndexSnapshot struct{}

// NewIndexSnapshot builds the adapter.
func NewIndexSnapshot() *IndexSnapshot { return &IndexSnapshot{} }

// Snapshot writes the files of the index of repo (what a commit would hold, not the worktree) into a
// temporary git repository and returns its directory with the function that removes it. mise holds the
// directory as trusted for the process only if it already holds repo as trusted: the trust list of the
// user is never written.
func (s *IndexSnapshot) Snapshot(repo string) (string, func(), error) {
	dir, err := os.MkdirTemp("", "harness-index-")
	if err != nil {
		return "", nil, fmt.Errorf("snapshot of the index: %w", err)
	}
	restore := func() {}
	release := func() { restore(); _ = os.RemoveAll(dir) }
	trusted := miseTrusts(repo)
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
	if trusted {
		restore = trustFor(dir)
	}
	return dir, release, nil
}

// miseTrusts reports whether mise holds the configuration of repo as trusted. It only reads the trust list.
func miseTrusts(repo string) bool {
	cmd := exec.CommandContext(context.Background(), "mise", "trust", "--show") //nolint:gosec // G204: fixed read-only subcommand
	var out bytes.Buffer
	cmd.Dir, cmd.Stdout = repo, &out
	cmd.Env = slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "MISE_YES=") })
	if cmd.Run() != nil {
		return false
	}
	text := out.String()
	return strings.Contains(text, ": trusted") && !strings.Contains(text, ": untrusted")
}

// trustFor adds dir to the trusted paths of this process and returns what puts the variable back.
func trustFor(dir string) func() {
	previous, had := os.LookupEnv(trustedPaths)
	value := dir
	if had && previous != "" {
		value = previous + ":" + dir
	}
	_ = os.Setenv(trustedPaths, value)
	return func() {
		if had {
			_ = os.Setenv(trustedPaths, previous)
		} else {
			_ = os.Unsetenv(trustedPaths)
		}
	}
}
