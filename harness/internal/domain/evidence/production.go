package evidence

import (
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Wihrt/mise/harness/internal/domain/coverage"
)

// AddsProduction tells whether a change adds production code to a Go or Python file outside the tests: before and
// after are its two versions, added the lines of the diff.
func AddsProduction(file, before, after string, added []string) bool {
	if coverage.IsTestPath(file) {
		return false
	}
	switch path.Ext(file) {
	case ".go":
		return addsGo(before, after)
	case ".py", ".pyi":
		return addsPython(after, added)
	default:
		return false
	}
}

// goDirective starts the comments the Go toolchain obeys.
var goDirective = regexp.MustCompile(`^(//go:|//export[ \t]|//line |/\*line |//[ \t]*\+build)`)

// goLines is what the Go scanner reads of a file, line by line: the tokens that start on each line, and the comments
// that are directives, or all of them with comments. The semicolons the scanner inserts are tokens too: after a string
// over several lines, one is what tells that its last line lost its end. A line without token is left out. refused
// tells that the scanner failed.
func goLines(src string, comments bool) (lines []string, refused bool) {
	var s scanner.Scanner
	files := token.NewFileSet()
	file := files.AddFile("", files.Base(), len(src))
	s.Init(file, []byte(src), nil, scanner.ScanComments)
	last := 0
	for {
		pos, tok, lit := s.Scan()
		switch {
		case tok == token.EOF:
			return lines, s.ErrorCount > 0
		case tok == token.COMMENT && !comments && !goDirective.MatchString(lit):
		default:
			// The line of the file itself: a //line directive does not move it.
			if line := file.PositionFor(pos, false).Line; line != last {
				lines, last = append(lines, ""), line
			}
			lines[len(lines)-1] += tok.String() + " " + lit + "\x00"
		}
	}
}

// importsC tells whether a file imports "C", however the path is written. A file the parser refuses in its imports
// does not compile.
func importsC(src string) bool {
	file, _ := parser.ParseFile(token.NewFileSet(), "", src, parser.ImportsOnly)
	return slices.ContainsFunc(file.Imports, func(spec *ast.ImportSpec) bool {
		path, _ := strconv.Unquote(spec.Path.Value)
		return path == "C"
	})
}

// addsGo tells whether the lines of tokens after are not a subsequence of those before: a line may go, a line may not
// change. Text lines say nothing: a `//` may end a block comment or stand in a string. Every comment of a cgo file is C
// code.
func addsGo(before, after string) bool {
	cgo := importsC(before) || importsC(after)
	was, wasRefused := goLines(before, cgo)
	is, isRefused := goLines(after, cgo)
	return wasRefused || isRefused || !subsequence(is, was)
}

// subsequence tells whether in holds every element of of, in order.
func subsequence(of, in []string) bool {
	found := 0
	for _, x := range in {
		if found < len(of) && of[found] == x {
			found++
		}
	}
	return found == len(of)
}

var (
	// unsafeComment is what can make a line starting with # something else than a comment: a continuation or an escape,
	// the end of a string.
	unsafeComment = regexp.MustCompile(`\\|"""|'''`)
	// encodingLine is a PEP 263 declaration, which Python reads on the first two lines of a file.
	encodingLine = regexp.MustCompile(`^[ \t\f]*#.*?coding[:=][ \t]*[-_.a-zA-Z0-9]+`)
	// templateString opens a triple-quoted f-string or t-string, whose braces run code on any of its lines.
	templateString = regexp.MustCompile(`(?i)\b(r?[ft]|[ft]r)("""|''')`)
	// newlines are those of Python: a lone carriage return ends a line.
	newlines = strings.NewReplacer("\r\n", "\n", "\r", "\n")
)

// addsPython tells whether an added line is neither blank nor a safe comment.
func addsPython(after string, added []string) bool {
	unsafe := unsafeLines(after)
	templated := templateString.MatchString(after)
	for _, line := range strings.Split(newlines.Replace(strings.Join(added, "\n")), "\n") {
		code := strings.TrimSpace(line)
		safe := strings.HasPrefix(code, "#") && !unsafeComment.MatchString(code) && !unsafe[code] &&
			(!templated || !strings.Contains(code, "{"))
		if code != "" && !safe {
			return true
		}
	}
	return false
}

// unsafeLines are the lines of a file that their place makes more than a comment: they follow a continuation, or they
// declare the encoding.
func unsafeLines(src string) map[string]bool {
	unsafe := map[string]bool{}
	previous := ""
	for i, line := range strings.Split(newlines.Replace(src), "\n") {
		if strings.HasSuffix(previous, `\`) || i < 2 && encodingLine.MatchString(line) {
			unsafe[strings.TrimSpace(line)] = true
		}
		previous = line
	}
	return unsafe
}
