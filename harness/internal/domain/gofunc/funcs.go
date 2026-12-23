// Package gofunc reads the functions of a Go source and rewrites their bodies. It only handles text.
package gofunc

import (
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"path"
	"strings"
)

// Func is one function of a file, that has a body.
type Func struct {
	// Name is Type.Method for a method.
	File, Name string
	Line       int
	// Source is the declaration without its comments nor its layout.
	Source string
	// Empty tells that the body holds no statement.
	Empty bool
	// OnlyReturns tells that the body is one return statement.
	OnlyReturns bool
}

// declared is a function of a parsed file.
type declared struct {
	Func
	decl *ast.FuncDecl
}

// parsed is a Go source and the functions it declares.
type parsed struct {
	fset  *token.FileSet
	file  *ast.File
	funcs []declared
}

// Parse lists the functions of a file that have a body, but main of a package main, init, and those named _, which
// nothing can call.
func Parse(file, src string) ([]Func, error) {
	p, err := parse(file, src)
	if err != nil {
		return nil, err
	}
	var funcs []Func
	for _, f := range p.funcs {
		funcs = append(funcs, f.Func)
	}
	return funcs, nil
}

func parse(file, src string) (parsed, error) { return read(file, src, skipped) }

// read parses a source and keeps the functions that have a body and that skip lets through.
func read(file, src string, skip func(pkg string, decl *ast.FuncDecl) bool) (parsed, error) {
	p := parsed{fset: token.NewFileSet()}
	var err error
	if p.file, err = parser.ParseFile(p.fset, file, src, 0); err != nil {
		return p, err
	}
	for _, d := range p.file.Decls {
		decl, ok := d.(*ast.FuncDecl)
		if !ok || decl.Body == nil || skip(p.file.Name.Name, decl) {
			continue
		}
		f := Func{File: file, Name: decl.Name.Name, Line: p.fset.PositionFor(decl.Pos(), false).Line}
		if decl.Recv != nil {
			f.Name = receiver(decl.Recv.List[0].Type) + "." + f.Name
		}
		f.Source = lexemes(src[p.offset(decl.Pos()):p.offset(decl.End())])
		f.Empty = len(decl.Body.List) == 0
		if len(decl.Body.List) == 1 {
			_, f.OnlyReturns = decl.Body.List[0].(*ast.ReturnStmt)
		}
		p.funcs = append(p.funcs, declared{Func: f, decl: decl})
	}
	return p, nil
}

func (p parsed) offset(pos token.Pos) int { return p.fset.PositionFor(pos, false).Offset }

// skipped tells whether the function is one the runtime calls, or nothing can.
func skipped(pkg string, decl *ast.FuncDecl) bool {
	name := decl.Name.Name
	return name == "_" || decl.Recv == nil && (name == "init" || name == "main" && pkg == "main")
}

// receiver is the name of the type of a receiver, its pointer and type parameters left out.
func receiver(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.StarExpr:
		return receiver(e.X)
	case *ast.ParenExpr:
		return receiver(e.X)
	case *ast.IndexExpr:
		return receiver(e.X)
	case *ast.IndexListExpr:
		return receiver(e.X)
	case *ast.Ident:
		return e.Name
	}
	return ""
}

// lexemes are the tokens of a source, comments and the semicolons that only the layout adds left out.
func lexemes(src string) string {
	var s scanner.Scanner
	fset := token.NewFileSet()
	s.Init(fset.AddFile("", fset.Base(), len(src)), []byte(src), nil, 0)
	var out []string
	var last token.Token
	for {
		_, tok, lit := s.Scan()
		switch {
		case tok == token.EOF:
			return strings.Join(out, " ")
		case (tok == token.RBRACE || tok == token.RPAREN) && last == token.SEMICOLON:
			out[len(out)-1] = tok.String()
		case tok == token.SEMICOLON:
			out = append(out, ";")
		case lit != "":
			out = append(out, lit)
		default:
			out = append(out, tok.String())
		}
		last = tok
	}
}

// Changed are the functions of after that before does not hold: new ones, and those whose source differs. A function
// moved to another file of its folder, as it was, is not changed; each function of before accounts for one of after.
func Changed(before, after []Func) []Func {
	left := map[Func]int{}
	for _, f := range before {
		left[identity(f, f.File)]++
		left[identity(f, path.Dir(f.File))]++
	}
	kept := make([]bool, len(after))
	// The functions that stayed in their file are accounted first: a copy elsewhere is a new function.
	for i, f := range after {
		if left[identity(f, f.File)] > 0 {
			// A file holds a function once: only the count of its folder is spent.
			kept[i] = true
			left[identity(f, path.Dir(f.File))]--
		}
	}
	var changed []Func
	for i, f := range after {
		switch {
		case kept[i]:
		case left[identity(f, path.Dir(f.File))] > 0:
			left[identity(f, path.Dir(f.File))]--
		default:
			changed = append(changed, f)
		}
	}
	return changed
}

// identity is what makes two functions the same one, in a place: a file, or a folder.
func identity(f Func, place string) Func {
	return Func{File: place, Name: f.Name, Source: f.Source}
}
