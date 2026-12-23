package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/adapters/git"
)

// ruledRepo is a git repository on branch main, isolated from the configuration of the machine.
type ruledRepo struct {
	t   *testing.T
	dir string
}

func newRuledRepo(t *testing.T) ruledRepo {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, key := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_CONFIG_COUNT"} {
		t.Setenv(key, "")
		_ = os.Unsetenv(key)
	}
	r := ruledRepo{t: t, dir: t.TempDir()}
	r.git("init", "-q", "-b", "main")
	return r
}

func (r ruledRepo) git(args ...string) string {
	r.t.Helper()
	code, out := git.NewRunner().Run(r.dir, append([]string{"-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
	if code != 0 {
		r.t.Fatalf("git %v: exit %d", args, code)
	}
	return out
}

// commit writes the files and commits everything.
func (r ruledRepo) commit(files map[string]string) {
	r.t.Helper()
	for name, content := range files {
		file := filepath.Join(r.dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			r.t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			r.t.Fatal(err)
		}
	}
	r.git("add", "-A")
	r.git("commit", "-q", "--allow-empty", "-m", "c")
}

// branch commits base on main, then opens the branch under test.
func (r ruledRepo) branch(base map[string]string) {
	r.t.Helper()
	r.commit(base)
	r.git("checkout", "-q", "-b", "work")
}

// wantRules runs `qg rules` on dir and compares its exit code and standard output.
func wantRules(t *testing.T, dir string, code int, out string, args ...string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	got := run(append([]string{"rules", "--repo", dir}, args...), &stdout, &stderr, noEnv)
	if got != code || stdout.String() != out || stderr.Len() != 0 {
		t.Errorf("%q: exit %d, stdout %q, stderr %q, want %d, %q", args, got, stdout.String(), stderr.String(), code, out)
	}
}

func TestRunRulesExitCodes(t *testing.T) {
	r := newRuledRepo(t)
	r.commit(map[string]string{"mise.toml": "[tools]\ngo = \"1.2\"\n"})
	r.git("tag", "base")
	r.commit(map[string]string{"mise.toml": "# pinned\n[tools]\ngo = \"1.2\"\n"})
	wantRules(t, r.dir, 0, "PASS\n", "--base", "base")
	r.commit(map[string]string{"mise.toml": "[tools]\ngo = \"1.3\"\n"})
	r.git("tag", "raised")
	r.commit(map[string]string{"COVERAGE.md": "x\n"})

	const raised = "TOOL RAISED go 1.2 -> 1.3 in mise.toml\n"
	wantRules(t, r.dir, 0, raised+"PASS\n", "--base", "base", "--head", "raised")
	wantRules(t, r.dir, 1, "RULE FILE COVERAGE.md\n"+raised+"APPROVAL REQUIRED\n", "--base", "base")
	wantRules(t, r.dir, 2, `ERROR: a\n:\x3ax is not a commit git knows: git rev-parse --verify --quiet --end-of-options a\n:\x3ax^{commit} failed with exit 1`+"\nFAIL\n", "--base", "a\n::x")
	wantRules(t, r.dir, 2, "ERROR: unexpected argument \\\"raised\\\"\nFAIL\n", "--base", "base", "raised")
	wantRules(t, r.dir, 2, "ERROR: --base is required\nFAIL\n")
	wantRules(t, r.dir, 2, "ERROR: flag provided but not defined: -nope\nFAIL\n", "--nope")
}

func TestRulesUsesMergeBase(t *testing.T) {
	r := newRuledRepo(t)
	r.branch(map[string]string{"a.go": "package a\n"})
	r.commit(map[string]string{"COVERAGE.md": "x\n"})
	r.git("checkout", "-q", "main")
	r.commit(map[string]string{"stack.toml": "[project]\n", "mise.toml": "[env]\n"})
	r.git("checkout", "-q", "work")

	wantRules(t, r.dir, 1, "RULE FILE COVERAGE.md\nAPPROVAL REQUIRED\n", "--base", "main")
}

func TestRulesUnknownBase(t *testing.T) {
	r := newRuledRepo(t)
	r.commit(map[string]string{"a": "a\n"})
	r.git("checkout", "-q", "--orphan", "other")
	r.commit(map[string]string{"b": "b\n"})

	wantRules(t, r.dir, 2, "ERROR: origin/no-such-base is not a commit git knows: git rev-parse --verify --quiet --end-of-options "+
		"origin/no-such-base^{commit} failed with exit 1\nFAIL\n",
		"--base", "origin/no-such-base")
	ids := r.git("rev-parse", "main", "other")
	wantRules(t, r.dir, 2, "ERROR: main and HEAD have no common ancestor: git merge-base "+strings.Join(strings.Fields(ids), " ")+
		" failed with exit 1\nFAIL\n", "--base", "main")
}

// mise reads [env] in file order: a variable moved after the file that redefines it takes another value.
func TestRulesMiseOrder(t *testing.T) {
	const head, file, tasks = "[env]\n", "_.file = \".env\"\n", "CHECK_TASKS = \"test:go mutation:go\"\n"
	r := newRuledRepo(t)
	r.branch(map[string]string{"mise.toml": head + file + tasks})
	r.commit(map[string]string{"mise.toml": head + tasks + file})
	wantRules(t, r.dir, 1, "RULE FILE mise.toml\nAPPROVAL REQUIRED\n", "--base", "main")
}

// However [tools] is written, a raised version is shown, and a reorder is submitted.
func TestRulesMiseToolForms(t *testing.T) {
	for name, c := range map[string]struct{ before, after, reordered string }{
		"inline": {"tools = { go = \"1.2\", uv = \"1\" }\n", "tools = { go = \"1.3\", uv = \"1\" }\n",
			"tools = { uv = \"1\", go = \"1.3\" }\n"},
		"dotted": {"tools.go = \"1.2\"\ntools.uv = \"1\"\n", "tools.go = '1.3'\ntools.uv = \"1\"\n",
			"tools.uv = \"1\"\ntools.go = \"1.3\"\n"},
		"sub-table": {"[tools.go]\nversion = \"1.2\"\nos = [\"linux\"]\n", "# bumped\n[tools.go]\n\nversion = \"1.3\"\nos = [\"linux\"]\n",
			"[tools.go]\nos = [\"linux\"]\nversion = \"1.3\"\n"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRuledRepo(t)
			r.branch(map[string]string{"mise.toml": c.before})
			r.commit(map[string]string{"mise.toml": c.after})
			var stdout, stderr bytes.Buffer
			code := run([]string{"rules", "--repo", r.dir, "--base", "main"}, &stdout, &stderr, noEnv)
			if code != 0 || !strings.HasPrefix(stdout.String(), "TOOL RAISED go ") {
				t.Errorf("raised: exit %d, %q", code, stdout.String())
			}
			r.commit(map[string]string{"mise.toml": c.reordered})
			wantRules(t, r.dir, 1, "RULE FILE mise.toml\nAPPROVAL REQUIRED\n", "--base", "main")
		})
	}
}

func TestRulesExtraFromBase(t *testing.T) {
	r := newRuledRepo(t)
	r.branch(map[string]string{"stack.toml": "[rules]\nfiles = [\"Makefile\"]\n", "Makefile": "a:\n"})
	r.commit(map[string]string{"stack.toml": "[project]\n", "Makefile": "b:\n"})

	wantRules(t, r.dir, 1, "RULE FILE Makefile\nRULE FILE stack.toml\nAPPROVAL REQUIRED\n", "--base", "main")
}

// The paths are those of the repository even when --repo is a folder of it and git is told to make them relative.
func TestRulesFromSubfolder(t *testing.T) {
	r := newRuledRepo(t)
	r.branch(map[string]string{"stack.toml": "[rules]\nfiles = [\"Makefile\"]\n", "sub/a.go": "package a\n"})
	r.commit(map[string]string{"Makefile": "a:\n"})
	r.git("config", "diff.relative", "true")

	wantRules(t, filepath.Join(r.dir, "sub"), 1, "RULE FILE Makefile\nAPPROVAL REQUIRED\n", "--base", "main")
}

// A name read from the repository stays on its line and opens no workflow command.
func TestRulesEscapesFileNames(t *testing.T) {
	r := newRuledRepo(t)
	r.branch(map[string]string{"a": "a\n"})
	r.commit(map[string]string{".github/é\n::error::x": "a\n"})

	wantRules(t, r.dir, 1, `RULE FILE .github/é\n:\x3aerror:\x3ax`+"\nAPPROVAL REQUIRED\n", "--base", "main")
}

// A raised tool stays shown, not submitted, wherever mise reads its configuration.
func TestRulesMiseDirectories(t *testing.T) {
	r := newRuledRepo(t)
	r.branch(map[string]string{"mise/config.toml": "[tools]\ngo = \"1.2\"\n", ".miserc.toml": "env = [\"a\"]\n"})
	r.commit(map[string]string{"mise/config.toml": "[tools]\ngo = \"1.3\"\n"})
	wantRules(t, r.dir, 0, "TOOL RAISED go 1.2 -> 1.3 in mise/config.toml\nPASS\n", "--base", "main")

	r.commit(map[string]string{".miserc.toml": "env = [\"b\"]\n"})
	wantRules(t, r.dir, 1, "RULE FILE .miserc.toml\nTOOL RAISED go 1.2 -> 1.3 in mise/config.toml\nAPPROVAL REQUIRED\n", "--base", "main")
}

// An attribute that makes git call a file binary, or convert it, does not hide an added exemption.
func TestDiffIgnoresAttributes(t *testing.T) {
	r := newRuledRepo(t)
	r.branch(map[string]string{"a.go": "package a\n", ".gitattributes": "*.go -diff diff=hide\n"})
	r.git("config", "diff.hide.textconv", "true")
	r.git("config", "diff.external", "true")
	r.git("config", "color.diff", "always")
	r.git("config", "diff.interHunkContext", "9")
	r.commit(map[string]string{"a.go": "package a\n\n//nolint\n"})

	wantRules(t, r.dir, 1, "EXEMPTION a.go:3 //nolint\nAPPROVAL REQUIRED\n", "--base", "main")
}

// Line numbers are those of the head, and a line that looks like a header or a hunk is only content.
func TestExemptionLines(t *testing.T) {
	r := newRuledRepo(t)
	r.branch(map[string]string{"[a]*.py": "a\nb\nc\nd\n", "a.py": "x\n"})
	r.commit(map[string]string{"[a]*.py": "a  # noqa\nb\n@@ -1 +9 @@\n++ b/x.py\ndiff --git a b\nc\nd  # noqa\n"})

	wantRules(t, r.dir, 1, "EXEMPTION [a]*.py:1 # noqa\nEXEMPTION [a]*.py:7 # noqa\nAPPROVAL REQUIRED\n", "--base", "main")
}

const goTest = "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tt.Log(1)\n}\n"

const pyTest = "def test_a():\n    x = 1\n    assert x\n"

// accepted commits the files as an acceptance commit of the branch.
func (r ruledRepo) accepted(files map[string]string) {
	r.t.Helper()
	r.commit(files)
	r.git("commit", "-q", "--amend", "--allow-empty", "-m", "test(a): acceptance")
}

func TestAcceptanceAppendOnly(t *testing.T) {
	const added = "\nfunc TestB(t *testing.T) {}\n"
	cases := map[string]struct {
		file, before, after string
		changed             bool
	}{
		"go, new test": {"a_test.go", goTest, goTest + added, false},
		"go, new test and import": {"a_test.go", goTest,
			strings.Replace(goTest, "import \"testing\"", "import (\n\t\"strings\"\n\t\"testing\"\n)", 1) + added, false},
		"go, return inserted":     {"a_test.go", goTest, strings.Replace(goTest, "\tt.Log", "\treturn\n\tt.Log", 1), true},
		"go, import swapped":      {"a_test.go", goTest, strings.Replace(goTest, "\"testing\"", "testing \"x/testing\"", 1), true},
		"go, doc comment added":   {"a_test.go", goTest, strings.Replace(goTest, "func TestA", "//go:noinline\nfunc TestA", 1), true},
		"go, commented out":       {"a_test.go", goTest, strings.Replace(goTest, "func TestA", "/*\nfunc TestA", 1) + "*/\n", true},
		"go, unreadable":          {"a_test.go", goTest, goTest + "func {\n", true},
		"python, new test":        {"test_a.py", pyTest, pyTest + "\n\ndef test_b():\n    pass\n", false},
		"python, new import":      {"test_a.py", pyTest, "import os\n" + pyTest, false},
		"python, return":          {"test_a.py", pyTest, strings.Replace(pyTest, "    assert", "    return\n    assert", 1), true},
		"python, dedented":        {"test_a.py", pyTest, strings.Replace(pyTest, "    assert", "def test_b():\n    pass\n    assert", 1), true},
		"python, comment inside":  {"test_a.py", pyTest, strings.Replace(pyTest, "    assert", "# c\n    assert", 1), true},
		"python, decorator":       {"test_a.py", pyTest, "@pytest.mark.skip\n" + pyTest, true},
		"python, long decorator":  {"test_a.py", pyTest, "@pytest.mark.skip(\n    reason=\"x\",\n)\n\n# why\n" + pyTest, true},
		"python, line removed":    {"test_a.py", pyTest, "def test_a():\n    x = 1\n", true},
		"python, triple quotes":   {"test_a.py", pyTest, "x = \"\"\"\n" + pyTest + "\"\"\"\n", true},
		"python, redefinition":    {"test_a.py", pyTest, pyTest + "\ndef test_a():\n    pass\n", true},
		"python, pytestmark":      {"test_a.py", pyTest, pyTest + "pytestmark = pytest.mark.skip\n", true},
		"python, star import":     {"test_a.py", pyTest, "from x import *\n" + pyTest, true},
		"python, shadowed import": {"test_a.py", "import os\n" + pyTest, "import os\nfrom x import os\n" + pyTest, true},
		"go, new init":            {"a_test.go", goTest, goTest + "\nfunc init() {}\n", true},
		"go, new TestMain":        {"a_test.go", goTest, goTest + "\nfunc TestMain(m *testing.M) {}\n", true},
		"go, new var":             {"a_test.go", goTest, goTest + "\nvar x = 1\n", true},
		"go, new helper":          {"a_test.go", goTest, goTest + "\ntype s int\n\nconst c = 1\n\nfunc (s) m() {}\n\nfunc h() {}\n", false},
		"data, line added":        {"tests/a.txt", "a\n", "a\nb\n", false},
		"data, line changed":      {"tests/a.txt", "a\n", "b\n", true},
		"data, first line gone":   {"tests/a.txt", "a\nb\n", "b\n", true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRuledRepo(t)
			r.branch(map[string]string{"a": "a\n"})
			r.accepted(map[string]string{c.file: c.before, "TESTS.md": "x\n"})
			r.commit(map[string]string{c.file: c.after, "TESTS.md": "y\n"})

			want, code := "PASS\n", 0
			if c.changed {
				want, code = "ACCEPTED TEST CHANGED "+c.file+"\nAPPROVAL REQUIRED\n", 1
			}
			wantRules(t, r.dir, code, want, "--base", "main")
		})
	}
}

// registryOf names the files as the proofs of one criterion.
func registryOf(files ...string) string {
	return "**ABC-001 a**\n- Implemented by: `" + strings.Join(files, "`, `") + "`\n"
}

func TestAcceptanceTouchedByAnySubject(t *testing.T) {
	r := newRuledRepo(t)
	r.branch(map[string]string{"TESTS.md": registryOf("acceptance/a.go", "acceptance/b.go"),
		"acceptance/a.go": goTest, "acceptance/b.go": goTest})
	r.accepted(map[string]string{"acceptance/a.go": strings.Replace(goTest, "Log(1)", "Log(2)", 1), "new_test.go": goTest})
	r.accepted(map[string]string{"new_test.go": strings.Replace(goTest, "Log(1)", "Log(3)", 1),
		"TESTS.md": registryOf("other")})

	// The registry of the range no longer names a.go nor b.go.
	wantRules(t, r.dir, 1, "ACCEPTED TEST CHANGED acceptance/a.go\nACCEPTED TEST CHANGED acceptance/b.go\n"+
		"ACCEPTED TEST CHANGED new_test.go\nAPPROVAL REQUIRED\n", "--base", "main")
}

// What a merge commit does to an accepted test is seen, and so is the reason it declares.
func TestAcceptanceTouchedInMergeCommit(t *testing.T) {
	r := newRuledRepo(t)
	r.branch(map[string]string{"a": "a\n"})
	r.accepted(map[string]string{"a_test.go": goTest})
	r.git("checkout", "-q", "-b", "side")
	r.commit(map[string]string{"b": "b\n"})
	r.git("checkout", "-q", "work")
	r.git("merge", "-q", "--no-ff", "--no-commit", "side")
	r.commit(map[string]string{"a_test.go": strings.Replace(goTest, "Log(1)", "Log(2)", 1)})
	r.git("commit", "-q", "--amend", "-m", "Merge side\n\nSans-critere: é ::error")
	merge := r.git("rev-parse", "HEAD")[:7]

	wantRules(t, r.dir, 1, "ACCEPTED TEST CHANGED a_test.go\nNO CRITERION ACCEPTED "+merge+` é :\x3aerror`+
		"\nAPPROVAL REQUIRED\n", "--base", "main")
}

func TestDeletedTest(t *testing.T) {
	r := newRuledRepo(t)
	r.branch(map[string]string{"TESTS.md": registryOf("checks/a.sh", "a_test.go"), "checks/a.sh": "a\n",
		"a_test.go": goTest, "tests/old.txt": "o\n", "other.sh": "o\n"})
	r.accepted(map[string]string{"helper.sh": "h\n", "brought_test.go": goTest})
	r.git("mv", "tests/old.txt", "tests/new.txt")
	r.git("rm", "-q", "checks/a.sh", "a_test.go", "other.sh", "helper.sh", "brought_test.go")
	r.commit(nil)

	wantRules(t, r.dir, 1, "TEST DELETED a_test.go\nTEST DELETED checks/a.sh\nTEST DELETED tests/old.txt\n"+
		"ACCEPTED TEST CHANGED brought_test.go\nACCEPTED TEST CHANGED helper.sh\nAPPROVAL REQUIRED\n", "--base", "main")
}

// A TESTS.md of the base that git cannot read concludes nothing.
func TestRulesUnreadableRegistry(t *testing.T) {
	r := newRuledRepo(t)
	r.branch(map[string]string{"TESTS.md": "x\n"})
	blob := strings.TrimSpace(r.git("rev-parse", "HEAD:TESTS.md"))
	if err := os.Remove(filepath.Join(r.dir, ".git", "objects", blob[:2], blob[2:])); err != nil {
		t.Fatal(err)
	}
	wantRules(t, r.dir, 2, "ERROR: git cat-file blob "+strings.TrimSpace(r.git("rev-parse", "HEAD"))+
		":TESTS.md failed with exit 128\nFAIL\n", "--base", "main")
}

// Emptying a helper of a registered test empties the test: it is judged as the test is.
func TestAcceptanceHelpers(t *testing.T) {
	const helper = "package a\n\nfunc check() {\n\tpanic(1)\n}\n"
	r := newRuledRepo(t)
	r.branch(map[string]string{"TESTS.md": registryOf("x/acceptance/a_test.go"), "x/acceptance/a_test.go": goTest,
		"x/acceptance/helper.go": helper, "x/acceptance/gone.go": helper, "x/acceptance/testdata/in/want": "a\n",
		"x/conftest.py": "a = 1\n", "x/acceptance/sub/h.go": helper, "x/other_test.go": goTest})
	r.git("rm", "-q", "x/acceptance/gone.go")
	r.commit(map[string]string{"x/acceptance/helper.go": "package a\n\nfunc check() {}\n", "x/acceptance/testdata/in/want": "b\n",
		"x/conftest.py": "a = 2\n", "x/acceptance/sub/h.go": "package a\n", "x/other_test.go": "package a\n",
		"x/acceptance/new.go": "package a\n"})

	wantRules(t, r.dir, 1, "TEST DELETED x/acceptance/gone.go\nACCEPTED TEST CHANGED x/acceptance/helper.go\n"+
		"ACCEPTED TEST CHANGED x/acceptance/testdata/in/want\nACCEPTED TEST CHANGED x/conftest.py\nTEST DELETED x/other_test.go\nAPPROVAL REQUIRED\n",
		"--base", "main")
}

// Comments the tools honour are exemptions, however they are written.
func TestExemptionSpellings(t *testing.T) {
	r := newRuledRepo(t)
	r.branch(map[string]string{"a.go": "package a\n", "a.py": "x = 1\n"})
	r.commit(map[string]string{"a.go": "// Code generated by hand. DO NOT EDIT.\n\npackage a\n\n//gocyclo:ignore\n//gocognit:ignore\n",
		"a.py": "# mypy: ignore_errors\n# mypy: disable-error-code=\"assignment\"\n# ruff: disable[F401]\n" +
			"# pyright: basic, reportGeneralTypeIssues=false\nx = 1\n"})

	wantRules(t, r.dir, 1, "EXEMPTION a.go:1 // Code generated … DO NOT EDIT.\nEXEMPTION a.go:5 //gocyclo:ignore\n"+
		"EXEMPTION a.go:6 //gocognit:ignore\nEXEMPTION a.py:1 # mypy:\nEXEMPTION a.py:2 # mypy:\n"+
		"EXEMPTION a.py:3 # ruff: disable\nEXEMPTION a.py:4 # pyright:\nAPPROVAL REQUIRED\n", "--base", "main")
}

// Python folds identifiers (NFKC): a name that looks different can replace an accepted test.
func TestPythonUnicodeNames(t *testing.T) {
	const accented = "def test_prix_é():\n    assert 1\n"
	for name, c := range map[string]struct {
		added string
		code  int
		out   string
	}{
		"fullwidth":   {"\n\ndef test_ａ():\n    pass\n", 1, "ACCEPTED TEST CHANGED tests/test_a.py\nAPPROVAL REQUIRED\n"},
		"continued":   {"\n\ndef test_a\\\n    ():\n    pass\n", 1, "ACCEPTED TEST CHANGED tests/test_a.py\nAPPROVAL REQUIRED\n"},
		"other vowel": {"\n\ndef test_prix_è():\n    pass\n", 0, "PASS\n"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRuledRepo(t)
			before := "def test_a():\n    assert 0\n\n\n" + accented
			r.branch(map[string]string{"TESTS.md": registryOf("tests/test_a.py"), "tests/test_a.py": before})
			r.commit(map[string]string{"tests/test_a.py": before + c.added})

			wantRules(t, r.dir, c.code, c.out, "--base", "main")
		})
	}
}

