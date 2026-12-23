package gate

import (
	"errors"
	"fmt"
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
	return New(committing{git, files}, files, nil, nil).Complexity(Range{Repo: "top", Base: "base"}, measured)
}

// TestComplexityExceptions: an exception with a reason excuses a function refused with the measures its key holds, and
// no other. It is stale when the function it names was changed without needing it, has other measures, or is not there.
func TestComplexityExceptions(t *testing.T) {
	const eleven, ten = "xxxxxxxxxxx", "xxxxxxxxxx"
	// key is the key of an exception, at the measures the fake gives.
	key := func(function string, cyclomatic int) string {
		return fmt.Sprintf("%s cyclomatic=%d cognitive=2", function, cyclomatic)
	}
	entry := func(function string, cyclomatic int, reason string) string {
		return fmt.Sprintf("%q = %q\n", key(function, cyclomatic), reason)
	}
	stack := func(entries string) fakeFiles {
		return fakeFiles{"top/stack.toml": "[exceptions.complexity]\n" + entries, "top/other.go": "Kept " + eleven,
			"top/bad.go": "broken", "top/a.go": "F " + eleven,
			"top/b.go": "F " + eleven + "x", "top/c.go": "F " + ten}
	}
	grown := bodiesGit{changes: []change{{path: "a.go", after: "F " + eleven}}}
	refused := func(function string, line, cyclomatic int) string {
		file, name, _ := strings.Cut(function, " ")
		return fmt.Sprintf("TOO COMPLEX %s:%d %s", file, line, key(name, cyclomatic))
	}
	inits := bodiesGit{changes: []change{{path: "a.go", after: "init " + eleven + "\ninit " + eleven + "x\ninit x"}}}
	for name, c := range map[string]struct {
		git     bodiesGit
		entries string
		ok      bool
		want    []string
	}{
		"excused": {grown, entry("a.go F", 11, " renamed "), true, []string{"EXCEPTION " + key("a.go F", 11) + " renamed"}},
		"blank":   {grown, entry("a.go F", 11, " "), false, []string{refused("a.go F", 1, 11)}},
		// An approval does not cover what the function grows to.
		"other measures": {bodiesGit{changes: []change{{path: "b.go", before: "F " + eleven, after: "F " + eleven + "x"}}},
			entry("b.go F", 11, "r"), false, []string{refused("b.go F", 1, 12), "STALE EXCEPTION " + key("b.go F", 11)}},
		"without measures": {grown, `"a.go F" = "r"`, false, []string{refused("a.go F", 1, 11), "STALE EXCEPTION a.go F"}},
		"changed, not needed": {bodiesGit{changes: []change{{path: "c.go", before: "F " + eleven, after: "F " + ten}}},
			entry("c.go F", 10, "r"), false, []string{"STALE EXCEPTION " + key("c.go F", 10)}},
		// Untouched functions keep their exception, in a file the range changes or not, at the same measures only.
		"left alone": {bodiesGit{changes: []change{{path: "a.go", before: "F " + eleven, after: "F " + eleven + "\nG x"}}},
			entry("a.go F", 11, "r") + entry("other.go Kept", 11, "r"), true, nil},
		"left alone at other measures": {bodiesGit{}, entry("other.go Kept", 12, "r"), false,
			[]string{"STALE EXCEPTION " + key("other.go Kept", 12)}},
		"gone": {bodiesGit{}, entry("other.go Gone", 11, "r") + entry("none.go F", 11, "r") + entry("bad.go F", 11, "r") +
			`"nospace" = "r"`, false, []string{"STALE EXCEPTION " + key("bad.go F", 11), "STALE EXCEPTION " + key("none.go F", 11),
			"STALE EXCEPTION nospace", "STALE EXCEPTION " + key("other.go Gone", 11)}},
		// Of two of a name, each needs its own key.
		"one key for two of a name": {inits, entry("a.go init", 11, "r"), false,
			[]string{"EXCEPTION " + key("a.go init", 11) + " r", refused("a.go init", 2, 12)}},
		"a key for each": {inits, entry("a.go init", 11, "r") + entry("a.go init", 12, "s"), true,
			[]string{"EXCEPTION " + key("a.go init", 11) + " r", "EXCEPTION " + key("a.go init", 12) + " s"}},
		// One approval is for one function: two of the file with the name and the measures of the key share none,
		// whether the other is new or was there already.
		"two new for one key": {bodiesGit{changes: []change{{path: "a.go", after: "init " + eleven + "\ninit " + eleven}}},
			entry("a.go init", 11, "r"), false, []string{refused("a.go init", 1, 11), refused("a.go init", 2, 11)}},
		"a second one added": {bodiesGit{changes: []change{{path: "a.go", before: "_ " + eleven, after: "_ " + eleven + "\n_ " + eleven}}},
			entry("a.go _", 11, "r"), false, []string{refused("a.go _", 2, 11)}},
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
