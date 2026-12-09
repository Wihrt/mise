package diagram

import (
	"errors"
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain/diagram"
)

type fakeExtractor struct{ got diagram.Extraction }

func (f fakeExtractor) Extract(string) (diagram.Extraction, error) { return f.got, nil }

type fakeChanges struct {
	files []string
	err   error
}

func (f fakeChanges) ChangedFiles(string, string) ([]string, error) { return f.files, f.err }

func code() diagram.Extraction {
	d := diagram.New()
	d.AddNode(diagram.Packages, "internal/new")
	d.AddNode(diagram.Packages, "internal/old")
	return diagram.Extraction{Diagram: d, Files: map[string][]string{
		"internal/new": {"internal/new/n.go"}, "internal/old": {"internal/old/o.go"},
	}}
}

func service(stack string, changes fakeChanges) Service {
	has := func(rel string) bool { return stack == "go" && (rel == "go.mod" || rel == "internal") }
	return Service{
		Extractors: map[string]Extractor{"stack-go-app": fakeExtractor{code()}},
		Changes:    changes,
		Has:        has,
	}
}

const emptySpec = "## Diagramme\n```mermaid\nflowchart LR\n  a[\"internal/gone\"]\n```\n"

func TestStackNoneIsError(t *testing.T) {
	_, _, err := service("none", fakeChanges{}).Run(".", emptySpec, "base")
	if err == nil || !strings.Contains(err.Error(), "none") {
		t.Errorf("err = %v", err)
	}
	if _, err := service("none", fakeChanges{}).Actual(".", "base"); err == nil {
		t.Error("Actual: want an error")
	}
}

func TestScopeFromChangedFiles(t *testing.T) {
	actual, gaps, err := service("go", fakeChanges{files: []string{"internal/new/n.go"}}).Run(".", emptySpec, "base")
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, g := range gaps {
		lines = append(lines, g.String())
	}
	got := strings.Join(lines, "|")
	if got != "EXTRA node packages internal/new|MISSING node packages internal/gone" {
		t.Errorf("gaps = %s", got)
	}
	if !strings.Contains(actual, `"internal/new"`) || strings.Contains(actual, "internal/old") || strings.Contains(actual, "internal/gone") {
		t.Errorf("actual = %s", actual)
	}
}

func TestActualIsLimitedToChangedFiles(t *testing.T) {
	actual, err := service("go", fakeChanges{files: []string{"internal/old/o.go"}}).Actual(".", "base")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(actual, `"internal/old"`) || strings.Contains(actual, "internal/new") {
		t.Errorf("actual = %s", actual)
	}
}

func TestErrorsPropagate(t *testing.T) {
	boom := errors.New("not an ancestor")
	if _, _, err := service("go", fakeChanges{err: boom}).Run(".", emptySpec, "base"); !errors.Is(err, boom) {
		t.Errorf("Run err = %v", err)
	}
	if _, err := service("go", fakeChanges{err: boom}).Actual(".", "base"); !errors.Is(err, boom) {
		t.Errorf("Actual err = %v", err)
	}
	if _, _, err := service("go", fakeChanges{}).Run(".", "# no section", "base"); !errors.Is(err, diagram.ErrNoSection) {
		t.Errorf("spec err = %v", err)
	}
}

func TestGoAndPythonExtractionsAreMerged(t *testing.T) {
	py := diagram.New()
	py.AddNode(diagram.Packages, "pkg/py")
	s := Service{
		Extractors: map[string]Extractor{
			"stack-go-app": fakeExtractor{code()},
			"stack-py-app": fakeExtractor{diagram.Extraction{Diagram: py, Files: map[string][]string{"pkg/py": {"pkg/py/m.py"}}}},
		},
		Changes: fakeChanges{files: []string{"internal/new/n.go", "pkg/py/m.py"}},
		Has: func(rel string) bool {
			return rel == "go.mod" || rel == "internal" || rel == "pyproject.toml" || rel == "src"
		},
	}
	got, err := s.Actual(".", "base")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, `"internal/new"`) || !strings.Contains(got, `"pkg/py"`) {
		t.Errorf("both stacks expected:\n%s", got)
	}
}
