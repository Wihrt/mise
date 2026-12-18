package criteria

import (
	"regexp"
	"slices"
	"strings"
)

// Definition is a criterion a spec or a plan defines under its section of criteria.
type Definition struct {
	ID   ID
	File string
	Line int
}

// Citation is the string [<ID>] in a file.
type Citation struct {
	ID   ID
	File string
	Line int
}

var (
	definitionRe = regexp.MustCompile(`^### ([A-Z][A-Z0-9]*-[0-9]+[a-z]?) — `)
	wholeIDRe    = regexp.MustCompile(`\b[A-Z][A-Z0-9]*-[0-9]+[a-z]?\b`)
	citationRe   = regexp.MustCompile(`\[([A-Z][A-Z0-9]*-[0-9]+[a-z]?)\]`)
)

// IsDefinitionSource reports a Markdown file under a folder named specs or plans.
func IsDefinitionSource(p string) bool {
	if !strings.HasSuffix(p, ".md") {
		return false
	}
	segments := strings.Split(p, "/")
	for _, s := range segments[:len(segments)-1] {
		if s == "specs" || s == "plans" {
			return true
		}
	}
	return false
}

// IsPlan reports a Markdown file under a folder named plans.
func IsPlan(p string) bool {
	if !strings.HasSuffix(p, ".md") {
		return false
	}
	segments := strings.Split(p, "/")
	return slices.Contains(segments[:len(segments)-1], "plans")
}

// NamedIDs lists the IDs a text names as whole words.
func NamedIDs(text string) []ID {
	var ids []ID
	for _, m := range wholeIDRe.FindAllString(text, -1) {
		ids = append(ids, ID(m))
	}
	return ids
}

// ParseDefinitions reads the titles "### <ID> — …" under "## Critères d'acceptation" or
// "## Acceptance criteria", up to the next level-2 heading. Fenced code blocks are not read.
func ParseDefinitions(file, text string) []Definition {
	var defs []Definition
	inFence, inSection := false, false
	for i, line := range splitLines(text) {
		if fence(line) {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if strings.HasPrefix(line, "## ") {
			inSection = line == "## Critères d'acceptation" || line == "## Acceptance criteria"
			continue
		}
		if m := definitionRe.FindStringSubmatch(line); m != nil && inSection {
			defs = append(defs, Definition{ID: ID(m[1]), File: file, Line: i + 1})
		}
	}
	return defs
}

// FindCitations lists the [<ID>] of a text.
func FindCitations(file, text string) []Citation {
	var cites []Citation
	for i, line := range strings.Split(text, "\n") {
		for _, m := range citationRe.FindAllStringSubmatch(line, -1) {
			cites = append(cites, Citation{ID: ID(m[1]), File: file, Line: i + 1})
		}
	}
	return cites
}
