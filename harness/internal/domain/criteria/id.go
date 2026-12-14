// Package criteria reads the registry of acceptance criteria, their definitions and their citations,
// and judges them against the tracked files of a repository.
package criteria

import (
	"regexp"
	"strings"
)

// idRe is the form of a criterion ID: ABC-001, or ABC-12b.
var idRe = regexp.MustCompile(`[A-Z][A-Z0-9]*-[0-9]+[a-z]?`)

// ID identifies a criterion.
type ID string

// Prefix is the part of the ID before the dash: "ABC" for "ABC-001".
func (id ID) Prefix() string {
	prefix, _, _ := strings.Cut(string(id), "-")
	return prefix
}

// fence reports a line that opens or closes a fenced code block.
func fence(line string) bool { return strings.HasPrefix(strings.TrimSpace(line), "```") }

// splitLines cuts a text into lines, without CR nor trailing spaces.
func splitLines(text string) []string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t\r")
	}
	return lines
}
