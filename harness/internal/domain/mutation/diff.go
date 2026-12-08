package mutation

import (
	"regexp"
	"strconv"
	"strings"
)

var hunk = regexp.MustCompile(`^@@ -\S+ \+(\d+)(?:,(\d+))? @@`)

// ChangedLines returns, per file, the added or modified lines of a `git diff -U0`
// of the non-test Go files.
func ChangedLines(diffU0 string) map[string]map[int]bool {
	changed := map[string]map[int]bool{}
	var lines map[int]bool
	for _, l := range strings.Split(diffU0, "\n") {
		if path, ok := strings.CutPrefix(l, "+++ b/"); ok {
			lines = nil
			if !strings.HasSuffix(path, "_test.go") {
				lines = map[int]bool{}
				changed[path] = lines
			}
			continue
		}
		m := hunk.FindStringSubmatch(l)
		if m == nil || lines == nil {
			continue
		}
		start, _ := strconv.Atoi(m[1])
		count := 1
		if m[2] != "" {
			count, _ = strconv.Atoi(m[2])
		}
		for i := range count {
			lines[start+i] = true
		}
	}
	return changed
}
