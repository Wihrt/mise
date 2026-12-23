package fsys

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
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

func TestReadLimitedRefusesAFileOverTheLimitWithoutReadingIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "big.xml")
	if err := os.WriteFile(path, []byte(strings.Repeat("x", 2048)), 0o600); err != nil {
		t.Fatal(err)
	}
	f := New()
	if got, err := f.ReadLimited(path, 2048); err != nil || len(got) != 2048 {
		t.Errorf("a file of exactly the limit: %d bytes, %v", len(got), err)
	}
	if got, err := f.ReadLimited(path, 2047); !errors.Is(err, ErrTooLarge) || got != "" {
		t.Errorf("a file over the limit: %q, %v", got, err)
	}
	if _, err := f.ReadLimited(path+".absent", 10); err == nil {
		t.Error("an absent file was read")
	}
}

// [RES-029]
func TestReadTailKeepsTheEndFromTheStartOfALine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "check.log")
	if err := os.WriteFile(path, []byte("first line\nsecond line\nthird line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := New()
	if got, err := f.ReadTail(path, 1000); err != nil || got != "first line\nsecond line\nthird line\n" {
		t.Errorf("a small file: %q, %v", got, err)
	}
	if got, err := f.ReadTail(path, 20); err != nil || got != "third line\n" {
		t.Errorf("cut inside the second line: %q, %v", got, err)
	}
	if got, err := f.ReadTail(path, 8); err != nil || got != "" {
		t.Errorf("a cut with no full line: %q, %v", got, err)
	}
	if _, err := f.ReadTail(path+".absent", 10); err == nil {
		t.Error("an absent file was read")
	}
}

func TestReadTailOfAFileOfExactlyTheLimitIsWhole(t *testing.T) {
	path := filepath.Join(t.TempDir(), "check.log")
	if err := os.WriteFile(path, []byte("one\ntwo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := New().ReadTail(path, 8); err != nil || got != "one\ntwo\n" {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestReadRawKeepsInvalidUTF8AndStopsAtTheLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bin")
	if err := os.WriteFile(path, []byte("ab\xffcd"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := New()
	if got, err := f.ReadRaw(path, 100); err != nil || got != "ab\xffcd" {
		t.Errorf("the bytes as they are: %q, %v", got, err)
	}
	if got, err := f.ReadRaw(path, 3); err != nil || got != "ab\xff" {
		t.Errorf("the first 3 bytes: %q, %v", got, err)
	}
	if _, err := f.ReadRaw(path+".absent", 10); err == nil {
		t.Error("an absent file was read")
	}
}

func TestIsCharDevice(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "f")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "l")
	if err := os.Symlink("/dev/null", link); err != nil {
		t.Fatal(err)
	}
	f := New()
	for path, want := range map[string]bool{"/dev/null": true, file: false, dir: false, link: false, filepath.Join(dir, "absent"): false} {
		if got := f.IsCharDevice(path); got != want {
			t.Errorf("IsCharDevice(%s) = %v, want %v", path, got, want)
		}
	}
}

func TestNamesListsAFolderAndRemoveAllEmptiesIt(t *testing.T) {
	dir, f := t.TempDir(), New()
	if err := f.Put(filepath.Join(dir, "a", "b.verdict"), "x"); err != nil {
		t.Fatal(err)
	}
	names, err := f.Names(dir)
	if err != nil || !slices.Equal(names, []string{"a"}) {
		t.Errorf("%v, %v", names, err)
	}
	if names, err := f.Names(filepath.Join(dir, "none")); err != nil || len(names) != 0 {
		t.Errorf("a missing folder: %v, %v", names, err)
	}
	if _, err := f.Names(filepath.Join(dir, "a", "b.verdict")); err == nil {
		t.Error("a file is not a folder")
	}
	if err := f.RemoveAll(filepath.Join(dir, "a")); err != nil || f.Exists(filepath.Join(dir, "a")) {
		t.Errorf("remove: %v", err)
	}
}

func TestTempDirIsNewAndEmpty(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	f := New()
	one, err1 := f.TempDir()
	two, err2 := f.TempDir()
	if err1 != nil || err2 != nil || one == two {
		t.Fatalf("%q %v, %q %v", one, err1, two, err2)
	}
	if names, err := f.Names(one); err != nil || len(names) != 0 {
		t.Errorf("%v, %v", names, err)
	}
}
