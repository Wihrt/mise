package evidence

import (
	"strings"
	"testing"
)

// change is a file before and after; the added lines are those of after that before does not hold.
func adds(path, before, after string) bool {
	old := map[string]bool{}
	for _, line := range strings.Split(before, "\n") {
		old[line] = true
	}
	var added []string
	for _, line := range strings.Split(after, "\n") {
		if !old[line] {
			added = append(added, line)
		}
	}
	return AddsProduction(path, before, after, added)
}

const (
	goFile = "package a\n\n/*\nAdd adds.\n*/\nfunc Add(x, y int) int { return x + y }\n"
	pyFile = "def add(x, y):\n    \"\"\"Add.\n\n    Two integers.\n    \"\"\"\n    return x + y\n"
	goRaw  = "package a\n\nfunc Help() string {\n\treturn `usage:\nnone\n`\n}\n"
	cgo    = "package a\n\n// #include <stdio.h>\nimport \"C\"\n"
)

func insert(src, before, line string) string {
	return strings.Replace(src, before, line+"\n"+before, 1)
}

func TestAddsProduction(t *testing.T) {
	for name, c := range map[string]struct {
		path, before, after string
		want                bool
	}{
		"go code":                             {"a/x.go", "", "package a\n", true},
		"code behind a block end":             {"a/x.go", goFile, insert(goFile, "*/", `// */ func init() { println("PWNED") } /*`), true},
		"code in a raw string":                {"a/x.go", goRaw, insert(goRaw, "`\n}", "// ` + func() string { return \"\" }() + `"), true},
		"a directive":                         {"a/x.go", goFile, insert(goFile, "func Add", "//go:noinline"), true},
		"an export":                           {"a/x.go", goFile, insert(goFile, "func Add", "//export Add"), true},
		"a line directive":                    {"a/x.go", goFile, insert(goFile, "func Add", "//line x.go:1"), true},
		"an old build constraint":             {"a/x.go", goFile, "// +build ignore\n\n" + goFile, true},
		"a cgo comment":                       {"a/x.go", cgo, insert(cgo, "import", "// static void p(void) {}"), true},
		"cgo by an escaped import":            {"a/x.go", strings.Replace(cgo, `"C"`, `"\x43"`, 1), insert(strings.Replace(cgo, `"C"`, `"\x43"`, 1), "import", "// int p;"), true},
		"refused by the lexer":                {"a/x.go", goFile, goFile + "/* open\n", true},
		"a comment beside a string":           {"a/x.go", goRaw, insert(goRaw, "func Help", "// Help says."), false},
		"an explicit semicolon":               {"a/x.go", "package a\n\nfunc f() { for g() {\n} }\n", "package a\n\nfunc f() { for ; g(); {\n} }\n", true},
		"reordered code":                      {"a/x.go", "package a\n\nvar a, b = f(), g()\n", "package a\n\nvar b, a = f(), g()\n", true},
		"a doc comment reworded":              {"a/x.go", goFile, strings.Replace(goFile, "Add adds.", "Add adds two integers.", 1), false},
		"a doc comment added":                 {"a/x.go", goFile, insert(goFile, "func Add", "// Add is pure."), false},
		"gofmt alignment only":                {"a/x.go", "package a\nvar x  =  1\nfunc f( ){ g() }\n", "package a\n\nvar x = 1\n\nfunc f() { g() }\n", false},
		"a removed not":                       {"a/x.go", "package a\n\nfunc f(admin bool) {\n\tif !admin {\n\t}\n}\n", "package a\n\nfunc f(admin bool) {\n\tif admin {\n\t}\n}\n", true},
		"removed lines":                       {"a/x.go", "package a\n\nfunc f(x bool) {\n\tif x {\n\t\treturn\n\t}\n\tg()\n}\n", "package a\n\nfunc f(x bool) {\n\tg()\n}\n", false},
		"a removed line of a raw string":      {"a/x.go", goRaw, strings.Replace(goRaw, "none\n", "", 1), true},
		"a C string is not cgo":               {"a/x.go", "package a\n\n// Env is the locale.\nvar Env = \"C\"\n", "package a\n\n// Env is the locale of the commands.\nvar Env = \"C\"\n", false},
		"cgo import removed":                  {"a/x.go", cgo, "package a\n", false},
		"a comment as cgo leaves":             {"a/x.go", cgo, "package a\n\n// Package a is pure Go.\n", true},
		"a line shortened after a raw string": {"a/x.go", "package a\n\nfunc f(y string) {\n\tx = `a\nb` + y\n}\n", "package a\n\nfunc f(y string) {\n\tx = `a\nb`\n}\n", true},
		"cgo in a group":                      {"a/x.go", "package a\n\nimport (\n\t_ `C`\n)\n", "package a\n\n// int p;\nimport (\n\t_ `C`\n)\n", true},
		"removed code":                        {"a/x.go", goFile + "func B() {}\n", goFile, false},
		"a go test":                           {"a/x_test.go", "", "package a\n", false},
		"not a test by its name":              {"a/add_test.impl.go", "", "package a\n\nfunc init() {}\n", true},
		"python code":                         {"a/x.py", "", "x = 1\n", true},
		"python comment":                      {"a/x.py", pyFile, insert(pyFile, "    return", "    # why"), false},
		"python blank":                        {"a/x.py", pyFile, pyFile + "\n\n", false},
		"python removal":                      {"a/x.py", pyFile + "x = 1\n", pyFile, false},
		"python test directory":               {"tests/unit/x.py", "", "x = 1\n", false},
		"code after a docstring":              {"a/x.py", pyFile, insert(pyFile, `    """`+"\n    return", `# """; __import__("os"); """`), true},
		"single triple quote":                 {"a/x.py", pyFile, insert(pyFile, "    return", "# '''"), true},
		"an encoding word further down":       {"a/x.py", "x = 1\n\ny = 2\n", "x = 1\n\n# Base64 decoding: done by the caller.\ny = 2\n", false},
		"an encoding on the second line":      {"a/x.py", "#!/usr/bin/env python\n", "#!/usr/bin/env python\n# -*- coding: utf-7 -*-\n", true},
		"an encoding declaration":             {"a/x.py", "", "# coding: raw_unicode_escape\n", true},
		"an escape":                           {"a/x.py", "", `# \u000aimport os` + "\n", true},
		"after a continuation":                {"a/x.py", "s = 'a\\\n'\n", "s = 'a\\\n# b'\n", true},
		"lone carriage return":                {"a/x.py", "", "# note\rimport os\n", true},
		"inside an f-string":                  {"a/x.py", "s = f\"\"\"\n\"\"\"\n", "s = f\"\"\"\n# {exit()}\n\"\"\"\n", true},
		"braces without f-string":             {"a/x.py", "", "# gives {a: b}\n", false},
		"stub":                                {"a/x.pyi", "", "x: int\n", true},
		"markdown":                            {"docs/x.md", "", "# Title\ntext\n", false},
	} {
		if got := adds(c.path, c.before, c.after); got != c.want {
			t.Errorf("%s: got %v, want %v", name, got, c.want)
		}
	}
}
