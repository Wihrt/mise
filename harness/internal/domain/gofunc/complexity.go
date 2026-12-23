package gofunc

import (
	"go/ast"
	"path"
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
func Declarations(file, src string) ([]Declaration, error) {
	p, err := read(file, src, func(string, *ast.FuncDecl) bool { return false })
	if err != nil {
		return nil, err
	}
	var res []Declaration
	for _, f := range p.funcs {
		res = append(res, Declaration{Func: f.Func, Decl: f.decl})
	}
	return res, nil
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

// likeness are the ways two functions are the same one, the surest first: as it was in its file, or in its folder; then
// changed, in its file or in its folder.
var likeness = []func(f Func) Func{
	func(f Func) Func { return identity(f, f.File) },
	func(f Func) Func { return identity(f, path.Dir(f.File)) },
	func(f Func) Func { return Func{File: f.File, Name: f.Name} },
	func(f Func) Func { return Func{File: path.Dir(f.File), Name: f.Name} },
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
