package domain

import (
	"strconv"
	"strings"
)

// DirtyPaths are the paths of the lines of `git status --porcelain -uall` that make a tree modified. An
// untracked path whose file is a character device is a decoy (the sandbox of the shell mounts /dev/null
// over a few paths) and does not count; any other line does. A rename gives its new path.
func DirtyPaths(porcelain string, isCharDevice func(path string) bool) []string {
	var paths []string
	for line := range strings.SplitSeq(porcelain, "\n") {
		if len(line) < 4 {
			continue
		}
		path := line[3:]
		if _, renamed, ok := strings.Cut(path, " -> "); ok && line[0] == 'R' {
			path = renamed
		}
		if strings.HasPrefix(path, `"`) {
			if unquoted, err := strconv.Unquote(path); err == nil {
				path = unquoted
			}
		}
		if line[:2] == "??" && isCharDevice(path) {
			continue
		}
		paths = append(paths, path)
	}
	return paths
}
