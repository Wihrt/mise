package rules

import (
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Wihrt/mise/harness/internal/domain/coverage"
)

// Tests are the accepted tests a registry names, and the folders that help them.
type Tests struct {
	proofs map[string]bool
	// homes are the folders that hold a proof; above are their parents.
	homes, above map[string]bool
}

// NewTests reads the paths of the proofs.
func NewTests(proofs []string) Tests {
	t := Tests{proofs: map[string]bool{}, homes: map[string]bool{}, above: map[string]bool{}}
	for _, proof := range proofs {
		t.proofs[proof] = true
		home := path.Dir(proof)
		t.homes[home] = true
		for dir := home; dir != "."; {
			dir = path.Dir(dir)
			t.above[dir] = true
		}
	}
	return t
}

// Proof tells whether the registry names the file.
func (t Tests) Proof(file string) bool { return t.proofs[file] }

// Guard tells whether a file is a proof, or helps one: a test file of its folder or of the testdata/ below it, or a
// conftest.py of a folder above. Emptying a helper empties the tests that call it. A mise configuration is judged tool
// by tool elsewhere.
func (t Tests) Guard(file string) bool {
	if t.proofs[file] {
		return true
	}
	if !coverage.IsTestPath(file) || IsMiseConfig(file) {
		return false
	}
	dir := path.Dir(file)
	return t.homes[dir] || path.Base(file) == "conftest.py" && t.above[dir] || t.holdsData(dir)
}

// holdsData tells whether a folder is, or lies in, the testdata/ of a folder that holds a proof.
func (t Tests) holdsData(dir string) bool {
	for ; dir != "."; dir = path.Dir(dir) {
		if path.Base(dir) == "testdata" && t.homes[path.Dir(dir)] {
			return true
		}
	}
	return false
}

// File is a version of a file.
type File struct{ Path, Text string }

// FreesItsTests tells whether the tests of a helper file may be free: a Go test file or a Python test module, outside
// any testdata/.
func FreesItsTests(file string) bool {
	return !slices.Contains(strings.Split(path.Dir(file), "/"), "testdata") &&
		(strings.HasSuffix(file, "_test.go") || pytestCollects(file))
}

func pytestCollects(file string) bool {
	name := path.Base(file)
	return strings.HasSuffix(name, ".py") && (strings.HasPrefix(name, "test_") || strings.HasSuffix(name, "_test.py"))
}

// MayUse tells whether other can use what file declares: a file of the same folder, or a conftest.py above.
func MayUse(other, file string) bool {
	dir := path.Dir(other)
	return other != file && (dir == path.Dir(file) ||
		path.Base(other) == "conftest.py" && (dir == "." || strings.HasPrefix(path.Dir(file), dir+"/")))
}

// KeepsHelpers tells whether a changed helper of the accepted tests keeps what they use. others are the versions, at
// the base and at the head, of the files that may use it: the Go tests none of them names are free, and so is a Python
// test module none of them names. Anything else follows OnlyAddsTests.
func KeepsHelpers(file, before, after string, diff Diff, others []File) bool {
	if !FreesItsTests(file) || strings.ContainsRune(before+after, utf8.RuneError) {
		return OnlyAddsTests(file, before, after, diff)
	}
	if strings.HasSuffix(file, "_test.go") {
		return keepsGoHelpers(before, after, func(name string) bool {
			return slices.ContainsFunc(others, func(o File) bool {
				return path.Dir(o.Path) == path.Dir(file) && strings.Contains(o.Text, name)
			})
		})
	}
	module := strings.TrimSuffix(path.Base(file), ".py")
	imported := slices.ContainsFunc(others, func(o File) bool {
		return strings.HasSuffix(o.Path, ".py") && strings.Contains(o.Text, module)
	})
	return !imported || OnlyAddsTests(file, before, after, diff)
}
