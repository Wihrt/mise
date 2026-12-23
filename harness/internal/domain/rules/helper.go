package rules

import (
	"path"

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
