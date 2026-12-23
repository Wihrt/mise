package gate

import (
	"slices"
	"testing"
)

// imports is a Go file of package p that imports the paths.
func imports(paths ...string) string {
	src := "package p\n"
	for _, p := range paths {
		src += "import _ \"" + p + "\"\n"
	}
	return src
}

func TestTestCode(t *testing.T) {
	files := fakeFiles{
		"top/go.mod":                     "module m\nreplace r.io/alias => ./kit/testdata/alias\nreplace r.io/out => ../out/test\n",
		"top/go.work":                    "go 1.24\nuse ./tests/used\nreplace r.io/worked => ./acceptance/worked\n",
		"top/a/a.go":                     imports("m/test/impl", "m/tests", "m/x/acceptance/y", "m/testdata/impl", "fmt", "m/a/testing", "other/testdata/z", "mm/testdata"),
		"top/a/built.go":                 "//go:build never\n\n" + imports("r.io/alias/p", "r.io/worked", "r.io/used/q", "r.io/out"),
		"top/a/a_test.go":                imports("m/testdata/impl"),
		"top/tests/kit/kit.go":           imports("m/testdata/impl"),
		"top/tests/used/go.mod":          "module r.io/used\n",
		"top/svc/go.mod":                 "module s\n",
		"top/svc/s.go":                   imports("s/testdata", "m/testdata"),
		"top/testdata/other/go.mod":      "module other\n",
		"top/testdata/other/go.work":     "use ./.\n",
		"top/a/notes.txt":                imports("m/testdata/impl"),
		"top/a/testdata/fixtures/go.mod": "module other\n",
	}
	lines, err := New(committing{topGit{}, files}, files, nil, nil).TestCode("top/a", "head")
	want := []string{
		"TEST CODE IN PRODUCTION a/a.go m/test/impl",
		"TEST CODE IN PRODUCTION a/a.go m/tests",
		"TEST CODE IN PRODUCTION a/a.go m/x/acceptance/y",
		"TEST CODE IN PRODUCTION a/a.go m/testdata/impl",
		"TEST CODE IN PRODUCTION a/built.go r.io/alias/p",
		"TEST CODE IN PRODUCTION a/built.go r.io/worked",
		"TEST CODE IN PRODUCTION a/built.go r.io/used/q",
		"TEST CODE IN PRODUCTION svc/s.go s/testdata",
	}
	if err != nil || !slices.Equal(lines, want) {
		t.Errorf("%v:\n%q\nwant\n%q", err, lines, want)
	}
	for _, command := range []string{"rev-parse", "ls-tree", "cat-file"} {
		git := failing{committing{topGit{}, files}, command}
		if _, err := New(git, files, nil, nil).TestCode("top/a", "head"); err == nil {
			t.Errorf("git %s failing: no error", command)
		}
	}
}

// topGit answers the root of the repository.
type topGit struct{}

func (topGit) Run(string, ...string) (int, string) { return 0, "top\n" }
