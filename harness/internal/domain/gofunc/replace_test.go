package gofunc_test

import (
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain/gofunc"
)

// inserted are, per label, the return statements the replacements of the function name put at the head of its body.
func inserted(t *testing.T, src, name string) map[string][]string {
	t.Helper()
	for _, f := range parse(t, "a.go", src) {
		if f.Name != name {
			continue
		}
		replacements, err := gofunc.Replacements(src, f)
		if err != nil {
			t.Fatal(err)
		}
		res := map[string][]string{}
		for _, r := range replacements {
			if _, err := parser.ParseFile(token.NewFileSet(), "a.go", r.Source, 0); err != nil {
				t.Fatalf("%v:\n%s", err, r.Source)
			}
			_, after, _ := strings.Cut(r.Source, "if true {\n")
			statement, rest, _ := strings.Cut(after, "\n}\n")
			if rest == "" {
				t.Fatalf("the original body is gone:\n%s", r.Source)
			}
			res[r.Label] = append(res[r.Label], statement)
		}
		return res
	}
	t.Fatalf("no function %s", name)
	return nil
}

func TestReplacements(t *testing.T) {
	const zero, set = "zero", "set"
	for results, want := range map[string]map[string]string{
		"bool":            {zero: "return *new(bool)", set: "return true"},
		"int":             {zero: "return *new(int)", set: "return 1"},
		"float64":         {zero: "return *new(float64)", set: "return 1"},
		"byte":            {zero: "return *new(byte)", set: "return 1"},
		"uintptr":         {zero: "return *new(uintptr)", set: "return 1"},
		"string":          {zero: "return *new(string)", set: `return "qg"`},
		"error":           {zero: "return *new(error)", set: `return qgerrors.New("qg")`},
		"[]string":        {zero: "return *new([]string)", set: "return []string{*new(string)}"},
		"*T":              {zero: "return *new(*T)", set: "return new(T)"},
		"(int, error)":    {zero: "return *new(int), *new(error)", set: `return 1, qgerrors.New("qg")`},
		"(a, b int)":      {zero: "return *new(int), *new(int)", set: "return 1, 1"},
		"(n int, ok T)":   {zero: "return *new(int), *new(T)", set: `return 1, 1|return 1, "qg"|return 1, true`},
		"[4]int":          {zero: "return *new([4]int)", set: `return 1|return "qg"|return true`},
		"pkg.T":           {zero: "return *new(pkg.T)", set: `return 1|return "qg"|return true`},
		"(x []T, y *[]T)": {zero: "return *new([]T), *new(*[]T)", set: "return []T{*new(T)}, new([]T)"},
	} {
		got := inserted(t, "package m\n\nfunc F() "+results+" { panic(0) }\n", "F")
		if len(got) != 2 || !slices.Equal(got[zero], []string{want[zero]}) {
			t.Errorf("%s: %q", results, got)
		}
		// A named type has one candidate per constant, in order, then the zero value.
		wantSet := strings.Split(want[set], "|")
		if strings.Contains(want[set], "|") {
			if len(got[set]) < len(wantSet) || !slices.Equal(got[set][:len(wantSet)], wantSet) {
				t.Errorf("%s: set %q, want first %q", results, got[set], wantSet)
			}
		} else if !slices.Equal(got[set], wantSet) {
			t.Errorf("%s: set %q, want %q", results, got[set], wantSet)
		}
	}
}

func TestReplacementsOfManyNamedResults(t *testing.T) {
	// Two named results: every pair of candidates, but the zero value of both, which is the other replacement.
	got := inserted(t, "package m\n\nfunc F() (A, B) { panic(0) }\n", "F")["set"]
	if len(got) != 15 || got[1] != `return 1, "qg"` || got[4] != `return "qg", 1` || got[14] != `return *new(A), true` {
		t.Errorf("%d candidates: %q", len(got), got)
	}
	// As many as the bound: all of them are tried.
	got = inserted(t, "package m\n\nfunc F() (A, B, C, int) { panic(0) }\n", "F")["set"]
	if len(got) != 64 {
		t.Errorf("%d candidates", len(got))
	}
	// Too many to try them all: the same constant for every result.
	got = inserted(t, "package m\n\nfunc F() (A, B, C, D, int) { panic(0) }\n", "F")["set"]
	want := []string{"return 1, 1, 1, 1, 1", `return "qg", "qg", "qg", "qg", 1`, "return true, true, true, true, 1",
		"return *new(A), *new(B), *new(C), *new(D), 1"}
	if !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}

func TestReplacementsWithoutResult(t *testing.T) {
	got := inserted(t, "package m\n\nfunc F() { println() }\n", "F")
	if len(got) != 1 || !slices.Equal(got["empty"], []string{"return"}) {
		t.Errorf("%q", got)
	}
}

func TestReplacementsOfGenericMethodWithImports(t *testing.T) {
	src := "//go:build linux\n\n// Package m.\npackage m // m\n\nimport \"errors\"\n\ntype G[T any] struct{}\n\n" +
		"func (g G[T]) Get() (T, error) { var z T; return z, errors.New(\"x\") }\n\nfunc Other() {}\n"
	got := inserted(t, src, "G.Get")
	if got["set"][0] != `return 1, qgerrors.New("qg")` || got["zero"][0] != "return *new(T), *new(error)" {
		t.Errorf("%q", got)
	}
	replacements, err := gofunc.Replacements(src, parse(t, "a.go", src)[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range replacements {
		if imported := strings.Contains(r.Source, "import qgerrors \"errors\""); imported != strings.Contains(r.Source, "qgerrors.New") {
			t.Errorf("%s: import %t:\n%s", r.Label, imported, r.Source)
		}
		if !strings.HasPrefix(r.Source, "//go:build linux\n") {
			t.Errorf("the constraint is gone:\n%s", r.Source)
		}
	}
}

func TestReplacementsOfAnUnknownFunction(t *testing.T) {
	src := "package m\n\nfunc F() {}\n"
	for _, f := range []gofunc.Func{{Name: "G", Line: 3}, {Name: "F", Line: 4}} {
		if _, err := gofunc.Replacements(src, f); err == nil {
			t.Errorf("%v: no error", f)
		}
	}
	if _, err := gofunc.Replacements("nope", gofunc.Func{}); err == nil {
		t.Error("no error for a source that is not Go")
	}
}
