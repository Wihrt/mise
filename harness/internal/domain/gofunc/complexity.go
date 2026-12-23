package gofunc

import (
	"cmp"
	"go/ast"
	"path"
	"slices"
	"strconv"
	"strings"
)

// The thresholds of the two complexities.
const (
	maxCyclomatic = 10
	maxCognitive  = 15
)

// Measure is the two complexities of a function.
type Measure struct {
	Func                  Func
	Cyclomatic, Cognitive int
}

// Declaration is a function and its syntax tree.
type Declaration struct {
	Func
	Decl *ast.FuncDecl
}

// Declarations lists every function of a file that has a body, those Parse leaves out included: code hides there too.
// The outermost function literals of the variables of the package are among them, each under the name of its variable,
// numbered from 1 when the variable holds several.
func Declarations(file, src string) ([]Declaration, error) {
	p, err := read(file, src, func(string, *ast.FuncDecl) bool { return false })
	if err != nil {
		return nil, err
	}
	var res []Declaration
	for _, f := range p.funcs {
		res = append(res, Declaration{Func: f.Func, Decl: f.decl})
	}
	for _, decl := range p.file.Decls {
		if vars, ok := decl.(*ast.GenDecl); ok {
			res = append(res, p.literals(file, src, vars)...)
		}
	}
	slices.SortStableFunc(res, func(a, b Declaration) int { return cmp.Compare(a.Decl.Pos(), b.Decl.Pos()) })
	return res, nil
}

// literals are the function literals of the values of a declaration, each as the function its variable would be.
func (p parsed) literals(file, src string, decl *ast.GenDecl) []Declaration {
	var res []Declaration
	for _, spec := range decl.Specs {
		values, ok := spec.(*ast.ValueSpec)
		if !ok {
			continue
		}
		for i, value := range values.Values {
			// One value may initialise several variables: it goes under the first. A file the compiler never reads may
			// hold more values than variables: they go under the last.
			variable, found := values.Names[min(i, len(values.Names)-1)].Name, outermost(value)
			for n, lit := range found {
				f := Func{File: file, Name: variable, Line: p.fset.PositionFor(lit.Pos(), false).Line,
					Source: lexemes(src[p.offset(lit.Pos()):p.offset(lit.End())])}
				if len(found) > 1 {
					f.Name += "." + strconv.Itoa(n+1)
				}
				res = append(res, Declaration{Func: f, Decl: &ast.FuncDecl{Name: ast.NewIdent(variable), Type: lit.Type, Body: lit.Body}})
			}
		}
	}
	return res
}

// outermost are the function literals of an expression that no other one holds.
func outermost(value ast.Expr) []*ast.FuncLit {
	var res []*ast.FuncLit
	ast.Inspect(value, func(n ast.Node) bool {
		lit, ok := n.(*ast.FuncLit)
		if ok {
			res = append(res, lit)
		}
		return !ok
	})
	return res
}

// Worse are the functions of after with a complexity above its threshold that before does not hold, or holds with a
// lower one.
func Worse(before, after []Measure) []Measure {
	var worse []Measure
	for i, old := range pair(before, after) {
		m := after[i]
		// A function that was not there had no complexity.
		if grew(old.Cyclomatic, m.Cyclomatic, maxCyclomatic) || grew(old.Cognitive, m.Cognitive, maxCognitive) {
			worse = append(worse, m)
		}
	}
	return worse
}

func grew(before, after, limit int) bool { return after > limit && after > before }

// likeness are the ways two functions are the same one, the surest first: as it was in its file, or in its folder;
// then changed, in its file or in its folder; then as it was, anywhere: what is left of before by then has left its
// place.
var likeness = []func(f Func) Func{
	func(f Func) Func { return Func{File: f.File, Name: variable(f.Name), Source: f.Source} },
	func(f Func) Func { return Func{File: path.Dir(f.File), Name: variable(f.Name), Source: f.Source} },
	func(f Func) Func { return Func{File: f.File, Name: f.Name} },
	func(f Func) Func { return Func{File: place(f), Name: f.Name} },
	func(f Func) Func { return Func{Name: variable(f.Name), Source: f.Source} },
}

// variable is a name without the number of a literal: one added before another shifts it.
func variable(name string) string {
	head, number, found := strings.Cut(name, ".")
	if _, err := strconv.Atoi(number); found && err == nil {
		return head
	}
	return name
}

// place is where a changed function may be looked for: its folder, or its file alone for init and _, which many
// functions of a folder are named.
func place(f Func) string {
	if name := variable(f.Name); name == "init" || name == "_" || strings.HasSuffix(name, "._") {
		return f.File
	}
	return path.Dir(f.File)
}

// pair gives, for each function of after, the one of before it was, the zero Measure for none. A function of before
// accounts for one of after only.
func pair(before, after []Measure) []Measure {
	res, paired, spent := make([]Measure, len(after)), make([]bool, len(after)), make([]bool, len(before))
	for _, key := range likeness {
		free := map[Func][]int{}
		for i, m := range before {
			if !spent[i] {
				free[key(m.Func)] = append(free[key(m.Func)], i)
			}
		}
		for i, m := range after {
			k := key(m.Func)
			if paired[i] || len(free[k]) == 0 {
				continue
			}
			res[i], paired[i], spent[free[k][0]] = before[free[k][0]], true, true
			free[k] = free[k][1:]
		}
	}
	return res
}
