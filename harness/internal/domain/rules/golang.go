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
	// key names what is declared, text is what it says, with its documentation.
	key, text string
	// acts holds for init, TestMain and var, which change what the tests there were do; test for a function go test runs.
	acts, test, imported bool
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
				one := "import " + text(spec.Pos(), spec.End())
				found = append(found, declaration{key: one, text: one, imported: true})
			}
			continue
		}
		one := describe(decl)
		one.text = text(documented(decl), decl.End())
		found = append(found, one)
	}
	return found, true
}

// describe names a declaration that is not an import.
func describe(decl ast.Decl) declaration {
	if d, ok := decl.(*ast.FuncDecl); ok {
		name := d.Name.Name
		if d.Recv != nil {
			// a method is named apart from a function, by its receiver
			return declaration{key: "method " + receiver(d.Recv.List[0].Type) + " " + name}
		}
		return declaration{key: name, acts: name == "init" || name == "TestMain", test: runsAsTest(name)}
	}
	d, ok := decl.(*ast.GenDecl)
	if !ok {
		return declaration{}
	}
	var names []string
	for _, spec := range d.Specs {
		switch s := spec.(type) {
		case *ast.ValueSpec:
			for _, name := range s.Names {
				names = append(names, name.Name)
			}
		case *ast.TypeSpec:
			names = append(names, s.Name.Name)
		}
	}
	return declaration{key: strings.Join(names, ","), acts: d.Tok == token.VAR}
}

func receiver(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.StarExpr:
		return receiver(t.X)
	case *ast.IndexExpr:
		return receiver(t.X)
	case *ast.IndexListExpr:
		return receiver(t.X)
	case *ast.Ident:
		return t.Name
	}
	return ""
}

// runsAsTest follows go test: a prefix, then no lower case letter. TestMain runs around the tests: it is not one.
func runsAsTest(name string) bool {
	if name == "TestMain" {
		return false
	}
	return slices.ContainsFunc([]string{"Test", "Benchmark", "Fuzz", "Example"}, func(prefix string) bool {
		rest, ok := strings.CutPrefix(name, prefix)
		first, _ := utf8.DecodeRuneInString(rest)
		return ok && !unicode.IsLower(first)
	})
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

// keepsGoHelpers leaves the tests aside. Without anything else there, the imports serve the tests only.
func keepsGoHelpers(before, after string) bool {
	old, readOld := declarations(before)
	kept, readNew := declarations(after)
	old = slices.DeleteFunc(old, func(d declaration) bool { return d.test })
	if !slices.ContainsFunc(old, func(d declaration) bool { return !d.imported }) {
		old = nil
	}
	return readOld && readNew && keeps(old, kept)
}

// keepsGoApartFrom leaves aside the declarations the branch did not change.
func keepsGoApartFrom(then, base, head string) bool {
	old, readThen := declarations(then)
	main, readBase := declarations(base)
	kept, readHead := declarations(head)
	same := sameDeclarations(byKey(main), byKey(kept))
	apart := func(d declaration) bool { return same[d.key] }
	return readThen && readBase && readHead && keeps(slices.DeleteFunc(old, apart), slices.DeleteFunc(kept, apart))
}

func byKey(list []declaration) map[string]string {
	texts := map[string]string{}
	for _, d := range list {
		texts[d.key] += d.text + "\x00"
	}
	return texts
}
