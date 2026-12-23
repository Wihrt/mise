package gate

import (
	"fmt"

	"github.com/Wihrt/mise/harness/internal/domain/gofunc"
	"github.com/Wihrt/mise/harness/internal/domain/rules"
)

// Measurer lists the functions of a Go source with their complexities.
type Measurer func(file, src string) ([]gofunc.Measure, error)

// Complexity refuses the production functions that HEAD brings or makes worse above a complexity threshold since base.
// It returns its lines and whether it refuses nothing; an error when it cannot conclude.
func (g *Gate) Complexity(o Range, measure Measurer) ([]string, bool, error) {
	before, after, _, err := readChanged(g, g.files.Resolve(o.Repo), o.Base, measure)
	if err != nil {
		return nil, false, err
	}
	var lines []string
	for _, m := range gofunc.Worse(before, after) {
		lines = append(lines, fmt.Sprintf("TOO COMPLEX %s:%d %s cyclomatic=%d cognitive=%d",
			rules.Escape(m.Func.File), m.Func.Line, m.Func.Name, m.Cyclomatic, m.Cognitive))
	}
	return lines, len(lines) == 0, nil
}
