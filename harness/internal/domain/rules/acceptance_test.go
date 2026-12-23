package rules

import (
	"reflect"
	"testing"
)

func TestParseDiff(t *testing.T) {
	diff := "diff --git a/a b/a\nindex 1..2 100644\n--- a/a\n+++ b/a\n" +
		"@@ -0,0 +1,2 @@\n+one\n+@@ -1 +9 @@\n" +
		"@@ -3 +5 @@ x\n-old\n\\ No newline at end of file\n+++ b/x\n" +
		"@@ -7,0 +10 @@\n+ten\n" +
		"diff --git a/a b/a\n--- /dev/null\n+++ b/a\n@@ -0,0 +1 @@\n+target\n"
	want := Diff{Removed: true, Added: []Block{
		{Line: 1, Lines: []string{"one", "@@ -1 +9 @@"}},
		{Line: 5, Lines: []string{"++ b/x"}},
		{Line: 10, Lines: []string{"ten"}},
		{Line: 1, Lines: []string{"target"}},
	}}
	if got := ParseDiff(diff); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got := ParseDiff("--- a/a\n+++ b/a\n@@ -1 +0,0 @@\n-first\n"); !got.Removed || got.Added != nil {
		t.Errorf("first line removed: %+v", got)
	}
	if got := ParseDiff("diff --git a/a b/a\nold mode 100644\nnew mode 100755\n"); got.Removed || got.Added != nil {
		t.Errorf("mode only: %+v", got)
	}
}

// inserted is the diff of one insertion of count lines at the line of the new file.
func inserted(line int, lines ...string) Diff {
	return Diff{Added: []Block{{Line: line, Lines: lines}}}
}

func TestOnlyAddsTestsPython(t *testing.T) {
	cases := []struct {
		name  string
		after string
		diff  Diff
		want  bool
	}{
		{"appended", "a\ndef b():\n    pass\n", inserted(2, "def b():", "    pass"), true},
		{"before a definition", "@d\ndef b():\n    pass\ndef a():\n", inserted(1, "@d", "def b():", "    pass"), true},
		{"blank and comment lines first", "a\n\n  # c\ndef b(): ...\n", inserted(2, "", "  # c", "def b(): ..."), true},
		{"comment only", "a\n# c\n", inserted(2, "# c"), true},
		{"starts indented", "def a():\n    x\n    return\n", inserted(3, "    return"), false},
		{"starts with a form feed", "a\n\f    return\n", inserted(2, "\f    return"), false},
		{"indented line follows", "def a():\ny = 1\n\n# c\n    x\n", inserted(2, "y = 1"), false},
		{"ends with a decorator", "@d\n\n# c\ndef a():\n", inserted(1, "@d", "", "# c"), false},
		{"decorator closed by brackets", "@d(\n[\n1\n]\n)\ndef a():\n", inserted(1, "@d(", "[", " 1", "]", ")"), false},
		{"long signature", "def b(\n) -> None: ...\n", inserted(1, "def b(", ") -> None: ..."), true},
		{"decorator then definition", "@d\ndef b(): ...\n", inserted(1, "@d", "def b(): ..."), true},
	}
	for _, c := range cases {
		for _, file := range []string{"test_a.py", "test_a.pyi"} {
			if got := OnlyAddsTests(file, "", c.after, c.diff); got != c.want {
				t.Errorf("%s: %s: got %v", file, c.name, got)
			}
		}
	}
	if OnlyAddsTests("test_a.py", "", "", Diff{Removed: true}) {
		t.Error("a removed line")
	}
}

func TestOnlyAddsTestsGo(t *testing.T) {
	const before = "package a\n\nimport \"testing\"\n\n// A.\nfunc TestA(t *testing.T) {}\n\nvar x = 1\nvar _ = x\nvar _ = x\n"
	cases := []struct {
		name, after string
		want        bool
	}{
		{"same", before, true},
		{"new test, import in a block", "package a\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestB(t *testing.T) {}\n\n" +
			"// A.\nfunc TestA(t *testing.T) {}\n\nvar x = 1\nvar _ = x\nvar _ = x\n", true},
		{"import renamed", "package a\n\nimport y \"testing\"\n\n// A.\nfunc TestA(t *testing.T) {}\n\nvar x = 1\nvar _ = x\nvar _ = x\n", false},
		{"doc changed", "package a\n\nimport \"testing\"\n\n// B.\nfunc TestA(t *testing.T) {}\n\nvar x = 1\nvar _ = x\nvar _ = x\n", false},
		{"one of two twins removed", "package a\n\nimport \"testing\"\n\n// A.\nfunc TestA(t *testing.T) {}\n\nvar x = 1\nvar _ = x\n", false},
		{"doc of a variable changed", "package a\n\nimport \"testing\"\n\n// A.\nfunc TestA(t *testing.T) {}\n\n// X.\nvar x = 1\nvar _ = x\nvar _ = x\n", false},
		{"unreadable", before + "func {\n", false},
	}
	for _, c := range cases {
		if got := OnlyAddsTests("a_test.go", before, c.after, Diff{}); got != c.want {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
	if OnlyAddsTests("a_test.go", "func {", before, Diff{}) {
		t.Error("unreadable before")
	}
}

func TestOnlyAddsTestsElsewhere(t *testing.T) {
	if !OnlyAddsTests("tests/a.txt", "", "", inserted(1, "    x")) || OnlyAddsTests("tests/a.txt", "", "", Diff{Removed: true}) {
		t.Error("only a removed line rewrites")
	}
}
