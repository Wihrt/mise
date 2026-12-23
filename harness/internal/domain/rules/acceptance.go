package rules

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// Block is a run of added lines, numbered from 1 in the new file.
type Block struct {
	Line  int
	Lines []string
}

// Diff is what a diff of one file without context says: whether a line went, and the added lines.
type Diff struct {
	Removed bool
	Added   []Block
}

var hunk = regexp.MustCompile(`^@@ -\S+ \+(\d+)`)

// ParseDiff reads the output of `git diff -U0` for one file. What precedes the first hunk is a header; after it, the
// first character of a line says what it is, whatever the content looks like.
func ParseDiff(diff string) Diff {
	var d Diff
	// start is where the added lines of the hunk go: without context a hunk adds one run. run tells that it has begun.
	start, run, inside := 0, false, false
	for _, line := range strings.Split(diff, "\n") {
		switch {
		case hunk.MatchString(line):
			// The group holds digits only.
			start, _ = strconv.Atoi(hunk.FindStringSubmatch(line)[1])
			run, inside = false, true
		case strings.HasPrefix(line, "diff "):
			// a change of type gives two diffs
			inside = false
		case !inside:
		case strings.HasPrefix(line, "+"):
			if !run {
				d.Added, run = append(d.Added, Block{Line: start}), true
			}
			last := &d.Added[len(d.Added)-1]
			last.Lines = append(last.Lines, line[1:])
		case strings.HasPrefix(line, "-"):
			d.Removed = true
		}
	}
	return d
}

// OnlyAddsTests tells whether a changed accepted test keeps every test it had as it was. In Go, each top-level
// declaration keeps its exact text, each import stays, and no init, TestMain nor variable is new. In Python, see
// addsPythonTests. Elsewhere no line goes.
func OnlyAddsTests(file, before, after string, diff Diff) bool {
	switch path.Ext(file) {
	case ".go":
		return keepsDeclarations(before, after)
	case ".py", ".pyi":
		// The diff sees a change that reading the content as UTF-8 text loses.
		return !diff.Removed && addsPythonTests(before, after)
	default:
		return !diff.Removed
	}
}

// keepsDeclarations is false too when a version cannot be read.
func keepsDeclarations(before, after string) bool {
	old, ran, readOld := declarations(before)
	kept, runs, readNew := declarations(after)
	// The old ones are all kept, so more of those that run or bind by themselves means a new one.
	if !readOld || !readNew || runs > ran {
		return false
	}
	for text, count := range old {
		if kept[text] < count {
			return false
		}
	}
	return true
}

// declarations counts the top-level declarations of a Go file, each by its text with its documentation, and each
// import by its name and path: adding one rewrites the declaration that holds the others. acting counts the init,
// TestMain and var declarations, which change what the tests there were do.
func declarations(source string) (found map[string]int, acting int, read bool) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "", source, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, 0, false
	}
	found = map[string]int{}
	text := func(from, to token.Pos) string { return source[files.Position(from).Offset:files.Position(to).Offset] }
	for _, decl := range file.Decls {
		if imports, ok := decl.(*ast.GenDecl); ok && imports.Tok == token.IMPORT {
			for _, spec := range imports.Specs {
				found["import "+text(spec.Pos(), spec.End())]++
			}
			continue
		}
		found[text(documented(decl), decl.End())]++
		if acts(decl) {
			acting++
		}
	}
	return found, acting, true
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
