package complexity_test

import (
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/adapters/complexity"
)

// TestMeasures: a chain of n ifs is cyclomatic n+1 and cognitive n; the directives of both libraries change nothing,
// and the functions the runtime calls are measured too.
func TestMeasures(t *testing.T) {
	body := "{\n" + strings.Repeat("if true {\n}\n", 11) + "}\n\n"
	src := "package main\n\n//gocyclo:ignore\n//gocognit:ignore\nfunc F() " + body +
		"func init() " + body + "func main() " + body + "func _() " + body +
		// A literal of a package variable is measured too.
		"var V = func() " + body
	measures, err := complexity.Measures("a.go", src)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, m := range measures {
		names = append(names, m.Func.Name)
		if m.Cyclomatic != 12 || m.Cognitive != 11 {
			t.Errorf("%s: cyclomatic=%d cognitive=%d", m.Func.Name, m.Cyclomatic, m.Cognitive)
		}
	}
	if got := strings.Join(names, " "); got != "F init main _ V" {
		t.Errorf("measured %q", got)
	}
}

func TestMeasuresError(t *testing.T) {
	if measures, err := complexity.Measures("a.go", "not go"); err == nil || measures != nil {
		t.Errorf("%v %v", measures, err)
	}
}

// TestMeasuresLiteralAsItsFunction: a function rewritten as a variable keeps its measures.
func TestMeasuresLiteralAsItsFunction(t *testing.T) {
	body := "(n int) int {\nif n > 0 {\nreturn 1\n}\nreturn n\n}\n"
	for _, src := range []string{"package m\n\nfunc F" + body, "package m\n\nvar F = func" + body} {
		measures, err := complexity.Measures("a.go", src)
		if err != nil || len(measures) != 1 || measures[0].Func.Name != "F" || measures[0].Cyclomatic != 2 || measures[0].Cognitive != 1 {
			t.Errorf("%v %+v", err, measures)
		}
	}
}
