package gofunc

import (
	"go/parser"
	"go/token"
	"strconv"
)

// Imports are the paths a Go source imports, whatever its build constraints. What the parser reads of a source it
// refuses counts.
func Imports(src string) []string {
	file, _ := parser.ParseFile(token.NewFileSet(), "", src, parser.ImportsOnly)
	var paths []string
	for _, spec := range file.Imports {
		if p, err := strconv.Unquote(spec.Path.Value); err == nil {
			paths = append(paths, p)
		}
	}
	return paths
}
