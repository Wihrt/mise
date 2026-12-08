package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// snapRepo is a repository with a committed, an indexed and an untracked file.
func snapRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	gitIn(t, repo, "init", "-q")
	for _, name := range []string{"a", "b", "c", "mise.toml"} {
		content := name
		if name == "mise.toml" {
			content = ""
		}
		if err := os.WriteFile(filepath.Join(repo, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	gitIn(t, repo, "add", "a", "mise.toml")
	gitIn(t, repo, "commit", "-q", "-m", "x")
	gitIn(t, repo, "add", "b")
	return repo
}

func TestIndexSnapshotHoldsTheIndex(t *testing.T) {
	dir, release, err := NewIndexSnapshot().Snapshot(snapRepo(t))
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	for name, want := range map[string]bool{"a": true, "b": true, "c": false} {
		if _, err := os.Stat(filepath.Join(dir, name)); (err == nil) != want {
			t.Errorf("%s present: %v, want %v", name, err == nil, want)
		}
	}
}

func TestIndexSnapshotIsAGitTreeOfItsFiles(t *testing.T) {
	dir, release, err := NewIndexSnapshot().Snapshot(snapRepo(t))
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	out, err := exec.CommandContext(context.Background(), "git", "-C", dir, "ls-files").Output() //nolint:gosec // G204: fixed test arguments
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Fields(string(out)); !slices.Equal(got, []string{"a", "b", "mise.toml"}) {
		t.Errorf("ls-files %v", got)
	}
}

func TestIndexSnapshotReleaseRemovesIt(t *testing.T) {
	dir, release, err := NewIndexSnapshot().Snapshot(snapRepo(t))
	if err != nil {
		t.Fatal(err)
	}
	release()
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("the snapshot remains: %v", err)
	}
}

func TestIndexSnapshotOutsideARepoFails(t *testing.T) {
	dir, release, err := NewIndexSnapshot().Snapshot(t.TempDir())
	if err == nil {
		release()
		t.Fatalf("snapshot %s of a folder that is no repository", dir)
	}
	if !strings.Contains(err.Error(), "snapshot of the index") {
		t.Errorf("error %q", err)
	}
}
