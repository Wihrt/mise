package gofunc_test

import (
	"slices"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain/gofunc"
)

func measure(file, name, source string, cyclomatic, cognitive int) gofunc.Measure {
	return gofunc.Measure{Func: gofunc.Func{File: file, Name: name, Source: source}, Cyclomatic: cyclomatic, Cognitive: cognitive}
}

// TestWorse: each case is a range, by what it changes and the functions it refuses.
func TestWorse(t *testing.T) {
	type list = []gofunc.Measure
	for name, c := range map[string]struct {
		before, after list
		want          []string
	}{
		"new above cyclomatic": {nil, list{measure("p/a.go", "F", "a", 11, 10)}, []string{"p/a.go F"}},
		"new above cognitive":  {nil, list{measure("p/a.go", "F", "a", 10, 16)}, []string{"p/a.go F"}},
		"new at both":          {nil, list{measure("p/a.go", "F", "a", 10, 15)}, nil},
		"14 to 20": {list{measure("p/a.go", "F", "a", 14, 14)}, list{measure("p/a.go", "F", "b", 20, 14)},
			[]string{"p/a.go F"}},
		"cognitive grows alone": {list{measure("p/a.go", "F", "a", 2, 20)}, list{measure("p/a.go", "F", "b", 2, 21)},
			[]string{"p/a.go F"}},
		"14 to 14": {list{measure("p/a.go", "F", "a", 14, 20)}, list{measure("p/a.go", "F", "b", 14, 20)}, nil},
		"20 to 12": {list{measure("p/a.go", "F", "a", 20, 30)}, list{measure("p/a.go", "F", "b", 12, 16)}, nil},
		"9 to 10":  {list{measure("p/a.go", "F", "a", 9, 9)}, list{measure("p/a.go", "F", "b", 10, 10)}, nil},
		// A measure that grows under its threshold does not refuse what the other, above, leaves alone.
		"grows under, stays above": {list{measure("p/a.go", "F", "a", 14, 3)}, list{measure("p/a.go", "F", "b", 14, 4)}, nil},
		"moved":                    {list{measure("p/a.go", "F", "a", 14, 14)}, list{measure("p/b.go", "F", "a", 14, 14)}, nil},
		"moved and simplified": {list{measure("p/a.go", "F", "a", 14, 14)},
			list{measure("p/b.go", "F", "b", 13, 13)}, nil},
		"moved to another package": {list{measure("p/a.go", "F", "a", 14, 14)}, list{measure("q/a.go", "F", "a", 14, 14)},
			[]string{"q/a.go F"}},
		"a function of the base excuses one": {list{measure("p/a.go", "F", "a", 14, 14)},
			list{measure("p/b.go", "F", "a", 14, 14), measure("p/c.go", "F", "a", 14, 14)}, []string{"p/c.go F"}},
		// The function left as it was is paired first: the one that grew is held against the other.
		"two of a name": {list{measure("p/a.go", "init", "big", 20, 20), measure("p/a.go", "init", "small", 1, 0)},
			list{measure("p/a.go", "init", "grown", 20, 20), measure("p/a.go", "init", "big", 20, 20)}, []string{"p/a.go init"}},
		// The same file is looked at before its folder.
		"one file per build": {list{measure("p/b.go", "F", "b", 30, 30), measure("p/a.go", "F", "a", 11, 11)},
			list{measure("p/a.go", "F", "c", 12, 12), measure("p/b.go", "F", "d", 30, 30)}, []string{"p/a.go F"}},
	} {
		var got []string
		for _, m := range gofunc.Worse(c.before, c.after) {
			got = append(got, m.Func.File+" "+m.Func.Name)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: worse %q, want %q", name, got, c.want)
		}
	}
}

func TestDeclarations(t *testing.T) {
	declarations, err := gofunc.Declarations("main.go",
		"package main\n\nfunc init() {}\n\nfunc main() {}\n\nfunc _() {}\n\nfunc external()\n")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range declarations {
		if d.Decl.Name.Name != d.Name || d.File != "main.go" {
			t.Errorf("%+v", d)
		}
		got = append(got, d.Name)
	}
	if !slices.Equal(got, []string{"init", "main", "_"}) {
		t.Errorf("declarations %q", got)
	}
	if _, err := gofunc.Declarations("a.go", "not go"); err == nil {
		t.Error("no error")
	}
}
