package gofunc_test

import (
	"fmt"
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
		"moved to another package": {list{measure("p/a.go", "F", "a", 14, 14)}, list{measure("q/a.go", "F", "a", 14, 14)}, nil},
		"moved to another package and changed": {list{measure("p/a.go", "F", "a", 14, 14)},
			list{measure("q/a.go", "F", "b", 14, 14)}, []string{"q/a.go F"}},
		// A function changed where it was did not leave: its old text excuses no copy elsewhere.
		"copied away, changed here": {list{measure("p/a.go", "F", "a", 14, 14)},
			list{measure("p/a.go", "F", "b", 14, 14), measure("q/a.go", "F", "a", 14, 14)}, []string{"q/a.go F"}},
		// init and _ are many of a name: another file of the folder says nothing of them.
		"init moved and changed": {list{measure("p/a.go", "init", "a", 20, 20)}, list{measure("p/b.go", "init", "b", 20, 20)},
			[]string{"p/b.go init"}},
		"_ moved and changed": {list{measure("p/a.go", "_", "a", 20, 20)}, list{measure("p/b.go", "_", "b", 20, 20)},
			[]string{"p/b.go _"}},
		"literal of _ moved and changed": {list{measure("p/a.go", "_.2", "a", 20, 20)}, list{measure("p/b.go", "_.2", "b", 20, 20)},
			[]string{"p/b.go _.2"}},
		"method of _ moved and changed": {list{measure("p/a.go", "T._", "a", 20, 20)}, list{measure("p/b.go", "T._", "b", 20, 20)},
			[]string{"p/b.go T._"}},
		"init moved as it was":  {list{measure("p/a.go", "init", "a", 20, 20)}, list{measure("p/b.go", "init", "a", 20, 20)}, nil},
		"init changed in place": {list{measure("p/a.go", "init", "a", 20, 20)}, list{measure("p/a.go", "init", "b", 20, 20)}, nil},
		// A literal added before another shifts its number, not what it was.
		"a literal added first": {list{measure("p/a.go", "V", "a", 20, 20)},
			list{measure("p/a.go", "V.1", "new", 11, 11), measure("p/a.go", "V.2", "a", 20, 20)}, []string{"p/a.go V.1"}},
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

// TestDeclarationsLiterals: the outermost literals of the variables of a package, wherever they stand in the value.
func TestDeclarationsLiterals(t *testing.T) {
	declarations, err := gofunc.Declarations("a.go", `package m

var One = func() { _ = func() {} }

var (
	Two = f(func() {}, T{x: func() {}})
	A, B = 1, map[string]func(){"k": func() {}}
	C, D = g(func() {})
	_ = func() {}
)

func F() { var inner = func() {}; _ = inner }

const c = 1
`)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range declarations {
		if d.Decl.Body == nil || d.Decl.Type == nil || d.File != "a.go" || d.Source == "" {
			t.Errorf("%+v", d)
		}
		got = append(got, fmt.Sprintf("%s:%d", d.Name, d.Line))
	}
	want := []string{"One:3", "Two.1:6", "Two.2:6", "B:7", "C:8", "_:9", "F:12"}
	if !slices.Equal(got, want) {
		t.Errorf("declarations %q, want %q", got, want)
	}
	// Each stands for a declaration named as its variable.
	if declarations[0].Decl.Name.Name != "One" || declarations[1].Decl.Name.Name != "Two" {
		t.Errorf("%s %s", declarations[0].Decl.Name, declarations[1].Decl.Name)
	}
}

// TestDeclarationsMoreValuesThanVariables: a file a build constraint keeps from the compiler still parses.
func TestDeclarationsMoreValuesThanVariables(t *testing.T) {
	declarations, err := gofunc.Declarations("a.go", "//go:build never\n\npackage m\n\nvar a, b = 1, 2, func() {}\n")
	if err != nil || len(declarations) != 1 || declarations[0].Name != "b" {
		t.Errorf("%v %+v", err, declarations)
	}
}
