// Package complexity measures the functions of a Go source with gocyclo and gocognit. It calls their measure of one
// function, which reads no //gocyclo:ignore nor //gocognit:ignore directive.
package complexity

import (
	"github.com/fzipp/gocyclo"
	"github.com/uudashr/gocognit"

	"github.com/Wihrt/mise/harness/internal/domain/gofunc"
)

// Measures lists every function of a source with its cyclomatic and cognitive complexities.
func Measures(file, src string) ([]gofunc.Measure, error) {
	declarations, err := gofunc.Declarations(file, src)
	if err != nil {
		return nil, err
	}
	var res []gofunc.Measure
	for _, d := range declarations {
		res = append(res, gofunc.Measure{Func: d.Func, Cyclomatic: gocyclo.Complexity(d.Decl), Cognitive: gocognit.Complexity(d.Decl)})
	}
	return res, nil
}
