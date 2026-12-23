package acceptance

import (
	"strings"
	"testing"
)

// Task 6, JUG-020. Each fixture is a Go module whose first commit already holds a function above the threshold;
// `qg gate complexity --base <rev>` judges what the commit above <rev> does to the complexity.

// ifChain is the source of `func <name>(n int) int` made of ifs sequential ifs: no else, no nesting, no boolean
// operator. By hand, its cyclomatic complexity is 1 (the function) + 1 per if = ifs+1, and its cognitive
// complexity is 1 per if, without nesting increment = ifs. The thresholds are 10 and 15.
func ifChain(name string, ifs int) string {
	return "func " + name + "(n int) int {\n\ts := 0\n" +
		strings.Repeat("\tif n > 0 {\n\t\ts++\n\t}\n", ifs) +
		"\treturn s\n}\n"
}

// chainFile is a file of the fixture holding ifChain alone: the function starts at line 3.
func chainFile(name string, ifs int) string {
	return "package m\n\n" + ifChain(name, ifs)
}

// [JUG-020]
func TestJUG020_ComplexityCannotGrowAboveTheThreshold(t *testing.T) {
	// big.go of the base: Big has 14 ifs, so cyclomatic=15 (above 10) and cognitive=14.
	base := files{"big.go": chainFile("Big", 14)}
	gate := func(t *testing.T, change files) (int, string) {
		t.Helper()
		r, first := bodiesRepo(t, base, change)
		return r.gate("complexity", "--base", first)
	}

	t.Run("a new function above the threshold is refused", func(t *testing.T) {
		// Fresh has 10 ifs: cyclomatic=11 (above 10), cognitive=10.
		code, out := gate(t, files{"fresh.go": chainFile("Fresh", 10)})

		ends(t, code, out, 1, "FAIL")
		hasExactLine(t, out, "TOO COMPLEX fresh.go:3 Fresh cyclomatic=11 cognitive=10")
	})

	t.Run("the existing function made more complex is refused", func(t *testing.T) {
		// Big goes from 14 to 20 ifs: cyclomatic=21, cognitive=20. Its first line does not change.
		code, out := gate(t, files{"big.go": chainFile("Big", 20)})

		ends(t, code, out, 1, "FAIL")
		hasExactLine(t, out, "TOO COMPLEX big.go:3 Big cyclomatic=21 cognitive=20")
	})

	t.Run("the existing function unchanged is accepted", func(t *testing.T) {
		// The file of Big changes, Big does not: the function added after it has 1 if.
		code, out := gate(t, files{"big.go": chainFile("Big", 14) + "\n" + ifChain("Small", 1)})

		ends(t, code, out, 0, "PASS")
	})

	t.Run("the existing function simplified is accepted", func(t *testing.T) {
		// Big goes from 14 to 12 ifs: cyclomatic=13, still above 10, cognitive=12.
		code, out := gate(t, files{"big.go": chainFile("Big", 12)})

		ends(t, code, out, 0, "PASS")
	})
}
