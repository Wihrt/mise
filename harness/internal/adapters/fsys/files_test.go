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

func TestPutCreatesTheFolder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a", "b", "f.txt")
	if err := New().Put(path, "x"); err != nil {
		t.Fatal(err)
	}
	if got, _ := New().Read(path); got != "x" {
		t.Errorf("read %q", got)
	}
	if err := New().Put(filepath.Join(path, "g"), "y"); err == nil {
		t.Error("a folder that cannot be created is an error")
	}
}

func TestAppendKeepsWhatIsThereAndCreatesTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "step.md")
	f := New()
	for _, part := range []string{"one\n", "two\n"} {
		if err := f.Append(path, part); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := f.Read(path); err != nil || got != "one\ntwo\n" {
		t.Errorf("got %q, %v", got, err)
	}
	if err := f.Append(filepath.Join(path, "no", "dir"), "x"); err == nil {
		t.Error("appended under a file")
	}
}

func TestListNamesTheXMLFilesOfAFolder(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"b.xml", "a.xml", "notes.txt", "sub/c.xml"} {
		if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(name)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := New().List(dir)
	if err != nil || len(got) != 2 || got[0] != filepath.Join(dir, "a.xml") || got[1] != filepath.Join(dir, "b.xml") {
		t.Errorf("got %v, %v", got, err)
	}
	if got, err := New().List(filepath.Join(dir, "absent")); err != nil || len(got) != 0 {
		t.Errorf("absent folder: %v, %v", got, err)
	}
}
