package gate

import (
	"fmt"

	"github.com/Wihrt/mise/harness/internal/domain/gofunc"
	"github.com/Wihrt/mise/harness/internal/domain/rules"
)

// Measurer lists the functions of a Go source with their complexities.
type Measurer func(file, src string) ([]gofunc.Measure, error)

// Complexity refuses the production functions that HEAD brings or makes worse above a complexity threshold since base,
// but those [exceptions.complexity] excuses. It returns its lines and whether it refuses nothing; an error when it
// cannot conclude.
func (g *Gate) Complexity(o Range, measure Measurer) ([]string, bool, error) {
	repo := g.files.Resolve(o.Repo)
	top, err := g.rootOf(repo)
	if err != nil {
		return nil, false, err
	}
	before, after, _, err := readChanged(g, repo, o.Base, measure)
	if err != nil {
		return nil, false, err
	}
	declared, err := (&run{g: g}).declared(repo)
	if err != nil {
		return nil, false, err
	}
	l := newLedger(declared.Complexity)
	for _, m := range gofunc.Worse(before, after) {
		l.judged(m.Func.File+" "+m.Func.Name, fmt.Sprintf("TOO COMPLEX %s:%d %s cyclomatic=%d cognitive=%d",
			rules.Escape(m.Func.File), m.Func.Line, m.Func.Name, m.Cyclomatic, m.Cognitive))
	}
	// A function changed without being refused needs no exception.
	for _, f := range gofunc.Changed(funcsOf(before), funcsOf(after)) {
		l.judged(f.File+" "+f.Name, "")
	}
	lines, ok := l.close(heldAt(g, top, measure, func(m gofunc.Measure) string { return m.Func.Name }))
	return lines, ok, nil
}

func funcsOf(measures []gofunc.Measure) []gofunc.Func {
	var res []gofunc.Func
	for _, m := range measures {
		res = append(res, m.Func)
	}
	return res
}
