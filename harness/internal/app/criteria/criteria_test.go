package criteria

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type fakeTracked struct {
	files []string
	err   error
}

func (f fakeTracked) TrackedFiles(string) ([]string, error) { return f.files, f.err }

type fakeReader struct {
	content map[string]string
	err     error
	read    []string
	max     []int64
}

func (f *fakeReader) ReadRaw(p string, max int64) (string, error) {
	f.read = append(f.read, p)
	f.max = append(f.max, max)
	return f.content[p], f.err
}

type fakeChanges struct {
	files []string
	err   error
	bases []string
}

func (f *fakeChanges) ChangedFiles(_, base string) ([]string, error) {
	f.bases = append(f.bases, base)
	return f.files, f.err
}

const registryText = "**ABC-001 T**\n- Implemented by: `tests/a_test.go`\n"

// tree builds a service over a tree of files, rooted at /r.
func tree(content map[string]string) (Service, *fakeReader, *fakeChanges) {
	var names []string
	abs := map[string]string{}
	for n, c := range content {
		names = append(names, n)
		abs[filepath.Join("/r", n)] = c
	}
	reader := &fakeReader{content: abs}
	changes := &fakeChanges{}
	return Service{
		Tracked: fakeTracked{files: names},
		Files:   reader,
		Changes: changes,
		IsFile:  func(p string) bool { _, ok := abs[p]; return ok },
	}, reader, changes
}

func lines(t *testing.T, s Service, base string) []string {
	t.Helper()
	vs, _, err := s.Run("/r", base)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, v := range vs {
		out = append(out, v.String())
	}
	return out
}

func TestRunPassesWhenProved(t *testing.T) {
	s, _, changes := tree(map[string]string{"TESTS.md": registryText, "tests/a_test.go": "// [ABC-001]"})
	if got := lines(t, s, ""); len(got) != 0 {
		t.Errorf("got %v", got)
	}
	if len(changes.bases) != 0 {
		t.Errorf("Changes called without a base: %v", changes.bases)
	}
}

func TestRunReadsRegistryDefinitionsAndCitations(t *testing.T) {
	s, _, _ := tree(map[string]string{
		"TESTS.md":                  registryText,
		"docs/specs/x.md":           "## Critères d'acceptation\n### ABC-002 — t\n",
		"docs/other/y.md":           "## Critères d'acceptation\n### ABC-003 — t\n",
		"tests/a_test.go":           "// [ABC-001]",
		"tests/b.mjs":               "// [ABC-099]",
		"tests/dir/not_listed.file": "",
	})
	want := []string{
		"docs/specs/x.md:2: ABC-002: not in TESTS.md",
		"tests/b.mjs:1: ABC-099: cited but not in TESTS.md",
	}
	if got := lines(t, s, ""); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestRunWithoutRegistryFile(t *testing.T) {
	s, _, _ := tree(map[string]string{"docs/specs/x.md": "## Critères d'acceptation\n### ABC-002 — t\n"})
	if got := lines(t, s, ""); !reflect.DeepEqual(got, []string{"docs/specs/x.md:2: ABC-002: no TESTS.md"}) {
		t.Errorf("got %v", got)
	}
}

func TestRunSkipsLargeAndNonUTF8Files(t *testing.T) {
	s, _, _ := tree(map[string]string{
		"TESTS.md":        registryText,
		"tests/a_test.go": "// [ABC-001]",
		"big.txt":         "[ABC-098]" + strings.Repeat("x", MaxFileSize),
		"bin.dat":         "[ABC-099]\xff\xfe",
	})
	if got := lines(t, s, ""); len(got) != 0 {
		t.Errorf("got %v", got)
	}
}

func TestRunReadsAFileOfExactlyTheLimit(t *testing.T) {
	s, _, _ := tree(map[string]string{
		"TESTS.md":        registryText,
		"tests/a_test.go": "// [ABC-001]",
		"edge.txt":        "[ABC-099]" + strings.Repeat("x", MaxFileSize-len("[ABC-099]")),
	})
	if got := lines(t, s, ""); len(got) != 1 {
		t.Errorf("got %v, want the orphan of the file at the limit", got)
	}
}

func TestRunTrackedFileDeletedFromTheTree(t *testing.T) {
	s, reader, _ := tree(map[string]string{"TESTS.md": registryText})
	s.Tracked = fakeTracked{files: []string{"TESTS.md", "tests/a_test.go"}}
	want := []string{"TESTS.md:1: ABC-001: tests/a_test.go: not a tracked file"}
	if got := lines(t, s, ""); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	for _, p := range reader.read {
		if strings.HasSuffix(p, "a_test.go") {
			t.Errorf("a missing file was read: %s", p)
		}
	}
}

func TestRunFolderAsProof(t *testing.T) {
	s, _, _ := tree(map[string]string{
		"TESTS.md":          "**ABC-001 T**\n- Implemented by: `tests`\n",
		"tests/a/b_test.go": "// [ABC-001]",
	})
	want := []string{"TESTS.md:1: ABC-001: tests: not a file"}
	if got := lines(t, s, ""); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestRunWithBaseKeepsWhatTheDiffTouches(t *testing.T) {
	s, _, changes := tree(map[string]string{
		"TESTS.md":        registryText,
		"tests/a_test.go": "// [ABC-001]",
		"tests/a.mjs":     "// [ABC-098]",
		"tests/b.mjs":     "// [ABC-099]",
	})
	changes.files = []string{"tests/b.mjs"}
	want := []string{"tests/b.mjs:1: ABC-099: cited but not in TESTS.md"}
	if got := lines(t, s, "base"); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if !reflect.DeepEqual(changes.bases, []string{"base"}) {
		t.Errorf("bases = %v", changes.bases)
	}
}

func TestRunWrapsPortErrors(t *testing.T) {
	boom := errors.New("boom")
	s, _, _ := tree(map[string]string{"TESTS.md": registryText})
	s.Tracked = fakeTracked{err: boom}
	if _, _, err := s.Run("/r", ""); !errors.Is(err, boom) || !strings.Contains(err.Error(), "list tracked files") {
		t.Errorf("tracked: %v", err)
	}

	s, reader, _ := tree(map[string]string{"TESTS.md": registryText})
	reader.err = boom
	if _, _, err := s.Run("/r", ""); !errors.Is(err, boom) || !strings.Contains(err.Error(), "read TESTS.md") {
		t.Errorf("read: %v", err)
	}

	s, _, changes := tree(map[string]string{"TESTS.md": registryText})
	changes.err = boom
	if _, _, err := s.Run("/r", "base"); !errors.Is(err, boom) || !strings.Contains(err.Error(), "base") {
		t.Errorf("changes: %v", err)
	}
}

func TestRunAsksTheReaderForOneByteOverTheLimit(t *testing.T) {
	s, reader, _ := tree(map[string]string{"TESTS.md": registryText})
	lines(t, s, "")
	if len(reader.max) != 1 || reader.max[0] != MaxFileSize+1 {
		t.Errorf("read bounds = %v, want [%d]", reader.max, MaxFileSize+1)
	}
}

func TestRunCountsPlannedCriteria(t *testing.T) {
	s, _, _ := tree(map[string]string{
		"TESTS.md":        "**ABC-001 T**\n- Planned by: `docs/plans/p.md`\n",
		"docs/plans/p.md": "Task 1 covers ABC-001.\n",
	})
	vs, planned, err := s.Run("/r", "")
	if err != nil || len(vs) != 0 || planned != 1 {
		t.Errorf("violations = %v, planned = %d, err = %v", vs, planned, err)
	}
}
