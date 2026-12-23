package gate

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain/gofunc"
)

// measured is a Measurer for sources made of lines `<name> <cyclomatic>`; "broken" does not parse.
func measured(file, src string) ([]gofunc.Measure, error) {
	if src == "broken" {
		return nil, errors.New(file + ": broken\nsource")
	}
	var res []gofunc.Measure
	for i, line := range strings.Split(src, "\n") {
		if name, count, ok := strings.Cut(line, " "); ok && !strings.HasPrefix(line, "//") {
			res = append(res, gofunc.Measure{Func: gofunc.Func{File: file, Name: name, Line: i + 1, Source: line},
				Cyclomatic: len(count), Cognitive: 2})
		}
	}
	return res, nil
}

func judgeComplexity(git bodiesGit) ([]string, bool, error) {
	return judgeExcused(git, fakeFiles{})
}

func judgeExcused(git bodiesGit, files fakeFiles) ([]string, bool, error) {
	return New(git, files, nil, nil).Complexity(Range{Repo: "top", Base: "base"}, measured)
}

// TestComplexityExceptions: an exception with a reason excuses a refused function; it is stale when the function it
// names was changed without needing it, or is not there.
func TestComplexityExceptions(t *testing.T) {
	const eleven, ten = "xxxxxxxxxxx", "xxxxxxxxxx"
	stack := func(entries string) fakeFiles {
		return fakeFiles{"top/stack.toml": "[exceptions.complexity]\n" + entries, "top/other.go": "Kept " + eleven,
			"top/bad.go": "broken",
			"top/a.go":   "F " + eleven}
	}
	grown := bodiesGit{changes: []change{{path: "a.go", after: "F " + eleven}}}
	refused := "TOO COMPLEX a.go:1 F cyclomatic=11 cognitive=2"
	for name, c := range map[string]struct {
		git     bodiesGit
		entries string
		ok      bool
		want    []string
	}{
		"excused": {grown, `"a.go F" = " renamed "`, true, []string{"EXCEPTION a.go F renamed"}},
		"blank":   {grown, `"a.go F" = " "`, false, []string{refused}},
		"changed, not needed": {bodiesGit{changes: []change{{path: "a.go", before: "F " + eleven, after: "F " + ten}}},
			`"a.go F" = "r"`, false, []string{"STALE EXCEPTION a.go F"}},
		// Untouched functions keep their exception, in a file the range changes or not; a function that is gone does not.
		"left alone": {bodiesGit{changes: []change{{path: "a.go", before: "F " + eleven, after: "F " + eleven + "\nG x"}}},
			"\"a.go F\" = \"r\"\n\"other.go Kept\" = \"r\"", true, nil},
		"gone": {bodiesGit{}, "\"other.go Gone\" = \"r\"\n\"none.go F\" = \"r\"\n\"bad.go F\" = \"r\"\n\"nospace\" = \"r\"", false,
			[]string{"STALE EXCEPTION bad.go F", "STALE EXCEPTION none.go F", "STALE EXCEPTION nospace", "STALE EXCEPTION other.go Gone"}},
		// One of two of a name needs it: the other does not make it stale.
		"two of a name": {bodiesGit{changes: []change{{path: "a.go", after: "init " + eleven + "\ninit x"}}}, `"a.go init" = "r"`,
			true, []string{"EXCEPTION a.go init r"}},
	} {
		lines, ok, err := judgeExcused(c.git, stack(c.entries))
		if err != nil || ok != c.ok || !slices.Equal(lines, c.want) {
			t.Errorf("%s: %q %t %v", name, lines, ok, err)
		}
	}
	if _, ok, err := judgeExcused(grown, stack("nope")); ok || err == nil {
		t.Errorf("a stack.toml that does not parse: %t %v", ok, err)
	}
	if _, ok, err := judgeExcused(bodiesGit{fail: "--show-toplevel"}, fakeFiles{}); ok || err == nil {
		t.Errorf("no top: %t %v", ok, err)
	}
}

func TestComplexity(t *testing.T) {
	const eleven, ten = "xxxxxxxxxxx", "xxxxxxxxxx"
	lines, ok, err := judgeComplexity(bodiesGit{changes: []change{
		{path: "a\n.go", before: "broken", after: "F " + eleven},
		{path: "b.go", before: "F " + eleven, after: "F " + eleven + "\nG " + ten},
		{path: "b_test.go", after: "F " + eleven},
		{path: "notes.md", after: "F " + eleven},
	}})
	// A base that does not parse holds no function.
	want := []string{`TOO COMPLEX a\n.go:1 F cyclomatic=11 cognitive=2`}
	if err != nil || ok || !slices.Equal(lines, want) {
		t.Errorf("%q %t %v", lines, ok, err)
	}
	lines, ok, err = judgeComplexity(bodiesGit{changes: []change{{path: "b.go", before: "F " + eleven, after: "F " + ten}}})
	if err != nil || !ok || len(lines) != 0 {
		t.Errorf("%q %t %v", lines, ok, err)
	}
}

// TestComplexityMovedOutOfAFileThatIsGone: a deleted or renamed file still says what its functions were.
func TestComplexityMovedOutOfAFileThatIsGone(t *testing.T) {
	const eleven, twelve = "xxxxxxxxxxx", "xxxxxxxxxxxx"
	gone := change{path: "old.go", before: "F " + eleven}
	for name, c := range map[string]struct {
		added change
		want  []string
	}{
		"as it was": {change{path: "new.go", after: "F " + eleven}, nil},
		"grown":     {change{path: "new.go", after: "F " + twelve}, []string{"TOO COMPLEX new.go:1 F cyclomatic=12 cognitive=2"}},
		"to another package, changed": {change{path: "p/new.go", after: "F " + eleven + "x"},
			[]string{"TOO COMPLEX p/new.go:1 F cyclomatic=12 cognitive=2"}},
		"to another package": {change{path: "p/new.go", after: "F " + eleven}, nil},
	} {
		lines, ok, err := judgeComplexity(bodiesGit{changes: []change{c.added, gone}})
		if err != nil || ok != (c.want == nil) || !slices.Equal(lines, c.want) {
			t.Errorf("%s: %q %t %v", name, lines, ok, err)
		}
	}
}

func TestComplexityUnderVendorAndGeneratedAsAnyOther(t *testing.T) {
	const eleven = "xxxxxxxxxxx"
	lines, ok, err := judgeComplexity(bodiesGit{changes: []change{
		{path: "vendor/logic/a.go", after: "F " + eleven},
		{path: "zz_generated.go", after: "// Code generated by x. DO NOT EDIT.\nG " + eleven},
	}})
	want := []string{"TOO COMPLEX vendor/logic/a.go:1 F cyclomatic=11 cognitive=2", "TOO COMPLEX zz_generated.go:2 G cyclomatic=11 cognitive=2"}
	if err != nil || ok || !slices.Equal(lines, want) {
		t.Errorf("%q %t %v", lines, ok, err)
	}
}

func TestComplexityCannotConclude(t *testing.T) {
	for name, git := range map[string]bodiesGit{
		"git":    {fail: "merge-base"},
		"parse":  {changes: []change{{path: "a.go", after: "broken"}}},
		"a link": {changes: []change{{path: "a.go", after: "b.go", mode: "120000"}}},
	} {
		lines, ok, err := judgeComplexity(git)
		if err == nil || ok || lines != nil || strings.Contains(err.Error(), "\n") {
			t.Errorf("%s: %q %t %v", name, lines, ok, err)
		}
	}
}
