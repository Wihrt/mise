package evidence

import (
	"regexp"
	"strings"
	"unicode"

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
	Files        []string // the files the commit touches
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

// Criteria judges the criteria the commits declare: each must be known to a spec and have a passed test whose
// normalised name holds its normalised identifier; a feat commit with no declared criterion in the range is refused.
func Criteria(commits []Commit, known []string, tests testreport.Set) []Finding {
	var out []Finding
	var names []string
	for _, cases := range tests.ByTask {
		for _, c := range cases {
			if c.Status == testreport.Passed {
				names = append(names, Normalize(c.Name))
			}
		}
	}
	for _, c := range tests.Other {
		if c.Status == testreport.Passed {
			names = append(names, Normalize(c.Name))
		}
	}
	seen := map[string]bool{}
	feat := ""
	for _, c := range commits {
		if feat == "" && strings.HasPrefix(c.Subject, "feat") {
			feat = c.Subject
		}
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
	if feat != "" && len(seen) == 0 {
		out = append(out, Finding{Kind: NoCriterion, Subject: feat})
	}
	return out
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
