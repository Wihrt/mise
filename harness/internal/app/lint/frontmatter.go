// Package lint checks the files of the repository against the rules of the harness.
package lint

import (
	"regexp"
	"strings"
)

var keyLine = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_-]*):(.*)$`)

// frontmatter returns the top-level keys of the block between the two leading `---` lines, and
// false when the content has no such block. Values are read as plain text, with one pair of
// surrounding quotes removed: Claude Code accepts descriptions that strict YAML refuses.
func frontmatter(content string) (map[string]string, bool) {
	rest, ok := strings.CutPrefix(content, "---\n")
	if !ok {
		return nil, false
	}
	block, _, ok := strings.Cut(rest, "\n---")
	if !ok {
		return nil, false
	}
	keys := map[string]string{}
	for line := range strings.SplitSeq(block, "\n") {
		if m := keyLine.FindStringSubmatch(line); m != nil {
			value := strings.TrimSpace(m[2])
			if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
				value = value[1 : len(value)-1]
			}
			keys[m[1]] = value
		}
	}
	return keys, true
}
