package rules

import "testing"

func TestTestsGuard(t *testing.T) {
	tests := NewTests([]string{"a/b/acceptance/x_test.go", "a/b/acceptance/check.sh"})
	for file, want := range map[string]bool{
		"a/b/acceptance/x_test.go":          true,
		"a/b/acceptance/check.sh":           true,
		"a/b/acceptance/helpers.go":         true,
		"a/b/acceptance/testdata/in/x.txt":  true,
		"a/b/acceptance/testdata/x.txt":     true,
		"a/b/conftest.py":                   true,
		"a/conftest.py":                     true,
		"conftest.py":                       true,
		"a/b/acceptance/sub/helpers.go":     false,
		"a/b/acceptance/sub/testdata/x.txt": false,
		"a/b/testdata/x.txt":                false,
		"a/b/helpers_test.go":               false,
		"c/conftest.py":                     false,
		"a/b/acceptance/sub/conftest.py":    false,
		"a/b/acceptance/mise.toml":          false,
		"a/b/acceptance2/x_test.go":         false,
	} {
		if got := tests.Guard(file); got != want {
			t.Errorf("Guard(%q) = %v", file, got)
		}
	}
	root := NewTests([]string{"x_test.go"})
	for file, want := range map[string]bool{"testdata/a": true, "conftest.py": true, "y_test.go": true, "main.go": false, "d/conftest.py": false} {
		if got := root.Guard(file); got != want {
			t.Errorf("root: Guard(%q) = %v", file, got)
		}
	}
}

// Only the files the registry names are proofs: a helper of theirs is guarded, not named.
func TestTestsProof(t *testing.T) {
	tests := NewTests([]string{"a/x_test.go"})
	if !tests.Proof("a/x_test.go") || tests.Proof("a/y_test.go") || !tests.Guard("a/y_test.go") {
		t.Error("want x_test.go named, y_test.go guarded only")
	}
}

func TestFreesItsTests(t *testing.T) {
	for file, want := range map[string]bool{
		"a_test.go": true, "d/test_a.py": true, "d/a_test.py": true,
		"d/helper.go": false, "d/conftest.py": false, "d/test_a.txt": false, "d/helper.py": false,
		"d/testdata/test_a.py": false, "testdata/in/a_test.go": false,
	} {
		if FreesItsTests(file) != want {
			t.Errorf("FreesItsTests(%q) = %v", file, !want)
		}
	}
}

func TestMayUse(t *testing.T) {
	for other, want := range map[string]bool{
		"a/b/proof.py": true, "a/b/x.sh": true, "conftest.py": true, "a/conftest.py": true, "a/b/conftest.py": true,
		"a/b/test_u.py": false, "a/proof.py": false, "a/b/c/x.py": false, "c/conftest.py": false, "a/b/c/conftest.py": false,
	} {
		if MayUse(other, "a/b/test_u.py") != want {
			t.Errorf("MayUse(%q) = %v", other, !want)
		}
	}
}

func TestKeepsHelpers(t *testing.T) {
	const g = "package a\n\nimport \"testing\"\n\n"
	free := func(decl string) bool { return KeepsHelpers("d/u_test.go", g+decl, "package a\n", Diff{}, nil) }
	for decl, want := range map[string]bool{
		"func TestU(t *testing.T) {}":               true,
		"func Test(*testing.T) {}":                  true,
		"func Test_u(t *testing.T) {}":              true,
		"func BenchmarkU(b *testing.B) {}":          true,
		"func FuzzU(f *testing.F) {}":               true,
		"func Example() {}":                         true,
		"func ExampleU_second() {}":                 true,
		"func Testify(t *testing.T) {}":             false,
		"func helper(t *testing.T) {}":              false,
		"func TestU() {}":                           false,
		"func TestU(t, u *testing.T) {}":            false,
		"func TestU(t *testing.T, n int) {}":        false,
		"func TestU(t testing.T) {}":                false,
		"func TestU(t *T) {}":                       false,
		"func TestU(t *other.T) {}":                 false,
		"func TestU(t *a.testing.T) {}":             false,
		"func TestU(b *testing.B) {}":               false,
		"func TestU(t *testing.T) int { return 1 }": false,
		"func TestU[V any](t *testing.T) {}":        false,
		"func (s S) TestU(t *testing.T) {}":         false,
		"func ExampleU() int { return 1 }":          false,
		"func ExampleU(n int) {}":                   false,
		"func TestMain(m *testing.M) {}":            false,
		"type TestU int":                            false,
	} {
		if free(decl) != want {
			t.Errorf("free(%q) = %v", decl, !want)
		}
	}
	const test = g + "func TestU(t *testing.T) {}\n"
	const py = "def a():\n    pass\n"
	cases := []struct {
		name, file, before, after string
		others                    []File
		want                      bool
	}{
		{"go test named in the folder", "d/u_test.go", test, "package a\n", []File{{"d/a.txt", "call TestU()"}}, false},
		{"go test named elsewhere only", "d/u_test.go", test, "package a\n", []File{{"conftest.py", "TestU"}}, true},
		{"go helper imports swapped", "d/u_test.go", test + "func h() {}\n", "package a\n\nimport testing \"x\"\n\nfunc h() {}\n", nil, false},
		{"go unreadable", "d/u_test.go", test, "func {", nil, false},
		{"go unreadable before", "d/u_test.go", "func {", test, nil, false},
		{"py free", "d/test_u.py", py, "x", nil, true},
		{"py named", "d/test_u.py", py, "x", []File{{"d/a.py", "from test_u import a"}}, false},
		{"py named, only appended", "d/test_u.py", py, py + "def test_b():\n    pass\n", []File{{"d/a.py", "test_u"}}, true},
		{"py named outside Python", "d/test_u.py", py, "x", []File{{"d/a.txt", "test_u"}}, true},
		{"py helper", "d/conftest.py", py, "x", nil, false},
		{"lossy", "d/test_u.py", "a = '\ufffd'\n", "b\n", nil, false},
	}
	for _, c := range cases {
		if got := KeepsHelpers(c.file, c.before, c.after, Diff{}, c.others); got != c.want {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}

// A test function the file itself calls, at the base or at the head, is a helper; a comment calls nothing.
func TestKeepsHelpersUsedInTheirFile(t *testing.T) {
	const head = "package a\n\n"
	const called, alone, example = "func h() { ExampleY() }\n", "// ExampleY is ExampleY.\n", "func ExampleY() { println(1) }\n"
	const empty = "func ExampleY() {}\n"
	for name, c := range map[string]struct {
		before, after string
		want          bool
	}{
		"called":                    {called + example, called + empty, false},
		"called at the head only":   {alone + example, called + alone + empty, false},
		"called at the base only":   {called + example, alone + empty, false},
		"named by comments only":    {alone + example, alone + empty, true},
		"the name of a method only": {alone + example + "func (S) ExampleY() {}\n", alone + empty + "func (S) ExampleY() {}\n", true},
	} {
		if got := KeepsHelpers("u_test.go", head+c.before, head+c.after, Diff{}, nil); got != c.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}
