package gate

import (
	"fmt"

	"github.com/Wihrt/mise/harness/internal/domain/gofunc"
	"github.com/Wihrt/mise/harness/internal/domain/rules"
)

// Measurer lists the functions of a Go source with their complexities.
type Measurer func(file, src string) ([]gofunc.Measure, error)

// figures name a function and its measures, as a TOO COMPLEX line and the key of an exception write them.
func figures(m gofunc.Measure) string {
	return fmt.Sprintf("%s cyclomatic=%d cognitive=%d", m.Func.Name, m.Cyclomatic, m.Cognitive)
}

// Complexity refuses the production functions that HEAD brings or makes worse above a complexity threshold since base,
// but those [exceptions.complexity] excuses: its key is `<file> <figures>`, so an approval holds for the measures it
// names only. It returns its lines and whether it refuses nothing; an error when it cannot conclude.
func (g *Gate) Complexity(o Range, measure Measurer) ([]string, bool, error) {
	repo := g.files.Resolve(o.Repo)
	top, err := g.rootOf(repo)
	if err != nil {
		return nil, false, err
	}
	head, err := g.headOf(repo, o.Head)
	if err != nil {
		return nil, false, err
	}
	before, after, _, err := readChanged(g, repo, o.Base, head, measure)
	if err != nil {
		return nil, false, err
	}
	declared, err := (&run{g: g}).declared(repo, head)
	if err != nil {
		return nil, false, err
	}
	l := newLedger(declared.Complexity)
	measured := map[gofunc.Func]gofunc.Measure{}
	// alike counts, by key, the functions of HEAD that answer to it, those left as they were included.
	alike := map[string]int{}
	for _, m := range after {
		measured[m.Func] = m
		key := m.Func.File + " " + figures(m)
		// An approval is for one function: a key that two answer to excuses neither.
		if alike[key]++; alike[key] > 1 {
			delete(declared.Complexity, key)
		}
	}
	for _, m := range gofunc.Worse(before, after) {
		l.judged(m.Func.File+" "+figures(m), fmt.Sprintf("TOO COMPLEX %s:%d %s", rules.Escape(m.Func.File), m.Func.Line, figures(m)))
	}
	// A function changed without being refused needs no exception.
	for _, f := range gofunc.Changed(funcsOf(before), funcsOf(after)) {
		l.judged(f.File+" "+figures(measured[f]), "")
	}
	lines, ok := l.close(heldAt(g, top, head, measure, figures))
	return lines, ok, nil
}

func funcsOf(measures []gofunc.Measure) []gofunc.Func {
	var res []gofunc.Func
	for _, m := range measures {
		res = append(res, m.Func)
	}
	return res
}
