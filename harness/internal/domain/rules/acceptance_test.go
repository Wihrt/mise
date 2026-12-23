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
		{"new helper, method, constant, type", before + "\nfunc helper() {}\n\ntype S int\n\nfunc (S) init() {}\n\nfunc (S) TestMain() {}\n\nconst c = 1\n", true},
		{"new init", before + "\nfunc init() {}\n", false},
		{"new TestMain", before + "\nfunc TestMain(m *testing.M) {}\n", false},
		{"new variable", before + "\nvar y = 1\n", false},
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
	if OnlyAddsTests("a_test.go", "package a\n", "package a\nfunc {\n", Diff{}) {
		t.Error("unreadable after, nothing declared before")
	}
}

func TestOnlyAddsTestsElsewhere(t *testing.T) {
	added := Diff{Added: []Block{{Line: 1, Lines: []string{"    x"}}}}
	if !OnlyAddsTests("tests/a.txt", "", "", added) || OnlyAddsTests("tests/a.txt", "", "", Diff{Removed: true}) {
		t.Error("only a removed line rewrites")
	}
	gone := Diff{Removed: true}
	if !OnlyAddsTests("tests/a.txt", "a", "a\nb\n", gone) || OnlyAddsTests("tests/a.txt", "a", "ab\n", gone) ||
		OnlyAddsTests("tests/a.txt", "a\n", "a\n\nb\n", gone) {
		t.Error("only a line after a missing final newline")
	}
}
