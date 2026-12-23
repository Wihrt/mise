package rules

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"regexp"
	"slices"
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
// declaration keeps its exact text and each import stays. Elsewhere no line goes, and in Python an added block stands
// on its own, outside every test there was.
func OnlyAddsTests(file, before, after string, diff Diff) bool {
	switch path.Ext(file) {
	case ".go":
		return keepsDeclarations(before, after)
	case ".py", ".pyi":
		lines := strings.Split(after, "\n")
		return !diff.Removed && !slices.ContainsFunc(diff.Added, func(b Block) bool {
			return !standsAlone(b.Lines, lines[b.Line-1+len(b.Lines):])
		})
	default:
		return !diff.Removed
	}
}

// standsAlone tells whether a block added to a Python file begins at column 0, does not end on a decorator, and is
// followed by no indented code.
func standsAlone(block, rest []string) bool {
	return topLevel(block) && topLevel(rest) && !endsOnDecorator(block)
}

// topLevel tells whether the first line of code, if any, is at column 0.
func topLevel(lines []string) bool {
	i := slices.IndexFunc(lines, isCode)
	return i < 0 || !indented(lines[i])
}

// definition begins the statement a decorator applies to.
var definition = regexp.MustCompile(`^(def|class|async)\b`)

// endsOnDecorator tells whether a decorator of the block has its definition outside it. Whatever the decorator spans,
// only a definition at column 0 ends it.
func endsOnDecorator(block []string) bool {
	for _, line := range slices.Backward(block) {
		if definition.MatchString(line) {
			return false
		}
		if strings.HasPrefix(line, "@") {
			return true
		}
	}
	return false
}

func isCode(line string) bool {
	text := strings.TrimLeft(line, " \t\f\r")
	return text != "" && text[0] != '#'
}

func indented(line string) bool { return strings.TrimLeft(line, " \t\f") != line }

// keepsDeclarations is false too when a version cannot be read.
func keepsDeclarations(before, after string) bool {
	old, readOld := declarations(before)
	kept, readNew := declarations(after)
	if !readOld || !readNew {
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
// import by its name and path: adding one rewrites the declaration that holds the others.
func declarations(source string) (map[string]int, bool) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "", source, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, false
	}
	found := map[string]int{}
	text := func(from, to token.Pos) string { return source[files.Position(from).Offset:files.Position(to).Offset] }
	for _, decl := range file.Decls {
		if imports, ok := decl.(*ast.GenDecl); ok && imports.Tok == token.IMPORT {
			for _, spec := range imports.Specs {
				found["import "+text(spec.Pos(), spec.End())]++
			}
			continue
		}
		found[text(documented(decl), decl.End())]++
	}
	return found, true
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