// No excuse: an accepted change taken back to the text of the base, or one main made and a merge brought, asks.
func TestAcceptedComparedPlainly(t *testing.T) {
	for name, c := range map[string]struct{ file, before, old, new string }{
		"go":     {"acceptance/a_test.go", goTest, "Log(1)", `Fatal("new behaviour")`},
		"python": {"tests/test_a.py", "def test_a():\n    assert True\n", "True", "new_behaviour()"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRuledRepo(t)
			r.branch(map[string]string{"TESTS.md": registryOf(c.file), c.file: c.before})
			r.accepted(map[string]string{c.file: strings.Replace(c.before, c.old, c.new, 1)})
			r.commit(map[string]string{c.file: c.before})

			wantRules(t, r.dir, 1, "ACCEPTED TEST CHANGED "+c.file+"\nAPPROVAL REQUIRED\n", "--base", "main")

			r.git("checkout", "-q", "main")
			r.commit(map[string]string{c.file: strings.Replace(c.before, c.old, "other", 1)})
			r.git("checkout", "-q", "work")
			r.git("merge", "-q", "-X", "theirs", "-m", "merge", "main")
			wantRules(t, r.dir, 1, "ACCEPTED TEST CHANGED "+c.file+"\nAPPROVAL REQUIRED\n", "--base", "main")
		})
	}
}

