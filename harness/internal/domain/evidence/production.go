package evidence

import (
	"go/scanner"
	"go/token"
	"path"
	"regexp"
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

// goSource is what the Go scanner reads of a file: its tokens, without the semicolons it inserts, and the comments that
// are directives, or all of them with comments. cgo tells that a string is "C", refused that the scanner failed.
type goSource struct {
	tokens       []string
	cgo, refused bool
}

func scanGo(src string, comments bool) goSource {
	var s scanner.Scanner
	files := token.NewFileSet()
	file := files.AddFile("", files.Base(), len(src))
	s.Init(file, []byte(src), nil, scanner.ScanComments)
	var out goSource
	for {
		_, tok, lit := s.Scan()
		switch {
		case tok == token.EOF:
			out.refused = s.ErrorCount > 0
			return out
		case tok == token.SEMICOLON && lit == "\n":
		case tok == token.COMMENT && !comments && !goDirective.MatchString(lit):
		default:
			// An import path may be written with escapes; what is not a string does not unquote to C.
			value, _ := strconv.Unquote(lit)
			out.cgo = out.cgo || tok == token.STRING && value == "C"
			out.tokens = append(out.tokens, tok.String()+" "+lit)
		}
	}
}

// addsGo tells whether the tokens after are not a subsequence of the tokens before. Lines say nothing: a `//` may end a
// block comment or stand in a string. Every comment of a cgo file is C code.
func addsGo(before, after string) bool {
	was, is := scanGo(before, false), scanGo(after, false)
	if is.cgo {
		was, is = scanGo(before, true), scanGo(after, true)
	}
	return was.refused || is.refused || !subsequence(is.tokens, was.tokens)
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
	// the end of a string, an encoding declaration (PEP 263).
	unsafeComment = regexp.MustCompile(`\\|"""|'''|coding[:=][ \t]*[-\w.]`)
	// templateString opens a triple-quoted f-string or t-string, whose braces run code on any of its lines.
	templateString = regexp.MustCompile(`(?i)\b(r?[ft]|[ft]r)("""|''')`)
	// newlines are those of Python: a lone carriage return ends a line.
	newlines = strings.NewReplacer("\r\n", "\n", "\r", "\n")
)

// addsPython tells whether an added line is neither blank nor a safe comment.
func addsPython(after string, added []string) bool {
	continued := map[string]bool{}
	previous := ""
	for _, line := range strings.Split(newlines.Replace(after), "\n") {
		if strings.HasSuffix(previous, `\`) {
			continued[strings.TrimSpace(line)] = true
		}
		previous = line
	}
	templated := templateString.MatchString(after)
	for _, line := range strings.Split(newlines.Replace(strings.Join(added, "\n")), "\n") {
		code := strings.TrimSpace(line)
		safe := strings.HasPrefix(code, "#") && !unsafeComment.MatchString(code) && !continued[code] &&
			(!templated || !strings.Contains(code, "{"))
		if code != "" && !safe {
			return true
		}
	}
	return false
}
