package fsys

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExists(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "f")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f := New()
	if !f.Exists(file) || !f.Exists(dir) {
		t.Error("a file and a folder exist")
	}
	if f.Exists(filepath.Join(dir, "absent")) {
		t.Error("an absent path does not exist")
	}
}

func TestHasNamed(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"deploy/Chart.yaml", ".git/Chart.yaml", "other/NotChart.yaml"} {
		if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(f)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	f := New()
	if !f.HasNamed(dir, "Chart.yaml") {
		t.Error("a nested file is found")
	}
	if f.HasNamed(filepath.Join(dir, "other"), "Chart.yaml") {
		t.Error("another name is not found")
	}
	if f.HasNamed(filepath.Join(dir, ".git"), "Chart.yaml") {
		t.Error("a folder named .git is not searched")
	}
}
