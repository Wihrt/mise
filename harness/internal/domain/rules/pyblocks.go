package rules

import (
	"strings"
)

// block is a top-level statement of a Python file, with its decorators and what is indented under it.
type block struct {
	// key is the name it defines or assigns, or its whole text.
	key   string
	test  bool
	lines []string
}

// scanner follows strings, brackets and continued lines from one line to the next.
type scanner struct {
	// quote closes the string the scanner is in.
	quote  string
	depth  int
	joined bool
}

func (s *scanner) inside() bool { return s.quote != "" || s.depth > 0 || s.joined }

// read scans a line; it is false for a line it cannot follow.
func (s *scanner) read(line string) bool {
	line = strings.TrimSuffix(line, "\r")
	if strangeBreak(line) {
		return false
	}
	commented := false
	for i := 0; i < len(line) && !commented; i++ {
		if s.quote != "" {
			i += s.inString(line[i:])
		} else {
			commented = line[i] == '#'
			i += s.inCode(line[i:])
		}
	}
	s.joined = !commented && strings.HasSuffix(line, `\`)
	// A string of one quote ends with its line unless the line is continued.
	return len(s.quote) != 1 || s.joined
}

// inString reads at the start of rest inside a string, and says how many more bytes it took.
func (s *scanner) inString(rest string) int {
	switch {
	case rest[0] == '\\':
		return 1
	case strings.HasPrefix(rest, s.quote):
		skip := len(s.quote) - 1
		s.quote = ""
		return skip
	}
	return 0
}

// inCode reads at the start of rest outside a string, and says how many more bytes it took.
func (s *scanner) inCode(rest string) int {
	switch c := rest[0]; c {
	case '(', '[', '{':
		s.depth++
	case ')', ']', '}':
		s.depth--
	case '"', '\'':
		s.quote = string(c)
		if triple := strings.Repeat(s.quote, 3); strings.HasPrefix(rest, triple) {
			s.quote = triple
			return 2
		}
	}
	return 0
}

// splitter gathers the statements of a file line after line.
type splitter struct {
	scanner
	found []block
	// pending holds while the last block is only decorators.
	pending bool
}

// add takes one line; it is false when the scanner cannot follow it.
func (s *splitter) add(line string) bool {
	quoted, starts := s.quote != "", !s.inside() && !indented(line) && isCode(line)
	if !s.read(line) {
		return false
	}
	// A blank line or a comment says nothing, unless a string holds it.
	if quoted || isCode(line) {
		s.keep(line, starts)
	}
	return true
}

func (s *splitter) keep(line string, starts bool) {
	if (starts && !s.pending) || len(s.found) == 0 {
		s.found = append(s.found, block{})
	}
	last := &s.found[len(s.found)-1]
	last.lines = append(last.lines, line)
	if starts {
		s.pending = strings.HasPrefix(line, "@")
		last.name(line)
	}
}

// blocks splits a Python file into its top-level statements, without blank lines nor comments. It is false when the
// file cannot be split safely.
func blocks(text string) ([]block, bool) {
	var s splitter
	for _, line := range pythonLines(text) {
		if !s.add(line) {
			return nil, false
		}
	}
	for i := range s.found {
		if s.found[i].key == "" {
			s.found[i].key = strings.Join(s.found[i].lines, "\n")
		}
	}
	return s.found, !s.inside()
}

// name reads what the first line of the statement defines or assigns.
func (b *block) name(line string) {
	if m := definition.FindStringSubmatch(line); m != nil {
		b.key = m[2]
		b.test = strings.HasPrefix(m[2], map[string]string{"def": "test", "class": "Test"}[m[1]])
	} else if m := assigned.FindStringSubmatch(line); m != nil {
		b.key = strings.TrimSpace(m[1])
	}
}

// without gives the lines of the blocks that drop does not take.
func without(found []block, drop func(block) bool) []string {
	var lines []string
	for _, b := range found {
		if !drop(b) {
			lines = append(lines, b.lines...)
		}
	}
	return lines
}

// keepsPythonHelpers leaves the tests of a test file aside.
func keepsPythonHelpers(before, after string) bool {
	old, readOld := blocks(before)
	kept, readNew := blocks(after)
	isTest := func(b block) bool { return b.test }
	rest := without(old, isTest)
	if !readOld || !readNew {
		return false
	}
	return appendsTests(rest, without(kept, isTest), rest)
}

// keepsPythonApartFrom leaves aside the statements the branch did not change. A name of then stays taken.
func keepsPythonApartFrom(then, base, head string) bool {
	old, readThen := blocks(then)
	main, readBase := blocks(base)
	kept, readHead := blocks(head)
	same := sameDeclarations(byName(main), byName(kept))
	apart := func(b block) bool { return same[b.key] }
	return readThen && readBase && readHead && appendsTests(without(old, apart), without(kept, apart), pythonLines(then))
}

func byName(list []block) map[string]string {
	texts := map[string]string{}
	for _, b := range list {
		texts[b.key] += strings.Join(b.lines, "\n") + "\x00"
	}
	return texts
}
