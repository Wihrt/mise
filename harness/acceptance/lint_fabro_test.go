package acceptance

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fabroRoot walks up from the test folder to the root of this repository.
func fabroRoot(t *testing.T) string {
	t.Helper()
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for !exists(filepath.Join(root, "mise-tasks", "lint", "harness")) {
		parent := filepath.Dir(root)
		if parent == root {
			t.Fatal("repository root not found")
		}
		root = parent
	}
	return root
}

// fabroCopy copies a file or a folder of src into the same relative path of dst; a missing source is skipped.
func fabroCopy(t *testing.T, src, dst, rel string) {
	t.Helper()
	from := filepath.Join(src, rel)
	if !exists(from) {
		return
	}
	err := filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		r, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p) //nolint:gosec // G304: a file of this repository
		if err != nil {
			return err
		}
		target := filepath.Join(dst, r)
		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			return err
		}
		return os.WriteFile(target, b, info.Mode().Perm()) //nolint:gosec // G703: a path of the temporary copy
	})
	if err != nil {
		t.Fatal(err)
	}
}

// [FAB-001]
func TestFAB001_AnInvalidWorkflowFailsTheLintAndIsNamed(t *testing.T) {
	root := fabroRoot(t)
	dir := t.TempDir()
	for _, rel := range []string{".config/mise.toml", "mise-tasks/lint/fabro", ".fabro"} {
		fabroCopy(t, root, dir, rel)
	}
	env := []string{"MISE_TRUSTED_CONFIG_PATHS=" + dir, "MISE_YES=1"}
	lint := func() (int, string) {
		c, o, e := runBoth(t, dir, env, "mise", "run", "lint:fabro")
		return c, o + e
	}

	// The workflow is made invalid by removing its exit node: its declaration and its edges.
	wf := filepath.Join(dir, ".fabro", "workflows", "hello", "workflow.fabro")
	valid := read(t, wf)
	var kept []string
	for _, l := range strings.Split(valid, "\n") {
		if !strings.Contains(l, "exit") {
			kept = append(kept, l)
		}
	}
	if len(kept) == len(strings.Split(valid, "\n")) {
		t.Fatalf("no line of %s mentions the exit node:\n%s", wf, valid)
	}
	write(t, wf, strings.Join(kept, "\n"))
	code, out := lint()
	if code == 0 {
		t.Errorf("lint:fabro succeeded on a workflow without exit node:\n%s", out)
	}
	if !strings.Contains(out, "lint:fabro: hello") {
		t.Errorf("output does not contain %q:\n%s", "lint:fabro: hello", out)
	}

	write(t, wf, valid)
	if code, out := lint(); code != 0 {
		t.Errorf("lint:fabro exit %d on the valid workflow, want 0:\n%s", code, out)
	}
}
