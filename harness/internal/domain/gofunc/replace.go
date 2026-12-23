package gofunc

import (
	"fmt"
	"go/ast"
	"slices"
	"strings"
)

// The labels of the replacements.
const (
	// Zero returns the zero value of every result.
	Zero = "zero"
	// Set returns, for every result, a value that is not its zero value.
	Set = "set"
	// Empty returns at once from a function without result.
	Empty = "empty"
)

// maxCandidates bounds the combinations tried for the results whose type does not say which constant fits.
const maxCandidates = 64

// Replacement is the whole file with the body of one function cut short. Replacements of one label are its candidates,
// in order of preference: the first that compiles is the one to judge.
type Replacement struct{ Label, Source string }

// errorsImport brings errors under a name that no file takes.
const errorsImport = "qgerrors"

// Replacements are the ways to cut short the function f of the source: a statement that returns is put at the head of its
// body, and the original body stays behind it, so that imports and parameters stay used.
func Replacements(src string, f Func) ([]Replacement, error) {
	p, err := parse(f.File, src)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(p.funcs, func(d declared) bool { return d.Name == f.Name && d.Line == f.Line })
	if i < 0 {
		return nil, fmt.Errorf("no function %s at line %d of %s", f.Name, f.Line, f.File)
	}
	decl := p.funcs[i].decl
	// write puts the statement in the body, then the import: the later place first, so that the earlier one holds.
	write := func(label, values string) Replacement {
		statement := "return"
		if values != "" {
			statement += " " + values
		}
		at := p.offset(decl.Body.Lbrace) + 1
		source := src[:at] + "\nif true {\n" + statement + "\n}\n" + src[at:]
		if strings.Contains(values, errorsImport+".") {
			name := p.offset(p.file.Name.End())
			source = source[:name] + "\nimport " + errorsImport + " \"errors\"\n" + source[name:]
		}
		return Replacement{Label: label, Source: source}
	}
	types := p.results(src, decl)
	if len(types) == 0 {
		return []Replacement{write(Empty, "")}, nil
	}
	zeros := make([]string, len(types))
	for i, t := range types {
		zeros[i] = zero(t.text)
	}
	replacements := []Replacement{write(Zero, strings.Join(zeros, ", "))}
	for _, values := range candidates(types) {
		if values != strings.Join(zeros, ", ") {
			replacements = append(replacements, write(Set, values))
		}
	}
	return replacements, nil
}

// result is one result of a function: its type, as an expression and as written.
type result struct {
	expr ast.Expr
	text string
}

// results are the results of a function, one per value.
func (p parsed) results(src string, decl *ast.FuncDecl) []result {
	if decl.Type.Results == nil {
		return nil
	}
	var res []result
	for _, field := range decl.Type.Results.List {
		one := result{expr: field.Type, text: src[p.offset(field.Type.Pos()):p.offset(field.Type.End())]}
		for range max(len(field.Names), 1) {
			res = append(res, one)
		}
	}
	return res
}

func zero(typ string) string { return "*new(" + typ + ")" }

// basic are the values of the predeclared types.
var basic = map[string]string{
	"bool": "true", "string": `"qg"`, "error": errorsImport + `.New("qg")`,
	"int": "1", "int8": "1", "int16": "1", "int32": "1", "int64": "1", "rune": "1",
	"uint": "1", "uint8": "1", "uint16": "1", "uint32": "1", "uint64": "1", "byte": "1", "uintptr": "1",
	"float32": "1", "float64": "1", "complex64": "1", "complex128": "1",
}

// options are the values to try for one result: the one its type gives, else every constant, then the zero value.
func options(r result, src string) []string {
	switch t := r.expr.(type) {
	case *ast.Ident:
		if v, ok := basic[t.Name]; ok {
			return []string{v}
		}
	case *ast.ArrayType:
		if t.Len == nil {
			// The element type is what follows the brackets.
			_, element, _ := strings.Cut(src, "]")
			return []string{src + "{*new(" + element + ")}"}
		}
	case *ast.StarExpr:
		return []string{"new(" + src[1:] + ")"}
	}
	return []string{"1", `"qg"`, "true", zero(src)}
}

// candidates are the lists of values to try, in order: every combination of the options, or, past maxCandidates, the
// same constant for every result.
func candidates(types []result) []string {
	all := [][]string{nil}
	for _, t := range types {
		var next [][]string
		for _, head := range all {
			for _, v := range options(t, t.text) {
				next = append(next, append(slices.Clone(head), v))
			}
		}
		if len(next) > maxCandidates {
			return uniform(types)
		}
		all = next
	}
	res := make([]string, len(all))
	for i, values := range all {
		res[i] = strings.Join(values, ", ")
	}
	return res
}

func uniform(types []result) []string {
	var res []string
	for i := range 4 {
		values := make([]string, len(types))
		for j, t := range types {
			o := options(t, t.text)
			values[j] = o[min(i, len(o)-1)]
		}
		res = append(res, strings.Join(values, ", "))
	}
	return res
}
