package rules

import (
	"regexp"
	"slices"
	"strings"
)

var (
	pythonTest = regexp.MustCompile(`(?m)^[ \t]*(async[ \t]+)?def[ \t]+test`)
	// quoted is a string over several lines: what it holds runs nothing.
	quoted = regexp.MustCompile(`(?s)""".*?"""|'''.*?'''`)
)

// HoldsTests tells the files whose tests are counted: Go test files and Python test modules.
func HoldsTests(file string) bool { return strings.HasSuffix(file, "_test.go") || pytestCollects(file) }

// LosesItsTests tells whether a file of tests held some and holds none any more.
func LosesItsTests(file, before, after string) bool {
	if !HoldsTests(file) {
		return false
	}
	runs := runsPythonTests
	if strings.HasSuffix(file, "_test.go") {
		runs = runsGoTests
	}
	return runs(before) && !runs(after)
}

// runsGoTests is false for a source that cannot be read.
func runsGoTests(source string) bool {
	found, _ := declarations(source)
	return slices.ContainsFunc(found, func(d declaration) bool { return d.test != "" })
}

func runsPythonTests(source string) bool {
	return pythonTest.MatchString(quoted.ReplaceAllString(source, ""))
}
