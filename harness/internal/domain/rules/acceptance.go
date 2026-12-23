package rules

import (
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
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
// appendsTests. Elsewhere no line goes.
func OnlyAddsTests(file, before, after string, diff Diff) bool {
	// What reading the content as UTF-8 text loses, only the diff sees.
	if diff.Removed && strings.ContainsRune(before+after, utf8.RuneError) {
		return false
	}
	switch path.Ext(file) {
	case ".go":
		return keepsGo(before, after)
	case ".py", ".pyi":
		return appendsTests(pythonLines(before), pythonLines(after))
	default:
		// The last line of a file without a final newline goes and comes back when a line follows it.
		return !diff.Removed || !strings.HasSuffix(before, "\n") && strings.HasPrefix(after, before+"\n")
	}
}
