package acceptance

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// [CAT-005]
func TestCAT005_DetectedToolsAreListed(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "go.mod"), "module m\n")
	write(t, filepath.Join(dir, "internal/x.go"), "package internal\n")
	write(t, filepath.Join(dir, "Dockerfile"), "FROM scratch\n")

	code, out := run(t, dir, nil, harness, "local", "tools", "--repo", dir)

	if code != 0 {
		t.Fatalf("exit code = %d, want 0\n%s", code, out)
	}
	got := lines(out)
	if len(got) != 2 || got[0] != "go" || got[1] != "docker" {
		t.Fatalf("output lines = %q, want [go docker]", got)
	}
}

// copySkills copies claude/skills/**/SKILL.md of root into dst, skipping the skill named skip.
func copySkills(t *testing.T, root, dst, skip string) {
	t.Helper()
	src := filepath.Join(root, "claude", "skills")
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() != "SKILL.md" {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		if filepath.Base(filepath.Dir(p)) == skip {
			return nil
		}
		write(t, filepath.Join(dst, rel), read(t, p))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// [CAT-008]
func TestCAT008_CatalogAndSkillsStayAligned(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "claude", "skills", "repo-stack", "SKILL.md")); err != nil {
		t.Fatal(err)
	}

	code, out := run(t, root, nil, harness, "local", "catalog", "--repo", root)
	if code != 0 {
		t.Fatalf("real repo: exit code = %d, want 0\n%s", code, out)
	}
	for _, id := range []string{"go", "python", "docker", "helm"} {
		found := false
		for _, l := range lines(out) {
			f := strings.Fields(l)
			if len(f) > 0 && f[0] == id && strings.Contains(l, "skill=") {
				found = true
			}
		}
		if !found {
			t.Errorf("no line for %q with a skill in:\n%s", id, out)
		}
	}

	cp := t.TempDir()
	copySkills(t, root, cp, "stack-go-app")
	code, out = run(t, cp, nil, harness, "local", "catalog", "--repo", cp)
	if code != 1 {
		t.Fatalf("copy without stack-go-app: exit code = %d, want 1\n%s", code, out)
	}
	with(t, out, "stack-go-app")
}
