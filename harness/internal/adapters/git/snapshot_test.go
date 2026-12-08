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

// isolateMise gives mise an empty state and a trust list the test controls, with no CI variable.
func isolateMise(t *testing.T, trusted string) {
	t.Helper()
	t.Setenv("MISE_STATE_DIR", t.TempDir())
	t.Setenv(trustedPaths, trusted)
	for _, name := range []string{"CI", "GITHUB_ACTIONS", "GITLAB_CI"} {
		t.Setenv(name, "")
		_ = os.Unsetenv(name)
	}
}

func TestIndexSnapshotTrustsItOnlyWhereTheRepoIsTrusted(t *testing.T) {
	repo := snapRepo(t)
	for name, tt := range map[string]struct {
		trusted string
		want    bool
	}{"trusted repo": {repo, true}, "untrusted repo": {"", false}} {
		t.Run(name, func(t *testing.T) {
			isolateMise(t, tt.trusted)
			dir, release, err := NewIndexSnapshot().Snapshot(repo)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(os.Getenv(trustedPaths), dir); got != tt.want {
				t.Errorf("snapshot trusted: %v, want %v (%q)", got, tt.want, os.Getenv(trustedPaths))
			}
			if tt.want && !strings.HasPrefix(os.Getenv(trustedPaths), tt.trusted+":") {
				t.Errorf("the trust of the user is lost: %q", os.Getenv(trustedPaths))
			}
			release()
			if got := os.Getenv(trustedPaths); got != tt.trusted {
				t.Errorf("after release %q, want %q", got, tt.trusted)
			}
		})
	}
}

func TestIndexSnapshotLeavesAnUnsetTrustListUnset(t *testing.T) {
	repo := snapRepo(t)
	isolateMise(t, "")
	_ = os.Unsetenv(trustedPaths)
	if out, err := exec.CommandContext(context.Background(), "mise", "trust", filepath.Join(repo, "mise.toml")).CombinedOutput(); err != nil { //nolint:gosec // G204: fixed test arguments
		t.Fatalf("mise trust: %v\n%s", err, out)
	}
	dir, release, err := NewIndexSnapshot().Snapshot(repo)
	if err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv(trustedPaths); got != dir {
		t.Errorf("trusted paths %q, want %q", got, dir)
	}
	release()
	if v, ok := os.LookupEnv(trustedPaths); ok {
		t.Errorf("the variable was left set to %q", v)
	}
}
