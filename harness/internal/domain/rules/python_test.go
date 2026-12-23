package rules

import (
	"strings"
	"testing"
)

func TestOnlyAddsTestsPython(t *testing.T) {
	const before = "\"\"\"Doc.\"\"\"\nimport os\nfrom a import (b as c,\nd)\nLIMIT: int = 1\nx, y = 1, 2\n\n\n" +
		"class TestOld:\n    def helper(self):\n        pass\n\n\ndef test_a():\n    want = '''\none\n'''\n    assert os.f(want)\n"
	const insertAt = "import os\n"
	insert := func(line string) string { return strings.Replace(before, insertAt, insertAt+line, 1) }
	kept := map[string]string{
		"same":                     before,
		"new test":                 before + "\n\ndef test_b():\n    pass\n",
		"new async test and class": before + "@mark\nasync def test_b(): ...\n\n\n# c\nclass TestNew:\n    x = 1\n",
		"long signature":           before + "def test_b(\n    a,\n) -> None:  # c\n    pass\n",
		"import inserted":          insert("\nimport sys  # c\nfrom . import e\nfrom f.g import (h, i)\n"),
		"imports at the end":       before + "import sys\nfrom f import (\n    h,\n)\n",
		"windows line":             before + "def test_b():\r\n    pass\r\n",
		"blank lines at the end":   before + "\n\n",
		"local name taken":         before + "def test_b():\n    import os\n    c = 1\n",
	}
	changed := map[string]string{
		"line removed":            strings.Replace(before, "import os\n", "", 1),
		"line inserted in a test": strings.Replace(before, "    assert", "    return\n    assert", 1),
		"test continued":          before + "    return\n",
		"test continued after":    before + "# c\n\n    return\n",
		"helper":                  before + "def helper():\n    pass\n",
		"class":                   before + "class Other:\n    pass\n",
		"assignment":              before + "pytestmark = pytest.mark.skip\n",
		"mark inserted":           insert("pytestmark = pytest.mark.skip\n"),
		"comment inserted":        insert("# coding: utf-7\n"),
		"triple quotes around":    strings.Replace(before, "class TestOld:", "x = \"\"\"\nclass TestOld:", 1) + "\"\"\"\n",
		"blank in a string":       strings.Replace(before, "one\n", "\none\n", 1),
		"import in a string":      strings.Replace(before, "one\n", "import z\none\n", 1),
		"star inserted":           insert("from z import *\n"),
		"star at the end":         before + "from z import *\n",
		"star continued":          before + "from z import \\\n    *\n",
		"two statements":          before + "import z; pytestmark = 1\n",
		"inserted, two":           insert("import z; pytestmark = 1\n"),
		"inserted, open":          insert("from z import (\n"),
		"bracket then statement":  before + "def test_b(\n): pass\n",
		"form feed":               before + "def test_b():\n    pass\n\fpytestmark = 1\n",
		"carriage return":         before + "# c\rpytestmark = 1\n",
		"test redefined":          before + "def test_a():\n    pass\n",
		"class redefined":         before + "class TestOld:\n    pass\n",
		"method name taken":       insert("import helper\n"),
		"import shadowed":         insert("from z import os\n"),
		"alias shadowed":          before + "from z import q as c\n",
		"continued name shadowed": before + "from z import (\n    d,  # c\n)\n",
		"dotted shadowed":         before + "import os.path\n",
		"constant shadowed":       insert("from z import LIMIT\n"),
		"tuple shadowed":          insert("from z import y\n"),
	}
	for name, after := range kept {
		if !OnlyAddsTests("test_a.py", before, after, Diff{}) {
			t.Errorf("%s: changed", name)
		}
	}
	for name, after := range changed {
		if OnlyAddsTests("test_a.pyi", before, after, Diff{}) {
			t.Errorf("%s: kept", name)
		}
	}
	if OnlyAddsTests("test_a.py", "a = '\ufffd'\n", "a = '\ufffd'\n", Diff{Removed: true}) {
		t.Error("a change that only the diff sees")
	}
	if !OnlyAddsTests("test_a.py", "a = '''x'''\nb = 1\n", "a = '''x'''\nimport z\nb = 1\n", Diff{}) {
		t.Error("inserted after a closed string")
	}
	if !OnlyAddsTests("test_a.py", "\n", "def test_b():\n    pass\n", Diff{}) {
		t.Error("empty before")
	}
	if OnlyAddsTests("test_a.py", "x = \\\n    y\n", "x = \\\nimport z\n    y\n", Diff{}) {
		t.Error("inserted in a continued line")
	}
}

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