// What a proof uses beside it is guarded, however it is named; the rest of the tests stay free.
func TestHelpersUsedByAProof(t *testing.T) {
	const fstring = "def expected():\n    return 3\n"
	const goProof = "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\t_ = ExampleWant() + TestOther\n}\n"
	for name, c := range map[string]struct {
		proof, proofText, file, before, after string
		changed                               bool
	}{
		"f-string around a redefinition": {"tests/test_a.py", "from test_help import expected\n", "tests/test_help.py", fstring,
			fstring + "\n\ndef test_z():\n    x = f\"{ \"(\" }\"\ndef expected():\n    return 4\ndef test_y():\n    y = f\"{ \")\" }\"\n", true},
		"inherited test class": {"tests/test_a.py", "from test_base import TestContract\n", "tests/test_base.py",
			"class TestContract:\n    def test_v(self):\n        assert 0\n", "class TestContract:\n    def test_v(self):\n        pass\n", true},
		"test named helper": {"tests/test_a.py", "from test_base import test_value\n", "tests/test_base.py",
			"def test_value():\n    return 3\n", "def test_value():\n    return 4\n", true},
		"named by a conftest above": {"tests/sub/test_a.py", "\n", "tests/sub/test_base.py", "A = 1\n", "A = 2\n", true},
		"go example as a helper": {"acc/a_test.go", goProof, "acc/h_test.go",
			"package a\n\nfunc ExampleWant() int { return 3 }\n", "package a\n\nfunc ExampleWant() int { return 4 }\n", true},
		"go example without a result, called": {"acc/a_test.go", goProof, "acc/h_test.go",
			"package a\n\nfunc ExampleWant() { println(3) }\n", "package a\n\nfunc ExampleWant() {}\n", true},
		"go example called in its own file": {"acc/a_test.go", goProof, "acc/h_test.go",
			"package a\n\nfunc Check() int { return ExampleX() }\n\nfunc ExampleX() int { return 3 }\n",
			"package a\n\nfunc Check() int { return ExampleX() }\n\nfunc ExampleX() int { return 4 }\n", true},
		"go test shape called in its own file": {"acc/a_test.go", goProof, "acc/h_test.go",
			"package a\n\nfunc check() { ExampleY() }\n\nfunc ExampleY() { println(3) }\n",
			"package a\n\nfunc check() { ExampleY() }\n\nfunc ExampleY() {}\n", true},
		"go documented tests": {"acc/a_test.go", goProof, "acc/u_test.go",
			"package a\n\nimport \"testing\"\n\n// TestU checks u.\nfunc TestU(t *testing.T) { t.Log(1) }\n\n// ExampleU shows ExampleU.\nfunc ExampleU() { println(1) }\n",
			"package a\n\nimport \"testing\"\n\n// TestU checks u.\nfunc TestU(t *testing.T) { t.Log(2) }\n\n// ExampleU shows ExampleU.\nfunc ExampleU() { println(2) }\n", false},
		"testdata named like a test": {"tests/test_a.py", "\n", "tests/testdata/test_sample.py",
			"def test_s():\n    assert 1\n", "def test_s():\n    assert 2\n", true},
		"unrelated python unit test": {"tests/test_a.py", "def test_a():\n    assert 1\n", "tests/test_u.py",
			"CASES = 1\n\n\ndef test_u():\n    assert 1\n", "CASES = 2\n\n\ndef test_u():\n    assert 2\n", false},
		"unrelated go unit test": {"acc/a_test.go", goProof, "acc/u_test.go",
			"package a\n\nimport \"testing\"\n\nfunc helper() {}\n\nfunc TestU(t *testing.T) {\n\tt.Log(1)\n}\n",
			"package a\n\nimport \"testing\"\n\nfunc helper() {}\n\nfunc TestU(t *testing.T) {\n\tt.Log(2)\n}\n", false},
		"go helper beside unit tests": {"acc/a_test.go", goProof, "acc/u_test.go",
			"package a\n\nfunc helper() { println(1) }\n", "package a\n\nfunc helper() {}\n", true},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRuledRepo(t)
			r.branch(map[string]string{"TESTS.md": registryOf(c.proof), c.proof: c.proofText, c.file: c.before,
				"tests/conftest.py": "import test_base_of_sub\n", "tests/sub/x": "x\n"})
			r.commit(map[string]string{c.file: c.after})

			want, code := "PASS\n", 0
			if c.changed {
				want, code = "ACCEPTED TEST CHANGED "+c.file+"\nAPPROVAL REQUIRED\n", 1
			}
			wantRules(t, r.dir, code, want, "--base", "main")
		})
	}
}

