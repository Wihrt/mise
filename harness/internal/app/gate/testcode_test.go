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
		"top/a/testing/t.go":             "package testing\n",
	}
	lines, err := New(committing{topGit{}, files}, files, nil, nil).TestCode("top/a", "head")
	want := []string{
		"FOLDER OUTSIDE THE REPOSITORY go.mod ../out/test",
		"TEST CODE IN PRODUCTION a/a.go m/test/impl",
		"TEST CODE IN PRODUCTION a/a.go m/tests",
		"TEST CODE IN PRODUCTION a/a.go m/x/acceptance/y",
		"TEST CODE IN PRODUCTION a/a.go m/testdata/impl",
		"TEST CODE IN PRODUCTION a/built.go r.io/alias/p",
		"TEST CODE IN PRODUCTION a/built.go r.io/worked",
		"TEST CODE IN PRODUCTION a/built.go r.io/used/q",
		"TEST CODE IN PRODUCTION svc/s.go s/testdata",
		"TEST CODE IN PRODUCTION svc/s.go m/testdata",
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

func TestFoldersOf(t *testing.T) {
	b := build{folders: map[string][]string{"m": {"a", "w"}, "m/sub": {"s", "t"}, "x.y/z": {"z"}}}
	for imported, want := range map[string][]string{
		"m": {"a", "w"}, "m/sub/p": {"s/p", "t/p", "a/sub/p", "w/sub/p"}, "x.y/z/p": {"z/p"}, "fmt": nil, "mm": nil, "/m": nil,
	} {
		if got := b.foldersOf(imported); !slices.Equal(got, want) {
			t.Errorf("%s: %q", imported, got)
		}
	}
}

// go applies the replacements and the vendor/ of the main module to the whole build, whichever module a file is in.
func TestTestCodeReadsEveryFileWithEveryModule(t *testing.T) {
	want := []string{"TEST CODE IN PRODUCTION other/o.go x/sub"}
	for name, files := range map[string]fakeFiles{
		"replace of another go.mod": {"top/go.mod": "module m\nreplace x => ./testdata/x\n",
			"top/other/go.mod": "module o\nreplace x => ../ok\n", "top/ok/sub/s.go": "package s\n"},
		"vendor of another go.mod": {"top/go.mod": "module m\n", "top/other/go.mod": "module o\n",
			"top/vendor/x/sub": "../../testdata", "top/testdata/t.go": "package t\n"},
		"a use of a module of testdata": {"top/go.work": "use (\n./testdata/x\n./other\n)\n", "top/other/go.mod": "module o\n",
			"top/testdata/x/go.mod": "module x\n"},
	} {
		files["top/other/o.go"] = imports("x/sub")
		git := linking{committing{topGit{}, files}, []string{"vendor/x/sub"}}
		lines, err := New(git, files, nil, nil).TestCode("top", "head")
		if err != nil || !slices.Equal(lines, want) {
			t.Errorf("%s: %v: %q", name, err, lines)
		}
	}
}

// An import of a dependency a go.mod requires under a module path of the repository is not one of its folders.
func TestTestCodeLeavesARequiredModule(t *testing.T) {
	const mod = "module m\nrequire (\nm/v3 v3.0.0\nm/kit/tests v0.0.0\nm/gone v0.0.0\nm/r v0.0.0\nm/testdata v0.0.0\nm/linked v0.0.0\n)\n" +
		"replace m/gone => ./nowhere\nreplace m/r => r.io/fork v1.0.0\n"
	files := fakeFiles{
		"top/go.mod": mod, "top/kit/k.go": "package k\n", "top/v3/held/h.go": "package h\n", "top/testdata/t.go": "package t\n", "top/linked": "/src",
		"top/a.go": imports("m/v3", "m/v3/p", "m/v3/testdata", "m/kit/tests", "m/gone", "m/r", "m/other", "m/v3/held", "/m", "m/testdata", "m/linked"),
	}
	lines, err := New(linking{committing{topGit{}, files}, []string{"linked"}}, files, nil, nil).TestCode("top", "head")
	want := []string{
		"FOLDER OUTSIDE THE REPOSITORY a.go m/gone",
		"FOLDER OUTSIDE THE REPOSITORY a.go m/r",
		"FOLDER OUTSIDE THE REPOSITORY a.go m/other",
		"TEST CODE IN PRODUCTION a.go m/testdata",
		"FOLDER OUTSIDE THE REPOSITORY a.go m/linked",
	}
	if err != nil || !slices.Equal(lines, want) {
		t.Errorf("%v:\n%q", err, lines)
	}
}

// A go.mod go cannot read stops the pass when Go code is under it, or a go.work uses it.
func TestTestCodeUnreadableGoMod(t *testing.T) {
	const broken = "module {{ .Module }}\n"
	for name, c := range map[string]struct {
		files fakeFiles
		stops bool
	}{
		"scaffold without Go code": {fakeFiles{"top/s/go.mod": broken, "top/s/a.go.tmpl": "", "top/a.go": imports("fmt")}, false},
		"Go code under it":         {fakeFiles{"top/s/go.mod": broken, "top/s/a.go": "package a\n"}, true},
		"used from testdata":       {fakeFiles{"top/go.work": "use ./testdata/x\n", "top/testdata/x/go.mod": broken}, true},
	} {
		lines, err := New(committing{topGit{}, c.files}, c.files, nil, nil).TestCode("top", "head")
		if (err != nil) != c.stops || len(lines) != 0 {
			t.Errorf("%s: %v: %q", name, err, lines)
		}
	}
}

// go picks one folder for a module path, by rules the gate does not replay: one folder of tests among them is enough.
func TestTestCodeReadsEveryFolder(t *testing.T) {
	for name, files := range map[string]fakeFiles{
		"two versions, tests first":  {"top/go.mod": "module m\nreplace x v1.0.0 => ./testdata/x\nreplace x v0.0.0 => ./ok\n"},
		"two versions, tests last":   {"top/go.mod": "module m\nreplace x v0.0.0 => ./ok\nreplace x v1.0.0 => ./testdata/x\n"},
		"go.work hides go.mod":       {"top/go.mod": "module m\nreplace x => ./testdata/x\n", "top/go.work": "replace x => ./ok\n"},
		"go.work hides go.work":      {"top/go.mod": "module m\n", "top/a/go.work": "replace x => ../testdata/x\n", "top/b/go.work": "replace x => ../ok\n"},
		"used module hides go.mod":   {"top/go.mod": "module m\nreplace x => ./testdata/x\n", "top/go.work": "use ./ok\n", "top/ok/go.mod": "module x\n"},
		"used modules of one path":   {"top/go.mod": "module m\n", "top/go.work": "use (\n./testdata/x\n./ok\n)\n", "top/ok/go.mod": "module x\n", "top/testdata/x/go.mod": "module x\n"},
		"a shorter path has a tests": {"top/go.mod": "module m\nreplace x => ./kit\nreplace x/sub => ./ok\n", "top/kit/sub": "tests/sub"},
		"vendor beside a replace":    {"top/go.mod": "module m\nreplace x => ./ok\n", "top/vendor/x/sub": "../../testdata", "top/testdata/t.go": "package t\n"},
	} {
		files["top/a.go"] = imports("x/sub")
		git := linking{committing{topGit{}, files}, []string{"kit/sub", "vendor/x/sub"}}
		lines, err := New(git, files, nil, nil).TestCode("top", "head")
		if err != nil || !slices.Equal(lines, []string{"TEST CODE IN PRODUCTION a.go x/sub"}) {
			t.Errorf("%s: %v: %q", name, err, lines)
		}
	}
}

// A folder written from the root of the machine, or out of the repository, is not one of the commit, even when it leads
// back to the checkout: it is refused where it is written, once.
func TestTestCodeRefusesAFolderOutside(t *testing.T) {
	files := fakeFiles{
		"top/go.mod": "module m\nreplace x => /src/m/testdata/x\nreplace y v1.0.0 => ./ok\nreplace b => ../top/testdata/x\n" +
			"replace e => ..\n",
		"top/go.work":    "use (\n.\n/src/m/testdata/u\n../top/testdata/x\n./missing\n)\nreplace z => \"/a b\"\n",
		"top/a.go":       imports("x/p", "y", "b"),
		"top/b.go":       imports("z"),
		"top/ok/y.go":    "package y\n",
		"top/sub/go.mod": "module s\nreplace w => /w\nreplace v => ../../v\n",
		"top/sub/s.go":   imports("fmt"),
	}
	lines, err := New(committing{topGit{}, files}, files, nil, nil).TestCode("top", "head")
	want := []string{
		"FOLDER OUTSIDE THE REPOSITORY go.mod /src/m/testdata/x",
		"FOLDER OUTSIDE THE REPOSITORY go.mod ../top/testdata/x",
		"FOLDER OUTSIDE THE REPOSITORY go.mod ..",
		"FOLDER OUTSIDE THE REPOSITORY go.work /src/m/testdata/u",
		"FOLDER OUTSIDE THE REPOSITORY go.work ../top/testdata/x",
		"FOLDER OUTSIDE THE REPOSITORY go.work ./missing",
		"FOLDER OUTSIDE THE REPOSITORY go.work /a b",
		"FOLDER OUTSIDE THE REPOSITORY sub/go.mod /w",
		"FOLDER OUTSIDE THE REPOSITORY sub/go.mod ../../v",
	}
	if err != nil || !slices.Equal(lines, want) {
		t.Errorf("%v:\n%q\nwant\n%q", err, lines, want)
	}
}

// What an import leads to is in the commit, and judged, or refused.
func TestTestCodeRefusesWhatTheCommitCannotShow(t *testing.T) {
	outside := []string{"FOLDER OUTSIDE THE REPOSITORY a.go x/sub"}
	for name, c := range map[string]struct {
		files fakeFiles
		links []string
		want  []string
	}{
		"absolute link": {fakeFiles{"top/go.mod": "module x\n", "top/sub": "/src/testdata"}, []string{"sub"}, outside},
		"link that leaves and comes back": {fakeFiles{"top/go.mod": "module x\n", "top/sub": "../top/kit", "top/kit/k.go": "package k\n"},
			[]string{"sub"}, outside},
		"replace to a link": {fakeFiles{"top/go.mod": "module m\nreplace x => ./lx\n", "top/lx": "/src"}, []string{"lx"}, outside},
		"link loop":         {fakeFiles{"top/go.mod": "module x\n", "top/sub": "sub"}, []string{"sub"}, outside},
		"package the commit does not hold": {fakeFiles{"top/go.mod": "module x\n", "top/sub/notes.md": "",
			"top/sub/deeper/d.go": "package d\n"}, nil, outside},
		"replaced folder that is not there": {fakeFiles{"top/go.mod": "module m\nreplace x => ./gen\n"}, nil, outside},
		"vendor behind a link":              {fakeFiles{"top/go.mod": "module m\n", "top/vendor": "/src/vendor"}, []string{"vendor"}, outside},
		"one folder of two": {fakeFiles{"top/go.mod": "module m\nreplace x v1.0.0 => ./ok\nreplace x v1.1.0 => ./lx\n",
			"top/ok/sub/s.go": "package s\n", "top/lx": "/src"}, []string{"lx"}, outside},
		"go.mod that is a link": {fakeFiles{"top/go.mod": "/src/go.mod"}, []string{"go.mod"},
			[]string{"FOLDER OUTSIDE THE REPOSITORY go.mod /src/go.mod"}},
		"go.work that is a link": {fakeFiles{"top/go.work": "../go.work"}, []string{"go.work"},
			[]string{"FOLDER OUTSIDE THE REPOSITORY go.work ../go.work"}},
	} {
		c.files["top/a.go"] = imports("x/sub")
		lines, err := New(linking{committing{topGit{}, c.files}, c.links}, c.files, nil, nil).TestCode("top", "head")
		if err != nil || !slices.Equal(lines, c.want) {
			t.Errorf("%s: %v: %q", name, err, lines)
		}
	}
}

// A Go file that is a link is judged where it leads, when that is production Go of the commit.
func TestTestCodeReadsLinkedFiles(t *testing.T) {
	files := fakeFiles{
		"top/go.mod": "module m\n", "top/kit/k.go": "package k\n", "top/testdata/t.go": "package t\n", "top/kit/n.txt": "",
		"top/a_test.go": "package a\n",
		"top/abs.go":    "/src/x.go", "top/gone.go": "gen/x.go", "top/loop.go": "loop.go", "top/fixture.go": "testdata/t.go",
		"top/test.go": "a_test.go", "top/text.go": "kit/n.txt", "top/honest.go": "kit/k.go",
		// No link away from Go code weighs.
		"top/docs.md": "/src/docs.md", "top/.env": "../env", "top/loopa": "loopb", "top/loopb": "loopa",
	}
	links := []string{"abs.go", "gone.go", "loop.go", "fixture.go", "test.go", "text.go", "honest.go", "docs.md", ".env", "loopa", "loopb"}
	lines, err := New(linking{committing{topGit{}, files}, links}, files, nil, nil).TestCode("top", "head")
	want := []string{
		"FOLDER OUTSIDE THE REPOSITORY abs.go /src/x.go",
		"TEST CODE IN PRODUCTION fixture.go testdata/t.go",
		"FOLDER OUTSIDE THE REPOSITORY gone.go gen/x.go",
		"FOLDER OUTSIDE THE REPOSITORY loop.go loop.go",
		"TEST CODE IN PRODUCTION test.go a_test.go",
		"UNJUDGED GO FILE text.go kit/n.txt",
	}
	if err != nil || !slices.Equal(lines, want) {
		t.Errorf("%v:\n%q\nwant\n%q", err, lines, want)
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
		"FOLDER OUTSIDE THE REPOSITORY go.mod ../far",
		"TEST CODE IN PRODUCTION a.go r.io/a/p",
		"TEST CODE IN PRODUCTION a.go r.io/used",
		"TEST CODE IN PRODUCTION a.go x.io/tests/impl",
		"TEST CODE IN PRODUCTION a.go r.io/far/testdata",
		"TEST CODE IN PRODUCTION a.go w.io/tests",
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
