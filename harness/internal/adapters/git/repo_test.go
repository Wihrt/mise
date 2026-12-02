package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestToplevel(t *testing.T) {
	repo, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	initCmd := exec.CommandContext(context.Background(), "git", "-C", repo, "init", "-q") //nolint:gosec // G204: fixed test arguments
	if out, err := initCmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	sub := filepath.Join(repo, "a", "b")
	if err := os.MkdirAll(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{repo, sub} {
		if top, ok := NewRepo().Toplevel(dir); !ok || top != repo {
			t.Errorf("Toplevel(%s) = %q, %v; want %q", dir, top, ok, repo)
		}
	}
	if top, ok := NewRepo().Toplevel(filepath.Join(repo, "missing")); ok || top != "" {
		t.Errorf("a missing directory is no repository: %q, %v", top, ok)
	}
}
