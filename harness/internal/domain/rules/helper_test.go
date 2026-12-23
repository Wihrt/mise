package rules

import "testing"

func TestTestsGuard(t *testing.T) {
	tests := NewTests([]string{"a/b/acceptance/x_test.go", "a/b/acceptance/check.sh"})
	for file, want := range map[string]bool{
		"a/b/acceptance/x_test.go":          true,
		"a/b/acceptance/check.sh":           true,
		"a/b/acceptance/helpers.go":         true,
		"a/b/acceptance/testdata/in/x.txt":  true,
		"a/b/acceptance/testdata/x.txt":     true,
		"a/b/conftest.py":                   true,
		"a/conftest.py":                     true,
		"conftest.py":                       true,
		"a/b/acceptance/sub/helpers.go":     false,
		"a/b/acceptance/sub/testdata/x.txt": false,
		"a/b/testdata/x.txt":                false,
		"a/b/helpers_test.go":               false,
		"c/conftest.py":                     false,
		"a/b/acceptance/sub/conftest.py":    false,
		"a/b/acceptance/mise.toml":          false,
		"a/b/acceptance2/x_test.go":         false,
	} {
		if got := tests.Guard(file); got != want {
			t.Errorf("Guard(%q) = %v", file, got)
		}
	}
	root := NewTests([]string{"x_test.go"})
	for file, want := range map[string]bool{"testdata/a": true, "conftest.py": true, "y_test.go": true, "main.go": false, "d/conftest.py": false} {
		if got := root.Guard(file); got != want {
			t.Errorf("root: Guard(%q) = %v", file, got)
		}
	}
}