// The proof that no longer names the helper at the head still did at the base.
func TestHelperUsedAtTheBase(t *testing.T) {
	r := newRuledRepo(t)
	r.branch(map[string]string{"TESTS.md": registryOf("tests/check.sh"), "tests/check.sh": "a\n",
		"tests/use.py": "import test_base\n", "tests/test_base.py": "A = 1\n"})
	r.commit(map[string]string{"tests/use.py": "\n", "tests/test_base.py": "A = 2\n"})

	wantRules(t, r.dir, 1, "ACCEPTED TEST CHANGED tests/test_base.py\nACCEPTED TEST CHANGED tests/use.py\nAPPROVAL REQUIRED\n",
		"--base", "main")
}

// A file that lacks its final newline is only added to when a test is appended.
func TestAcceptedWithoutFinalNewline(t *testing.T) {
	for file, c := range map[string][2]string{
		"tests/test_a.py": {"def test_a():\n    assert 1", "\n\n\ndef test_b():\n    assert 1\n"},
		"tests/a.txt":     {"a", "\nb\n"},
	} {
		r := newRuledRepo(t)
		r.branch(map[string]string{"TESTS.md": registryOf(file), file: c[0]})
		r.commit(map[string]string{file: c[0] + c[1]})

		wantRules(t, r.dir, 0, "PASS\n", "--base", "main")
	}
}
