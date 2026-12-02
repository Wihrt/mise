package tooling

import (
	"regexp"
	"slices"
	"strings"
)

// Pattern is one `files` or `exclude` of a prek configuration: a regular expression searched in the path, or
// globs matched against the whole path (prek's `{glob: ...}` form). It is compiled once, when it is built, by
// one of the constructors below. A pattern the audit cannot read with certainty is unreadable.
type Pattern struct {
	source []string
	res    []*regexp.Regexp
	bad    bool
}

// RegexpPattern is a regular expression searched in the path. prek reads its expressions with fancy-regex;
// Go's regexp reads the common subset. What it cannot read (lookaheads, lookbehinds, backreferences, atomic
// groups, `\Z`, class intersection) does not compile, and `{,n}` and `&&` in a class, which it reads with another
// meaning, are refused: the pattern is unreadable, not guessed.
func RegexpPattern(expr string) Pattern {
	re, err := regexp.Compile(expr)
	if err != nil || readDifferently.MatchString(escapes.ReplaceAllString(expr, "")) {
		return UnreadablePattern()
	}
	return Pattern{source: []string{expr}, res: []*regexp.Regexp{re}}
}

// escapes are the escaped characters of an expression, which no rule below may look into.
var escapes = regexp.MustCompile(`\\[\s\S]`)

// readDifferently are the constructs that Go's regexp compiles but reads with another meaning than fancy-regex:
// a `{,n}` quantifier (a literal in Go, `{0,n}` in prek) and `&&` inside a class (an intersection in prek).
var readDifferently = regexp.MustCompile(`\{,\d*\}|\[[^\]]*&&`)

// GlobPattern is the globs of prek's `{glob: ...}`: a path matches when one of them does.
func GlobPattern(globs ...string) Pattern {
	p := Pattern{source: globs}
	for _, g := range globs {
		re, ok := globRe(g)
		if !ok {
			return UnreadablePattern()
		}
		p.res = append(p.res, re)
	}
	return p
}

// UnreadablePattern is a form of pattern the audit does not know.
func UnreadablePattern() Pattern { return Pattern{bad: true} }

// match tells whether the pattern matches the path, and whether it could be read.
func (p Pattern) match(path string) (matched, readable bool) {
	if p.bad {
		return false, false
	}
	return slices.ContainsFunc(p.res, func(re *regexp.Regexp) bool { return re.MatchString(path) }), true
}

// globTokens splits a glob into its parts: an escaped character, a class, the wildcards (the longest first),
// the characters of an alternation, and any other character, one by one.
var globTokens = regexp.MustCompile(`\\[\s\S]|\[[!^]?\]?(?:\\[\s\S]|[^\]\\])*\]|\*\*/|\*\*|\*|\?|[{},]|[\s\S]`)

// globWildcards is the regular expression of each wildcard. In prek (globset) `*` and `?` cross the folders.
var globWildcards = map[string]string{"**/": "(.*/)?", "**": ".*", "*": ".*", "?": "."}

// globRe reads a glob as prek does: `**/` and `**` and `*` and `?` cross folders, `{a,b}` is an alternation
// (nested too), `[a-z]` and `[!a]` (or `[^a]`) are classes, `\x` is the character x. The whole path must match.
// A glob it cannot read with certainty (unclosed `[` or `{`, a stray `}`, an empty alternative, a `[:name:]`
// class, a trailing backslash) is not translated. The tokens are replaced as they come: no position is counted.
func globRe(glob string) (*regexp.Regexp, bool) {
	var depth int
	var last string
	ok := true
	body := globTokens.ReplaceAllStringFunc(glob, func(token string) string {
		defer func() { last = token }()
		if re, found := globWildcards[token]; found {
			return re
		}
		switch {
		case token == "{":
			depth++
			return "(?:"
		case token == "}":
			ok = ok && depth > 0 && last != "{" && last != ","
			depth--
			return ")"
		case token == "," && depth > 0:
			ok = ok && last != "{" && last != ","
			return "|"
		case token == "\\" || token == "[":
			ok = false // a trailing backslash, an unclosed class
		case len(token) > 1 && token[0] == '\\':
			return regexp.QuoteMeta(token[1:])
		case len(token) > 1 && token[0] == '[':
			class, classOK := globClass(token)
			ok = ok && classOK
			return class
		}
		return regexp.QuoteMeta(token)
	})
	if !ok || depth != 0 {
		return nil, false
	}
	re, err := regexp.Compile("^" + body + "$")
	return re, err == nil
}

// classItems are the parts of a class: an escaped character, or one character.
var classItems = regexp.MustCompile(`\\[\s\S]|[\s\S]`)

// classEscape are the punctuation characters, which Go's regexp lets a backslash make literal in a class (a `-` too).
var classEscape = regexp.MustCompile("[!-/:-@\\[-`{-~]")

// globClass is the regular expression of a glob class `[...]`, `[!...]` or `[^...]`; false for `[:name:]`.
func globClass(token string) (string, bool) {
	inner := token[1 : len(token)-1]
	negation := ""
	if inner != "" && (inner[0] == '!' || inner[0] == '^') {
		negation, inner = "^", inner[1:]
	}
	body := classItems.ReplaceAllStringFunc(inner, func(item string) string {
		if item[0] == '\\' && len(item) > 1 {
			return classEscape.ReplaceAllString(item[1:], `\$0`)
		}
		if item == "[" || item == "]" || item == "^" {
			return "\\" + item
		}
		return item
	})
	return "[" + negation + body + "]", !strings.Contains(inner, "[:")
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
