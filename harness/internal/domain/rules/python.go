package rules

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

var (
	// insertable is a line that may go between the lines there were: empty, or a whole import without a star.
	insertable = regexp.MustCompile(`^((from\s+[\w.]+\s+import|import)\s+(\([\w \t,]+\)|[\w.][\w. \t,]*)\s*(#.*)?)?\r?$`)
	// appendable is a line that may begin at column 0 after the lines there were.
	appendable = regexp.MustCompile(`^(#.*|@.*|(async\s+)?def\s+test.*|class\s+Test.*|\)[)\s]*(->[^;]*)?:?\s*(#.*)?|` +
		`(from\s+[\w.]+\s+)?import\b[^*;\\]*)?\r?$`)
	// The names are read whole, whatever letters they hold: Python folds them (NFKC).
	definition = regexp.MustCompile(`^(?:async\s+)?(def|class)\s+([^\s(:\[\\]+)`)
	imported   = regexp.MustCompile(`^(?:from\s+\S+\s+)?import\s+(.*)`)
	assigned   = regexp.MustCompile(`^([\pL_][\pL\pM\pN_ \t,]*)(?::[^=]*)?=(?:[^=]|$)`)
	comment    = regexp.MustCompile(`#.*`)
)

// appendsTests tells whether lines keeps old as it was, with imports inserted, and appends to it only tests that take
// no name of named. What this textual reading cannot decide is a change.
func appendsTests(old, lines, named []string) bool {
	inserted, tail, kept := splitAdded(old, lines)
	if !kept {
		return false
	}
	added := slices.Concat(inserted, tail)
	// A form feed or a lone carriage return makes Python see other lines, or another column, than these.
	if slices.ContainsFunc(added, strangeBreak) {
		return false
	}
	return appends(tail) && !takes(added, named)
}

func strangeBreak(line string) bool {
	return strings.ContainsAny(strings.TrimSuffix(line, "\r"), "\r\f")
}

func pythonLines(text string) []string {
	text = strings.TrimRight(text, "\r\n")
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

// splitAdded finds the lines of old in order in lines: what comes between them is inserted, what follows the last is
// the tail. kept is false when a line of old is missing or an inserted line is not allowed there.
func splitAdded(old, lines []string) (inserted, tail []string, kept bool) {
	found := 0
	for i, line := range lines {
		if found == len(old) {
			return inserted, lines[i:], true
		}
		if line == old[found] {
			found++
			continue
		}
		if !insertable.MatchString(line) || unfinished(old[:found]) {
			return nil, nil, false
		}
		inserted = append(inserted, line)
	}
	return inserted, nil, found == len(old)
}

// unfinished tells whether the next line may be the content of a string or the rest of the previous line.
func unfinished(lines []string) bool {
	text := strings.Join(lines, "\n")
	return strings.Count(text, `"""`)%2 != 0 || strings.Count(text, "'''")%2 != 0 ||
		strings.HasSuffix(strings.TrimSuffix(text, "\r"), `\`)
}

// appends tells whether the tail continues no test there was and holds only tests and imports at column 0.
func appends(tail []string) bool {
	first := slices.IndexFunc(tail, isCode)
	if first >= 0 && indented(tail[first]) {
		return false
	}
	return !slices.ContainsFunc(tail, func(l string) bool { return !indented(l) && !appendable.MatchString(l) })
}

// takes tells whether the added lines define or import at column 0 a name old already had, or one Python may fold into
// another.
func takes(added, old []string) bool {
	had := map[string]bool{}
	for _, name := range bound(old, true) {
		had[name] = true
	}
	return slices.ContainsFunc(bound(added, false), func(name string) bool { return had[name] || folds(name) })
}

// folded are the letters of the accented Latin blocks that NFKC rewrites, and their two signs.
var folded = []rune("×÷ĲĳĿŀŉſǄǅǆǇǈǉǊǋǌǱǲǳẚẛ")

// folds tells whether a name holds more than ASCII and precomposed accented Latin letters: NFKC may make it another.
func folds(name string) bool {
	return strings.ContainsFunc(name, func(r rune) bool {
		accented := r >= 0xC0 && r <= 0x24F || r >= 0x1E00 && r <= 0x1EFF
		return r >= utf8.RuneSelf && (!accented || slices.Contains(folded, r))
	})
}

// bound lists the names the lines define, import or assign at column 0; with nested, definitions and imports at any depth.
func bound(lines []string, nested bool) []string {
	var names []string
	for i, line := range lines {
		if !nested && indented(line) {
			continue
		}
		text := strings.TrimLeft(line, " \t")
		if m := definition.FindStringSubmatch(text); m != nil {
			names = append(names, m[2])
		} else if m := imported.FindStringSubmatch(text); m != nil {
			names = append(names, importedNames(m[1], lines[i+1:])...)
		} else if m := assigned.FindStringSubmatch(line); m != nil {
			names = append(names, strings.FieldsFunc(m[1], func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })...)
		}
	}
	return names
}

// importedNames reads the names an import binds: rest follows `import`, following are the lines a parenthesis spans.
func importedNames(rest string, following []string) []string {
	list := comment.ReplaceAllString(rest, "")
	if strings.HasPrefix(list, "(") {
		for _, line := range following {
			if strings.Contains(list, ")") {
				break
			}
			list += " " + comment.ReplaceAllString(line, "")
		}
	}
	var names []string
	for _, one := range strings.Split(strings.NewReplacer("(", "", ")", "").Replace(list), ",") {
		switch words := strings.Fields(one); {
		case len(words) == 3 && words[1] == "as":
			names = append(names, words[2])
		case len(words) > 0:
			module, _, _ := strings.Cut(words[0], ".")
			names = append(names, module)
		}
	}
	return names
}

func isCode(line string) bool {
	text := strings.TrimLeft(line, " \t\f\r")
	return text != "" && text[0] != '#'
}

func indented(line string) bool { return strings.TrimLeft(line, " \t") != line }
