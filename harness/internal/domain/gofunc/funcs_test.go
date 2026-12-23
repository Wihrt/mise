package gofunc_test

import (
	"slices"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain/gofunc"
)

func parse(t *testing.T, file, src string) []gofunc.Func {
	t.Helper()
	funcs, err := gofunc.Parse(file, src)
	if err != nil {
		t.Fatal(err)
	}
	return funcs
}

func names(funcs []gofunc.Func) []string {
	var res []string
	for _, f := range funcs {
		res = append(res, f.Name)
	}
	return res
}

func TestParse(t *testing.T) {
	src := `package m

type T struct{}

type G[K comparable, V any] struct{}

func (T) Value() {}

func (t *T) Pointer() {}

func (g *G[K, V]) Generic() {}

func (g G[K, V]) Paren() {}

func init() {}

func main() {}

func (T) init() {}

func _() {}

func (T) _() {}

func external()

func Plain() {}
`
	got := names(parse(t, "a.go", src))
	want := []string{"T.Value", "T.Pointer", "G.Generic", "G.Paren", "main", "T.init", "Plain"}
	if !slices.Equal(got, want) {
		t.Errorf("names %q, want %q", got, want)
	}
}

func TestParseMainPackage(t *testing.T) {
	funcs := parse(t, "main.go", "package main\n\nfunc main() {}\n\nfunc run() {}\n")
	if got := names(funcs); !slices.Equal(got, []string{"run"}) {
		t.Errorf("names %q", got)
	}
	if f := funcs[0]; f.File != "main.go" || f.Line != 5 {
		t.Errorf("run at %s:%d", f.File, f.Line)
	}
}

func TestParseBodyShapes(t *testing.T) {
	funcs := parse(t, "a.go", "package m\n\nfunc A() {\n\t// nothing\n}\n\nfunc B() int { return 1 }\n\nfunc C() { println() }\n")
	for i, want := range []struct{ empty, returns bool }{{true, false}, {false, true}, {false, false}} {
		if f := funcs[i]; f.Empty != want.empty || f.OnlyReturns != want.returns {
			t.Errorf("%s: empty %t, only returns %t", f.Name, f.Empty, f.OnlyReturns)
		}
	}
}

func TestParseError(t *testing.T) {
	if _, err := gofunc.Parse("a.go", "not go"); err == nil {
		t.Error("no error")
	}
}

func TestChanged(t *testing.T) {
	before := append(
		parse(t, "p/a.go", "package p\n\nfunc Same() int { return 1 }\n\nfunc Modified() int { return 1 }\n\n"+
			"func Commented() int { return 1 }\n\nfunc Moved() int { return 1 }\n\nfunc Across() int { return 1 }\n"),
		parse(t, "p/twin.go", "package p\n\nfunc Twin() int { return 2 }\n")...)
	after := append(
		parse(t, "p/a.go", "package p\n\nfunc Same() int { return 1 }\n\nfunc Modified() int { return 2 }\n\n"+
			"// A new comment.\nfunc Commented() int {\n\treturn 1 // why\n}\n\nfunc Added() {}\n\nfunc Twin() int { return 2 }\n"),
		append(parse(t, "p/b.go", "package p\n\nfunc Moved() int { return 1 }\n"),
			append(parse(t, "q/b.go", "package q\n\nfunc Across() int { return 1 }\n"),
				parse(t, "p/twin.go", "package p\n\nfunc Twin() int { return 2 }\n")...)...)...)

	got := gofunc.Changed(before, after)

	var where []string
	for _, f := range got {
		where = append(where, f.File+" "+f.Name)
	}
	// Twin of a.go is a second copy: the one before is spent by twin.go, which keeps it.
	want := []string{"p/a.go Modified", "p/a.go Added", "p/a.go Twin", "q/b.go Across"}
	if !slices.Equal(where, want) {
		t.Errorf("changed %q, want %q", where, want)
	}
}

func TestChangedLayoutOnly(t *testing.T) {
	before := parse(t, "a.go", "package p\n\nfunc F() { x := g(1, 2); h(x) }\n")
	after := parse(t, "a.go", "package p\n\nfunc F() {\n\tx := g(1,\n\t\t2)\n\th(x) // why\n}\n")
	if got := gofunc.Changed(before, after); len(got) != 0 {
		t.Errorf("changed %v", got)
	}
	// What starts a line counts.
	other := parse(t, "a.go", "package p\n\nfunc F() {\n\tx := g(1, 2)\n\ti(x)\n}\n")
	if got := gofunc.Changed(before, other); len(got) != 1 {
		t.Errorf("changed %v", got)
	}
}

func TestChangedCopies(t *testing.T) {
	const src = "package p\n\nfunc F() {}\n"
	one := parse(t, "p/a.go", src)
	for name, after := range map[string][]gofunc.Func{
		// The copy that stayed accounts for the only function of the base.
		"one stayed": append(parse(t, "p/a.go", src), parse(t, "p/b.go", src)...),
		"both moved": append(parse(t, "p/b.go", src), parse(t, "p/c.go", src)...),
	} {
		if got := gofunc.Changed(one, after); len(got) != 1 {
			t.Errorf("%s: changed %v", name, got)
		}
	}
}
