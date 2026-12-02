package repofiles

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func put(t *testing.T, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), "git", append([]string{"-C", dir}, args...)...) //nolint:gosec // G204: fixed test arguments
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestTracked(t *testing.T) {
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	put(t, dir, "a/Chart.yaml", "x")
	put(t, dir, "untracked.txt", "x")
	git(t, dir, "add", "a/Chart.yaml")
	got, err := New().Tracked(dir)
	if err != nil || !reflect.DeepEqual(got, []string{"a/Chart.yaml"}) {
		t.Errorf("Tracked = %v, %v", got, err)
	}
	if _, err := New().Tracked(t.TempDir()); err == nil {
		t.Error("outside a git repository must be an error")
	}
}

func TestExists(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "src/x", "")
	f := New()
	if !f.Exists(dir, "src") || !f.Exists(dir, "src/x") || f.Exists(dir, "nope") {
		t.Error("Exists wrong")
	}
}

func TestMonorepoRoot(t *testing.T) {
	tests := []struct {
		name    string
		file    string
		content string
		want    bool
		wantErr bool
	}{
		{"none", "", "", false, false},
		{"mise.toml true", "mise.toml", "monorepo_root = true\n", true, false},
		{"mise.toml false", "mise.toml", "monorepo_root = false\n", false, false},
		{"config dir", ".config/mise.toml", "monorepo_root = true\n", true, false},
		{"dot file", ".mise.toml", "monorepo_root = true\n", true, false},
		{"invalid", "mise.toml", "monorepo_root = [\n", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if tt.file != "" {
				put(t, dir, tt.file, tt.content)
			}
			got, _, err := New().MonorepoRoot(dir)
			if got != tt.want || (err != nil) != tt.wantErr {
				t.Errorf("= %v, %v; want %v, err=%v", got, err, tt.want, tt.wantErr)
			}
		})
	}
	t.Run("first file wins", func(t *testing.T) {
		dir := t.TempDir()
		put(t, dir, "mise.toml", "monorepo_root = false\n")
		put(t, dir, ".mise.toml", "monorepo_root = true\n")
		if got, _, _ := New().MonorepoRoot(dir); got {
			t.Error("later file read")
		}
	})
}

func TestMonorepoRootConfigRoots(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "mise.toml", "monorepo_root = true\n\n[monorepo]\nconfig_roots = [\"billing\", \"orders\"]\n")
	_, roots, err := New().MonorepoRoot(dir)
	if err != nil || !reflect.DeepEqual(roots, []string{"billing", "orders"}) {
		t.Errorf("roots = %v, %v", roots, err)
	}
	none := t.TempDir()
	put(t, none, "mise.toml", "monorepo_root = true\n")
	if _, roots, _ := New().MonorepoRoot(none); roots != nil {
		t.Errorf("roots = %v, want none", roots)
	}
}

func TestRead(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, ".adr-dir", "docs/adr\n")
	put(t, dir, "empty", "")
	if got, ok, err := New().Read(dir, ".adr-dir"); err != nil || !ok || got != "docs/adr\n" {
		t.Errorf("Read = %q, %v, %v", got, ok, err)
	}
	if got, ok, err := New().Read(dir, "empty"); err != nil || !ok || got != "" {
		t.Errorf("empty file: Read = %q, %v, %v", got, ok, err)
	}
	if got, ok, err := New().Read(dir, "absent"); err != nil || ok || got != "" {
		t.Errorf("absent file: Read = %q, %v, %v", got, ok, err)
	}
	if _, _, err := New().Read(dir, "."); err == nil {
		t.Error("a directory is not readable as a file: want an error")
	}
}

func TestEscapes(t *testing.T) {
	repo, outside := t.TempDir(), t.TempDir()
	put(t, repo, "inside/x", "x")
	put(t, outside, "y", "y")
	if err := os.Symlink(outside, filepath.Join(repo, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(repo, "inside"), filepath.Join(repo, "fine")); err != nil {
		t.Fatal(err)
	}
	for rel, want := range map[string]bool{"inside": false, "fine": false, "link": true, "..": true, "../" + filepath.Base(outside): true, "absent": false, ".": false} {
		if got := New().Escapes(repo, rel); got != want {
			t.Errorf("Escapes(%q) = %v, want %v", rel, got, want)
		}
	}
	if New().Escapes(filepath.Join(repo, "absent"), "inside") {
		t.Error("a repository that is not there has nothing to escape")
	}
}
