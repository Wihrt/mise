package gate

import (
	"bytes"
	"slices"
	"strings"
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

func TestFolderOf(t *testing.T) {
	own := map[string]string{"m": "a", "m/sub": "s"}
	workspace := map[string]string{"m": "w", "x.y/z": "z"}
	for imported, want := range map[string]string{"m": "w", "m/p/q": "w/p/q", "m/sub/p": "s/p", "x.y/z/p": "z/p", "fmt": "", "mm": "", "/m": ""} {
		if got, ok := folderOf(imported, own, workspace); got != want || ok != (want != "") {
			t.Errorf("%s: %q, %v", imported, got, ok)
		}
	}
}

// A folder of tests stays one behind a link, and a link to one is one.
func TestTestCodeThroughALink(t *testing.T) {
	files := fakeFiles{"top/go.mod": "module m\n", "top/a.go": imports("m/kit", "m/testdata/back"), "top/kit": "tests/kit", "top/testdata/back": "../a"}
	lines, err := New(linking{committing{topGit{}, files}, []string{"kit", "testdata/back"}}, files, nil, nil).TestCode("top", "head")
	want := []string{"TEST CODE IN PRODUCTION a.go m/kit", "TEST CODE IN PRODUCTION a.go m/testdata/back"}
	if err != nil || !slices.Equal(lines, want) {
		t.Errorf("%v: %q", err, lines)
	}
}

// linking lists some files of the commit as symbolic links.
type linking struct {
	then  Git
	links []string
}

func (g linking) Run(dir string, args ...string) (int, string) {
	code, out := g.then.Run(dir, args...)
	for _, link := range g.links {
		out = strings.Replace(out, "100644 blob 0\t"+link+"\x00", "120000 blob 0\t"+link+"\x00", 1)
	}
	return code, out
}

// The gate alone prints the imports of test code, and fails on them.
func TestTestsNamesTestCodeInProduction(t *testing.T) {
	files := fakeFiles{"r.json": passedReport, "d/test-a.xml": junitOne, "top/go.mod": "module m\n", "top/a.go": imports("m/testdata")}
	var out bytes.Buffer
	o := TestsOptions{Report: "r.json", Reports: "d", Level: "full", Repo: "top", CheckTasks: []string{"test:a"}}
	code := New(committing{topGit{}, files}, files, nil, &out).Tests(o)
	if code != 1 || out.String() != "TEST CODE IN PRODUCTION a.go m/testdata\nFAIL\n" {
		t.Errorf("exit %d, output %q", code, out.String())
	}
}

// A repository without a commit has nothing to read, unless a base asks for a range.
func TestTestsWithoutACommit(t *testing.T) {
	files := fakeFiles{"r.json": passedReport, "d/test-a.xml": junitOne}
	for base, want := range map[string]int{"": 0, "main": 2} {
		var out bytes.Buffer
		o := TestsOptions{Report: "r.json", Reports: "d", Level: "full", Base: base, CheckTasks: []string{"test:a"}}
		if code := New(failing{committing{nil, files}, "rev-parse"}, files, nil, &out).Tests(o); code != want {
			t.Errorf("base %q: exit %d, output %q", base, code, out.String())
		}
	}
}

// Only Markdown declares criteria.
func TestSpecifiedReadsMarkdown(t *testing.T) {
	spec := func(id string) string { return "## Acceptance criteria\n\n### " + id + " — x\n" }
	files := fakeFiles{"top/docs/a.md": spec("ABC-001"), "top/a.go": spec("ABC-002")}
	r := &run{g: New(committing{nil, files}, files, nil, nil)}
	got, err := r.specified("top", "head")
	if err != nil || !slices.Equal(got, []string{"ABC-001"}) {
		t.Errorf("%v: %q", err, got)
	}
}

// The files of go are read as go reads them, and what no module provides is looked up in vendor/.
func TestTestCodeReadsModAndVendor(t *testing.T) {
	files := fakeFiles{
		"top/go.mod":                        "module m\nrequire x v0.0.0\nreplace(\n\tr.io/a => ./testdata/a\n)\nreplace r.io/far => ../far\n",
		"top/go.work":                       "go 1.24\nuse(\n\t.\n\t./tests/used\n)\n",
		"top/tests/used/go.mod":             "module r.io/used\n",
		"top/a.go":                          imports("r.io/a/p", "r.io/used", "x.io/tests/impl", "x.io/tests/gone", "r.io/far/testdata", "w.io/tests", "s.io/a"),
		"top/svc/go.mod":                    "module s\n",
		"top/svc/s.go":                      imports("y.io/testdata"),
		"top/vendor/x.io/tests/impl/i.go":   "package impl\n",
		"top/vendor/r.io/far/testdata/f.go": "package f\n",
		"top/vendor/s.io/a/a.go":            "package a\n",
		"top/svc/vendor/y.io/testdata/t.go": "package t\n",
		"top/svc/vendor/w.io/tests/t.go":    "package t\n",
	}
	lines, err := New(committing{topGit{}, files}, files, nil, nil).TestCode("top", "head")
	want := []string{
		"TEST CODE IN PRODUCTION a.go r.io/a/p",
		"TEST CODE IN PRODUCTION a.go r.io/used",
		"TEST CODE IN PRODUCTION a.go x.io/tests/impl",
		"TEST CODE IN PRODUCTION a.go r.io/far/testdata",
		"TEST CODE IN PRODUCTION svc/s.go y.io/testdata",
	}
	if err != nil || !slices.Equal(lines, want) {
		t.Errorf("%v:\n%q\nwant\n%q", err, lines, want)
	}
	for name, broken := range map[string]string{"top/go.mod": "replace (\n", "top/go.work": "nonsense x\n"} {
		kept := files[name]
		files[name] = broken
		if _, err := New(committing{topGit{}, files}, files, nil, nil).TestCode("top", "head"); err == nil {
			t.Errorf("%s unreadable: no error", name)
		}
		files[name] = kept
	}
}

// topGit answers the root of the repository.
type topGit struct{}

func (topGit) Run(string, ...string) (int, string) { return 0, "top\n" }
