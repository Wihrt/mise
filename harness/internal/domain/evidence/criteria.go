package evidence

import (
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/Wihrt/mise/harness/internal/domain/coverage"
	"github.com/Wihrt/mise/harness/internal/domain/testreport"
)

// Kinds of finding about the criteria a range of commits delivers.
const (
	UnknownCriterion = "UNKNOWN CRITERION"
	NoTestFor        = "NO TEST FOR"
	NoCriterion      = "NO CRITERION"
)

// Commit is one commit of the range, with the criteria its message declares.
type Commit struct {
	SHA, Subject string
	Criteria     []string
	// Characterization lists the criteria of the `Caracterisation:` lines: tests that describe a behaviour already there.
	Characterization []string
	Files            []string // the files the commit touches
}

// ParseCriteria returns the identifiers of the `Criteres:` lines of a commit message, separated by spaces or commas.
func ParseCriteria(message string) []string { return parseIDs(message, "Criteres:") }

// ParseCharacterization returns the identifiers of the `Caracterisation:` lines of a commit message, separated by
// spaces or commas.
func ParseCharacterization(message string) []string { return parseIDs(message, "Caracterisation:") }

func parseIDs(message, prefix string) []string {
	var ids []string
	for _, line := range strings.Split(message, "\n") {
		if rest, ok := strings.CutPrefix(line, prefix); ok {
			ids = append(ids, strings.FieldsFunc(rest, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })...)
		}
	}
	return ids
}

var specHeading = regexp.MustCompile(`^### (\S+) — `)

// SpecIDs returns the identifiers of the `### <ID> — …` headings under a `## Critères d'acceptation` or
// `## Acceptance criteria` heading, up to the next `## ` heading.
func SpecIDs(markdown string) []string {
	var ids []string
	in := false
	for _, line := range strings.Split(markdown, "\n") {
		if strings.HasPrefix(line, "## ") {
			title := strings.TrimSpace(line[3:])
			in = title == "Critères d'acceptation" || title == "Acceptance criteria"
		} else if m := specHeading.FindStringSubmatch(line); in && m != nil {
			ids = append(ids, m[1])
		}
	}
	return ids
}

// Normalize keeps the letters and digits of s, in lower case.
func Normalize(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// commentMarks are what a whole-line comment starts with, per extension of the production languages.
var commentMarks = map[string]string{".go": "//", ".py": "#", ".pyi": "#"}

// ProductionLines counts the added lines of a file that are production code: a Go or Python file outside the tests, a
// line that is neither blank nor a comment alone.
func ProductionLines(file string, added []string) int {
	mark, ok := commentMarks[path.Ext(file)]
	if !ok || coverage.IsTestPath(file) {
		return 0
	}
	n := 0
	for _, line := range added {
		// A lone carriage return ends a line for Python, not for Go.
		parts := []string{line}
		if mark == "#" {
			parts = strings.Split(line, "\r")
		}
		for _, part := range parts {
			if code := strings.TrimSpace(part); code != "" && !strings.HasPrefix(code, mark) {
				n++
			}
		}
	}
	return n
}

// Criteria judges the criteria the commits declare: each must be known to a spec and have a passed test whose
// normalised name holds its normalised identifier. A range with no declared criterion is refused for each file it adds
// production code to, else for its feat commit, unless a commit of the range waives the criterion.
func Criteria(commits []Commit, known []string, tests testreport.Set, produced []string, waived bool) []Finding {
	names := passedNames(tests)
	var out []Finding
	seen := map[string]bool{}
	for _, c := range commits {
		for _, id := range c.Criteria {
			if seen[id] {
				continue
			}
			seen[id] = true
			switch {
			case !contains(known, id):
				out = append(out, Finding{Kind: UnknownCriterion, Subject: id})
			case !anyContains(names, Normalize(id)):
				out = append(out, Finding{Kind: NoTestFor, Subject: id})
			}
		}
	}
	if len(seen) == 0 && !waived {
		out = append(out, missing(commits, produced)...)
	}
	return out
}

// passedNames are the normalised names of the tests that passed, of any owner.
func passedNames(tests testreport.Set) []string {
	cases := slices.Clone(tests.Other)
	for _, of := range tests.ByTask {
		cases = append(cases, of...)
	}
	var names []string
	for _, c := range cases {
		if c.Status == testreport.Passed {
			names = append(names, Normalize(c.Name))
		}
	}
	return names
}

// missing names what needs a criterion: the files with production code, else the first feat commit.
func missing(commits []Commit, produced []string) []Finding {
	var out []Finding
	for _, file := range produced {
		out = append(out, Finding{Kind: NoCriterion, Subject: file})
	}
	if len(out) > 0 {
		return out
	}
	for _, c := range commits {
		if strings.HasPrefix(c.Subject, "feat") {
			return []Finding{{Kind: NoCriterion, Subject: c.Subject}}
		}
	}
	return nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func anyContains(names []string, sub string) bool {
	for _, n := range names {
		if strings.Contains(n, sub) {
			return true
		}
	}
	return false
}
