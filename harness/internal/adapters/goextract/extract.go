// Package goextract reads the package and domain diagrams of a Go module.
package goextract

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Wihrt/mise/harness/internal/domain/diagram"
)

// Extractor reads a Go module with go list and go/ast.
type Extractor struct{}

// New builds the adapter.
func New() *Extractor { return &Extractor{} }

type listed struct {
	ImportPath string
	Name       string
	Dir        string
	GoFiles    []string
	Imports    []string
	Module     struct{ Path string }
}

// typeDecl is a type declared in a domain package, with the imports of its file.
type typeDecl struct {
	pkg, file string
	spec      *ast.TypeSpec
	imports   map[string]string // local name -> module-relative package
}

// Extract returns the package diagram of the module in dir, and the domain diagram of its packages
// that have a "domain" path segment. Keys are module-relative.
func (x *Extractor) Extract(dir string) (diagram.Extraction, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return diagram.Extraction{}, err
	}
	pkgs, err := list(dir)
	if err != nil {
		return diagram.Extraction{}, err
	}
	out := diagram.Extraction{Diagram: diagram.New(), Files: map[string][]string{}}
	rel := map[string]string{} // import path -> module-relative path
	names := map[string]string{}
	for _, p := range pkgs {
		rel[p.ImportPath] = strings.TrimPrefix(strings.TrimPrefix(p.ImportPath, p.Module.Path), "/")
		names[rel[p.ImportPath]] = p.Name
	}
	decls := map[string]map[string]typeDecl{}
	for _, p := range pkgs {
		key := rel[p.ImportPath]
		out.Diagram.AddNode(diagram.Packages, key)
		for _, f := range p.GoFiles {
			out.Files[key] = append(out.Files[key], relFile(dir, p.Dir, f))
		}
		for _, imp := range p.Imports {
			if to, ok := rel[imp]; ok {
				out.Diagram.AddEdge(diagram.Packages, diagram.Edge{From: key, To: to, Kind: diagram.Dep})
			}
		}
		if isDomain(key) {
			decls[key], err = declarations(dir, p, key, rel, names)
			if err != nil {
				return diagram.Extraction{}, err
			}
		}
	}
	addDomain(&out, decls)
	return out, nil
}

func list(dir string) ([]listed, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "list", "-json=ImportPath,Name,Dir,GoFiles,Imports,Module", "./...")
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("go list: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	var pkgs []listed
	dec := json.NewDecoder(&stdout)
	for dec.More() {
		var p listed
		if err := dec.Decode(&p); err != nil {
			return nil, fmt.Errorf("go list output: %w", err)
		}
		pkgs = append(pkgs, p)
	}
	return pkgs, nil
}

func relFile(dir, pkgDir, file string) string {
	r, _ := filepath.Rel(dir, filepath.Join(pkgDir, file)) // both are absolute: Rel cannot fail
	return filepath.ToSlash(r)
}

func isDomain(pkg string) bool {
	for _, seg := range strings.Split(pkg, "/") {
		if seg == "domain" {
			return true
		}
	}
	return false
}

func declarations(dir string, p listed, key string, rel, names map[string]string) (map[string]typeDecl, error) {
	byName := map[string]typeDecl{}
	fset := token.NewFileSet()
	for _, f := range p.GoFiles {
		file, err := parser.ParseFile(fset, filepath.Join(p.Dir, f), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", f, err)
		}
		imports := map[string]string{}
		for _, imp := range file.Imports {
			target, ok := rel[strings.Trim(imp.Path.Value, `"`)]
			if !ok {
				continue
			}
			name := names[target]
			if imp.Name != nil {
				name = imp.Name.Name
			}
			imports[name] = target
		}
		for _, d := range file.Decls {
			gen, ok := d.(*ast.GenDecl)
			if !ok || gen.Tok != token.TYPE {
				continue
			}
			for _, s := range gen.Specs {
				ts := s.(*ast.TypeSpec)
				byName[ts.Name.Name] = typeDecl{pkg: key, file: relFile(dir, p.Dir, f), spec: ts, imports: imports}
			}
		}
	}
	return byName, nil
}

// node is the key of a declared type that is a node: an exported struct or interface.
func (d typeDecl) node() (string, bool) {
	if d.spec.Assign.IsValid() || !d.spec.Name.IsExported() {
		return "", false
	}
	switch d.spec.Type.(type) {
	case *ast.StructType, *ast.InterfaceType:
		return d.pkg + "." + d.spec.Name.Name, true
	}
	return "", false
}

func addDomain(out *diagram.Extraction, decls map[string]map[string]typeDecl) {
	for _, byName := range decls {
		for _, d := range byName {
			key, ok := d.node()
			if !ok {
				continue
			}
			out.Diagram.AddNode(diagram.Domain, key)
			out.Files[key] = append(out.Files[key], d.file)
			st, isStruct := d.spec.Type.(*ast.StructType)
			if !isStruct {
				continue
			}
			for _, field := range st.Fields.List {
				for _, to := range targets(field.Type, d, decls) {
					out.Diagram.AddEdge(diagram.Domain, diagram.Edge{From: key, To: to, Kind: diagram.Dep})
				}
			}
		}
	}
}

// targets are the node keys a type expression refers to, through composite types and aliases.
func targets(expr ast.Expr, from typeDecl, decls map[string]map[string]typeDecl) []string {
	switch t := expr.(type) {
	case *ast.Ident:
		return resolve(from.pkg, t.Name, decls)
	case *ast.SelectorExpr:
		if id, ok := t.X.(*ast.Ident); ok {
			return resolve(from.imports[id.Name], t.Sel.Name, decls)
		}
	case *ast.StarExpr:
		return targets(t.X, from, decls)
	case *ast.ArrayType:
		return targets(t.Elt, from, decls)
	case *ast.MapType:
		return append(targets(t.Key, from, decls), targets(t.Value, from, decls)...)
	case *ast.IndexExpr:
		return append(targets(t.X, from, decls), targets(t.Index, from, decls)...)
	case *ast.IndexListExpr:
		out := targets(t.X, from, decls)
		for _, i := range t.Indices {
			out = append(out, targets(i, from, decls)...)
		}
		return out
	}
	return nil
}

// resolve names the node a type of a package is, following aliases.
func resolve(pkg, name string, decls map[string]map[string]typeDecl) []string {
	d, ok := decls[pkg][name]
	if !ok {
		return nil
	}
	if d.spec.Assign.IsValid() {
		return targets(d.spec.Type, d, decls)
	}
	if key, ok := d.node(); ok {
		return []string{key}
	}
	return nil
}
