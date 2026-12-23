package rules

import "testing"

func TestLosesItsTests(t *testing.T) {
	const goTest = "package p\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n"
	const pyTest = "class TestA:\n    async def test_a(self):\n        pass\n"
	for name, c := range map[string]struct {
		file, before, after string
		want                bool
	}{
		"go emptied":             {"a_test.go", goTest, "package p\n", true},
		"go unreadable":          {"a_test.go", goTest, "package", true},
		"go helper left":         {"a_test.go", goTest, "package p\n\nfunc helper() {}\n", true},
		"go one test left":       {"a_test.go", goTest, "package p\n\nimport \"testing\"\n\nfunc BenchmarkA(b *testing.B) {}\n", false},
		"go had none":            {"a_test.go", "package p\n", "package q\n", false},
		"not a test file":        {"a.go", goTest, "package p\n", false},
		"python emptied":         {"t/test_a.py", pyTest, "import a\n", true},
		"python commented out":   {"a_test.py", pyTest, "# def test_a():\n\"\"\"\ndef test_a():\n\"\"\"\n'''\ndef test_b():\n'''\n", true},
		"python one test left":   {"test_a.py", pyTest, "def test_b():\n    pass\n", false},
		"python helper had none": {"test_a.py", "def a():\n    pass\n", "", false},
		"python not a test":      {"a.py", pyTest, "", false},
	} {
		if got := LosesItsTests(c.file, c.before, c.after); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
