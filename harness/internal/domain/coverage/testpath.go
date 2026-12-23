package coverage

import (
	"path"
	"strings"
)

var (
	testBasenames = map[string]bool{"mise.toml": true, ".gitignore": true, "conftest.py": true}
	testDirs      = map[string]bool{"test": true, "tests": true, "acceptance": true, "testdata": true}
)

// namedTest reports a `_test` file name. Go compiles `a_test.impl.go` as production: in Go and Python, `_test` ends
// the name.
func namedTest(base string) bool {
	if ext := path.Ext(base); ext == ".go" || ext == ".py" {
		return strings.HasSuffix(strings.TrimSuffix(base, ext), "_test")
	}
	return strings.Contains(base, "_test.")
}

// IsTestPath reports a path that holds tests or their wiring, not production code.
func IsTestPath(path string) bool {
	parts := strings.Split(path, "/")
	base := parts[len(parts)-1]
	if testBasenames[base] || namedTest(base) ||
		(strings.HasPrefix(base, "test_") && strings.HasSuffix(base, ".py") && len(base) >= len("test_.py")) ||
		strings.HasSuffix(base, ".tftest.hcl") {
		return true
	}
	for _, d := range parts[:len(parts)-1] {
		if testDirs[d] {
			return true
		}
	}
	return false
}
