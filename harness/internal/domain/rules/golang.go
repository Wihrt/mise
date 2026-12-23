package rules

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// declaration is a top-level declaration of a Go file, or one of its imports.
type declaration struct {
	// text is what it says, with its documentation; test names the function go test runs, if it is one.
	text, test string
	// acts holds for init, TestMain and var, which change what the tests there were do.
	acts, imported bool
}

// declarations reads a Go file; each import counts by itself: adding one rewrites the declaration that holds the others.
func declarations(source string) ([]declaration, bool) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "", source, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, false
	}
	var found []declaration
	text := func(from, to token.Pos) string { return source[files.Position(from).Offset:files.Position(to).Offset] }
	for _, decl := range file.Decls {
		if imports, ok := decl.(*ast.GenDecl); ok && imports.Tok == token.IMPORT {
			for _, spec := range imports.Specs {
				found = append(found, declaration{text: "import " + text(spec.Pos(), spec.End()), imported: true})
			}
			continue
		}
		found = append(found, declaration{text: text(documented(decl), decl.End()), test: testName(decl), acts: acts(decl)})
	}
	return found, true
}

func acts(decl ast.Decl) bool {
	switch d := decl.(type) {
	case *ast.FuncDecl:
		return d.Recv == nil && (d.Name.Name == "init" || d.Name.Name == "TestMain")
	case *ast.GenDecl:
		return d.Tok == token.VAR
	}
	return false
}

// parameters are those go test gives each kind of test; an example takes none.
var parameters = map[string]string{"Test": "T", "Benchmark": "B", "Fuzz": "F", "Example": ""}

// testName names the function go test runs: a prefix then no lower case letter, and the exact signature.
func testName(decl ast.Decl) string {
	d, ok := decl.(*ast.FuncDecl)
	if !ok || d.Recv != nil || d.Type.TypeParams != nil || d.Type.Results != nil {
		return ""
	}
	for prefix, parameter := range parameters {
		rest, found := strings.CutPrefix(d.Name.Name, prefix)
		first, _ := utf8.DecodeRuneInString(rest)
		if found && !unicode.IsLower(first) && takesOnly(d.Type.Params.List, parameter) {
			return d.Name.Name
		}
	}
	return ""
}

// takesOnly tells whether the parameters are one *testing.<name>, or none for an empty name.
func takesOnly(params []*ast.Field, name string) bool {
	if name == "" || len(params) != 1 || len(params[0].Names) > 1 {
		return name == "" && len(params) == 0
	}
	star, ok := params[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	selector, ok := star.X.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := selector.X.(*ast.Ident)
	return ok && pkg.Name == "testing" && selector.Sel.Name == name
}

// documented is where a declaration begins with its documentation.
func documented(decl ast.Decl) token.Pos {
	switch d := decl.(type) {
	case *ast.FuncDecl:
		if d.Doc != nil {
			return d.Doc.Pos()
		}
	case *ast.GenDecl:
		if d.Doc != nil {
			return d.Doc.Pos()
		}
	}
	return decl.Pos()
}

// keeps tells whether kept holds every declaration of old, and no init, TestMain nor var more.
func keeps(old, kept []declaration) bool {
	texts, runs := map[string]int{}, 0
	for _, d := range kept {
		texts[d.text]++
		if d.acts {
			runs++
		}
	}
	for _, d := range old {
		if texts[d.text] == 0 {
			return false
		}
		texts[d.text]--
		if d.acts {
			runs--
		}
	}
	// The old ones are all kept: what is left of the count is new.
	return runs <= 0
}

// keepsGo is false when a version cannot be read.
func keepsGo(before, after string) bool {
	old, readOld := declarations(before)
	kept, readNew := declarations(after)
	return readOld && readNew && keeps(old, kept)
}

// references are the names a Go file uses, those of its functions apart; a comment uses none.
func references(source string) map[string]bool {
	found := map[string]bool{}
	file, err := parser.ParseFile(token.NewFileSet(), "", source, parser.SkipObjectResolution)
	if err != nil {
		return found
	}
	declared := map[*ast.Ident]bool{}
	ast.Inspect(file, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.FuncDecl:
			declared[n.Name] = true
		case *ast.Ident:
			found[n.Name] = found[n.Name] || !declared[n]
		}
		return true
	})
	return found
}

// keepsGoHelpers leaves aside the tests whose name neither used finds nor the file uses, before or after. Without
// anything else there, the imports serve the tests only.
func keepsGoHelpers(before, after string, used func(name string) bool) bool {
	old, readOld := declarations(before)
	kept, readNew := declarations(after)
	was, is := references(before), references(after)
	old = slices.DeleteFunc(old, func(d declaration) bool {
		return d.test != "" && !used(d.test) && !was[d.test] && !is[d.test]
	})
	if !slices.ContainsFunc(old, func(d declaration) bool { return !d.imported }) {
		old = nil
	}
	return readOld && readNew && keeps(old, kept)
}
