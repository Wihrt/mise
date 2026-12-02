package tooling

import (
	"regexp"
	"slices"
)

// Pattern is one `files` or `exclude` of a prek configuration: a regular expression searched in the path, or
// globs matched against the whole path (prek's `{glob: ...}` form). A form the audit cannot read is Unreadable.
type Pattern struct {
	Regexp     string
	Globs      []string
	Unreadable bool
}

// match tells whether the pattern matches the path, and whether it could be read. The expressions are prek's
// own (Rust); Go's regexp reads their common subset, and an expression it cannot compile is reported, not guessed.
func (p Pattern) match(path string) (matched, readable bool) {
	if p.Unreadable {
		return false, false
	}
	if len(p.Globs) == 0 {
		re, err := regexp.Compile(p.Regexp)
		if err != nil {
			return false, false
		}
		return re.MatchString(path), true
	}
	for _, g := range p.Globs {
		if globRe(g).MatchString(path) {
			return true, true
		}
	}
	return false, true
}

// globTokens splits a glob into its wildcards and, one by one, the other characters; the longest wildcard comes first.
var globTokens = regexp.MustCompile(`\*\*/|\*\*|\*|\?|[\s\S]`)

// globWildcards is the regular expression of each wildcard.
var globWildcards = map[string]string{"**/": "(.*/)?", "**": ".*", "*": "[^/]*", "?": "[^/]"}

// globRe reads a glob as prek does for the common cases: `**` crosses folders, `*` and `?` stay in one.
// The tokens are replaced as they come, so that no position is counted.
func globRe(glob string) *regexp.Regexp {
	body := globTokens.ReplaceAllStringFunc(glob, func(token string) string {
		if re, ok := globWildcards[token]; ok {
			return re
		}
		return regexp.QuoteMeta(token)
	})
	return regexp.MustCompile("^" + body + "$")
}

// Selection is what decides which files a hook runs on: every Include must match a file and no Exclude may
// (the hook's own `files`/`exclude` and the configuration's), then the types, unless the hook always runs.
type Selection struct {
	Include, Exclude []Pattern
	Types, TypesOr   []string
	ExcludeTypes     []string
	AlwaysRun        bool
}

// anyFile are the prek file types a task file can have: a restriction to any other type (go, python, yaml...)
// keeps the hook away from the task files. The shebang of a task file is not looked at: it is taken for a shell script.
var anyFile = []string{"file", "text", "executable", "shell", "bash", "sh"}

// selects reports whether the hook runs on at least one of the files, and whether its patterns could be read.
func (s Selection) selects(files []string) (selects, readable bool) {
	if s.AlwaysRun {
		return true, true
	}
	if !s.typesAllow() {
		return false, true
	}
	readable = true
	for _, f := range files {
		ok, r := s.selectsPath(f)
		readable = readable && r
		if ok {
			return true, true
		}
	}
	return false, readable
}

// selectsPath is the answer for one path; a pattern that cannot be read makes the answer unreadable.
func (s Selection) selectsPath(path string) (selected, readable bool) {
	for _, p := range s.Include {
		m, r := p.match(path)
		if !r {
			return false, false
		}
		if !m {
			return false, true
		}
	}
	for _, p := range s.Exclude {
		m, r := p.match(path)
		if !r {
			return false, false
		}
		if m {
			return false, true
		}
	}
	return true, true
}

// typesAllow is false for a hook whose types leave out the task files: all of `types` must match a file,
// at least one of `types_or`, and none of `exclude_types`.
func (s Selection) typesAllow() bool {
	for _, t := range s.Types {
		if !slices.Contains(anyFile, t) {
			return false
		}
	}
	if len(s.TypesOr) > 0 && !slices.ContainsFunc(s.TypesOr, func(t string) bool { return slices.Contains(anyFile, t) }) {
		return false
	}
	return !slices.ContainsFunc(s.ExcludeTypes, func(t string) bool { return slices.Contains(anyFile, t) })
}
