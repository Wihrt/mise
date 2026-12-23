package rules

import (
	"slices"
	"strings"
	"testing"
)

func TestFolds(t *testing.T) {
	for name, want := range map[string]bool{
		"test_a1": false, "somme_é": false, "À": false, "ɏ": false, "Ḁ": false, "ỿ": false,
		"ａ": true, "\u0080": true, "¿": true, "ɐ": true, "ᵿ": true, "ἀ": true, "×": true, "ĳ": true, "ſ": true, "e\u0301": true, "ª": true,
	} {
		if folds(name) != want {
			t.Errorf("folds(%q) = %v", name, !want)
		}
	}
}

func TestBlocks(t *testing.T) {
	text := "# head\n'''Doc\n\ntail'''\nimport os\n\n@mark(\n\"a\\\")\"\n)\n# c\ndef test_a():\n    s = \"\"\"\ndef no\n\n\"\"\"\n\n" +
		"x, y = (1, \"#\", '{')  # ([\"\nclass TestB:\n    pass\nclass testing: ...\nz = 1 + \\\n2\nasync def check[T](): pass\n"
	found, ok := blocks(text)
	var got []string
	for _, b := range found {
		if b.test {
			got = append(got, "test "+b.key)
		} else {
			got = append(got, b.key)
		}
	}
	want := []string{"'''Doc\n\ntail'''", "import os", "test test_a", "x, y", "test TestB", "testing", "z", "check"}
	if !ok || !slices.Equal(got, want) {
		t.Fatalf("got %q, %v", got, ok)
	}
	lines := []string{"'''Doc", "", "tail'''"}
	if !slices.Equal(found[0].lines, lines) || len(found[2].lines) != 8 {
		t.Errorf("lines %q and %q", found[0].lines, found[2].lines)
	}
	for _, unsafe := range []string{"x = \"a\n", "x = (\n", "x = '''\n", "x = 1\fy\n", "x = 1\ry\n", "x = 1 + \\\n"} {
		if _, ok := blocks(unsafe); ok {
			t.Errorf("%q: split", unsafe)
		}
	}
	for _, safe := range []string{"", "x = 'a\\\nb'\n", "x = \"a\"  # '\\\ny = 1\r\n", "x = ''\n", "x = f\"{y['a']}\"\n"} {
		if _, ok := blocks(safe); !ok {
			t.Errorf("%q: not split", safe)
		}
	}
}

func TestKeepsHelpers(t *testing.T) {
	const py = "import os\ndef check():\n    pass\ndef test_u():\n    assert 1\n"
	const g = "package a\n\nimport \"testing\"\n\nfunc TestU(t *testing.T) {}\n"
	const helped = g + "\nfunc Testify() {}\n"
	cases := []struct {
		name, file, before, after string
		want                      bool
	}{
		{"py test removed", "a_test.py", py, "import os\ndef check():\n    pass\n", true},
		{"py pytestmark", "test_u.py", py, py + "pytestmark = 1\n", false},
		{"py redefined helper", "test_u.py", py, py + "def check():\n    pass\n", false},
		{"py unsplittable before", "test_u.py", "x = (\n", "x = (\n", false},
		{"py unsplittable after", "test_u.py", py, py + "x = (\n", false},
		{"py unsplittable after, tests only", "test_u.py", "def test_u():\n    pass\n", "def test_u():\n    x = (\n", false},
		{"py unsplittable before, tests only", "test_u.py", "def test_u():\n    x = (\n", "def test_u():\n    pass\n", false},
		{"py not collected", "helper.py", py, "import os\ndef check():\n    pass\n", false},
		{"go imports of tests only", "a_test.go", g, "package a\n", true},
		{"go helper named like a test", "a_test.go", helped, g, false},
		{"go import of a helper swapped", "a_test.go", helped, "package a\n\nimport testing \"x\"\n\nfunc Testify() {}\n", false},
		{"go not a test file", "a.go", g, "package a\n", false},
		{"go unreadable", "a_test.go", g, "func {", false},
		{"go unreadable before", "a_test.go", "func {", g, false},
		{"lossy", "a_test.go", g + "// \ufffd\n", g + "// \ufffd\n", true},
		{"data", "a.txt", "a\n", "b\n", false},
	}
	for _, c := range cases {
		diff := Diff{Removed: c.name == "data"}
		if got := KeepsHelpers(c.file, c.before, c.after, diff); got != c.want {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
	if KeepsHelpers("a_test.go", "// \ufffd", "// \ufffd", Diff{Removed: true}) {
		t.Error("a change only the diff sees")
	}
}

func TestKeptApartFromMain(t *testing.T) {
	const g = "package a\n\nfunc TestA() {}\n\nvar x = 1\n\ntype S[T any] struct{}\n\nfunc (s *S[T]) M() {}\n\nfunc (S[T]) N() {}\n"
	changedM := "package a\n\nfunc TestA() {}\n\nvar x = 1\n\ntype S[T any] struct{}\n\nfunc (s *S[T]) M() { _ = 1 }\n\nfunc (S[T]) N() {}\n"
	const py = "def test_a():\n    assert 1\n"
	const mainPy = "def test_a():\n    assert 2\n"
	const twins = "package a\n\nfunc init() { println(\"one\") }\n\nfunc init() { println(\"two\") }\n"
	const pyTwins = "def test_a():\n    assert 1\ndef test_a():\n    assert 2\n"
	cases := []struct {
		name, file, then, base, head string
		want                         bool
	}{
		{"go method changed by main", "a_test.go", g, changedM, changedM, true},
		{"go method changed by branch", "a_test.go", g, g, changedM, false},
		{"go new init", "a_test.go", g, changedM, changedM + "\nfunc init() {}\n", false},
		{"go unreadable then", "a.go", "func {", g, g, false},
		{"go unreadable base", "a.go", g, "func {", g, false},
		{"go unreadable head", "a.go", g, g, "func {", false},
		{"go one init of two changed by branch", "a_test.go", twins, twins, strings.Replace(twins, "one", "other", 1), false},
		{"py one definition of two changed by branch", "test_a.py", pyTwins, pyTwins, strings.Replace(pyTwins, "1", "3", 1), false},
		{"py changed by main", "test_a.py", py, mainPy, mainPy, true},
		{"pyi changed by main", "a.pyi", py, mainPy, mainPy, true},
		{"py main and new helper", "test_a.py", py, mainPy + "def h(): pass\n", mainPy + "def h(): pass\n", true},
		{"py changed by branch", "test_a.py", py, mainPy, py + "def test_a():\n    pass\n", false},
		{"py name taken back", "test_a.py", py, mainPy, mainPy + "from x import test_a\n", false},
		{"py unsplittable then", "test_a.py", "(", py, py, false},
		{"py unsplittable base", "test_a.py", py, "(", py, false},
		{"py unsplittable head", "test_a.py", py, py, "(", false},
		{"data", "a.txt", "a", "b", "b", false},
		{"lossy", "a_test.go", g + "// \ufffd", g, g, false},
	}
	for _, c := range cases {
		if got := KeptApartFromMain(c.file, c.then, c.base, c.head); got != c.want {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}
