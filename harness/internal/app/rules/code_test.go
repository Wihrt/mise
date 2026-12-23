package rules

import (
	"slices"
	"strings"
	"testing"
)

const (
	logCommand  = "log -z --reverse --no-show-signature --format=%H%x00%s%x00%B B..H"
	diffOptions = "diff --text --no-ext-diff --no-textconv --no-color --no-renames --no-relative --inter-hunk-context=0 -U0 "
)

func filesOf(sha string) string {
	return "log -1 -z --root --no-show-signature --diff-merges=first-parent --no-renames --no-relative " +
		"--ignore-submodules=none --name-only --format= " + sha
}

// entries is a list of git whose entries each end with a NUL.
func entries(list ...string) string {
	var out strings.Builder
	for _, entry := range list {
		out.WriteString(entry + "\x00")
	}
	return out.String()
}

func (f *fakeGit) answer(command, out string) *fakeGit {
	f.answers[command] = out
	return f
}

func (f *fakeGit) diffOf(from, file, out string) *fakeGit {
	return f.answer(diffOptions+from+" H -- :(top,literal)"+file, out)
}

func (f *fakeGit) tree(sha string, files ...string) *fakeGit {
	return f.answer("ls-tree -r -z --full-tree --name-only "+sha, entries(files...))
}

func (f *fakeGit) registry(content string) *fakeGit {
	f.answers["ls-tree --full-tree --name-only B TESTS.md"] = "TESTS.md\n"
	return f.blob("B:TESTS.md", content)
}

const (
	added   = "@@ -0,0 +4,2 @@\n+x = 1\n+y = 2  # noqa\n"
	changed = "@@ -1 +1 @@\n-a\n+b\n"
)

// commits is a range whose acceptance commits, c1 and c2, touch the files; a third commit declares no criterion.
func commits() *fakeGit {
	return comparisonOf().
		answer(logCommand, entries(
			"c1c1c1c1c1", "test(a): acceptance", "test(a): acceptance\n",
			"ffffffffff", "fix: a", "fix: a\n\nSans-critere: a typo\n",
			"c2c2c2c2c2", "test(b): acceptance", "test(b): acceptance\n")).
		tree("H", "kept", "new.py", "rewritten", "mode", "TESTS.md").
		tree("B").
		answer(filesOf("c1c1c1c1c1"), entries("TESTS.md", "gone", "deleted-there", "kept", "new.py")).
		tree("c1c1c1c1c1", "TESTS.md", "gone", "kept", "new.py").
		diffOf("c1c1c1c1c1", "kept", "").
		diffOf("c1c1c1c1c1", "new.py", added).blob("c1c1c1c1c1:new.py", "a\n").blob("H:new.py", "a\n\n\ndef test_b():  # noqa\n    pass\n").
		answer(filesOf("c2c2c2c2c2"), entries("gone", "rewritten", "mode")).
		tree("c2c2c2c2c2", "gone", "rewritten", "mode").
		diffOf("c2c2c2c2c2", "rewritten", changed).blob("c2c2c2c2c2:rewritten", "a").blob("H:rewritten", "b").
		diffOf("c2c2c2c2c2", "mode", "old mode 100644\nnew mode 100755\n")
}

func TestChangesHistory(t *testing.T) {
	want := []string{"ACCEPTED TEST CHANGED gone", "ACCEPTED TEST CHANGED rewritten", "NO CRITERION ACCEPTED fffffff a typo"}
	if got, err := changes(commits()); err != nil || !slices.Equal(got, want) {
		t.Errorf("got %q, err %v", got, err)
	}
}

// tests is a range that deletes, modifies and adds tests and code.
func tests() *fakeGit {
	return comparisonOf("D tests/a", "D proof", "D code", "M kept.py", "M other", "A new.py").
		registry("**ABC-001 a**\n- Implemented by: `proof`, `kept.py`, `new.py`\n").
		diffOf("B", "kept.py", added).blob("B:kept.py", "a\n").blob("H:kept.py", "a\n\n\ndef test_b():  # noqa\n    pass\n").
		diffOf("B", "new.py", added)
}

func TestChangesTests(t *testing.T) {
	want := []string{"TEST DELETED tests/a", "TEST DELETED proof", "EXEMPTION kept.py:5 # noqa", "EXEMPTION new.py:5 # noqa"}
	if got, err := changes(tests()); err != nil || !slices.Equal(got, want) {
		t.Errorf("got %q, err %v", got, err)
	}
	git := tests().diffOf("B", "kept.py", changed).blob("H:kept.py", "b\n")
	want = []string{"TEST DELETED tests/a", "TEST DELETED proof", "ACCEPTED TEST CHANGED kept.py", "EXEMPTION new.py:5 # noqa"}
	if got, err := changes(git); err != nil || !slices.Equal(got, want) {
		t.Errorf("rewritten: got %q, err %v", got, err)
	}
}

// Every git command about exemptions, tests and commits, when it fails, is an error and never an empty list.
func TestChangesCodeGitFailureIsAnError(t *testing.T) {
	for name, full := range map[string]func() *fakeGit{"history": commits, "tests": tests} {
		whole := full()
		if _, err := changes(whole); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for n := 1; n <= len(whole.ran); n++ {
			git := full()
			git.n = n
			found, err := New(git).Changes("repo", "main", "work")
			if err == nil || !strings.Contains(err.Error(), "git "+git.failed+" failed with exit 128") || found != nil {
				t.Errorf("%s: %q: changes %q, err %v", name, git.failed, found, err)
			}
		}
	}
}

// Lines only inserted, or only removed, can rewrite a test.
func TestChangesInsertedOrRemovedOnly(t *testing.T) {
	for name, diff := range map[string]string{"inserted": "@@ -0,0 +1 @@\n+    return\n", "removed": "@@ -1 +0,0 @@\n-a\n"} {
		git := comparisonOf("M test_a.py").registry("**ABC-001 a**\n- Implemented by: `test_a.py`\n").
			diffOf("B", "test_a.py", diff).blob("B:test_a.py", "").blob("H:test_a.py", "    return\n")
		want := []string{"ACCEPTED TEST CHANGED test_a.py"}
		if got, err := changes(git); err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: got %q, err %v", name, got, err)
		}
	}
}

// A helper of a registered test is judged from the merge base, as the test is; a new one is not a change.
func TestChangesHelpers(t *testing.T) {
	git := comparisonOf("M tests/conftest.py", "D tests/gone", "A tests/new.txt", "D code").registry("**ABC-001 a**\n- Implemented by: `tests/a`\n").
		diffOf("B", "tests/conftest.py", changed).blob("B:tests/conftest.py", "a").blob("H:tests/conftest.py", "b")
	want := []string{"ACCEPTED TEST CHANGED tests/conftest.py", "TEST DELETED tests/gone"}
	if got, err := changes(git); err != nil || !slices.Equal(got, want) {
		t.Errorf("got %q, err %v", got, err)
	}
}

// What main changed to a test an acceptance commit brought, and a merge took back, is not the branch's change.
func TestChangesMainBroughtBack(t *testing.T) {
	const then, merged = "def test_a():\n    assert 1\n", "def test_a():\n    assert 2\n"
	full := func() *fakeGit {
		return comparisonOf().answer(logCommand, entries("c1c1c1c1c1", "test(a): acceptance", "")).
			tree("H", "test_a.py").tree("B", "test_a.py").answer(filesOf("c1c1c1c1c1"), entries("test_a.py")).
			tree("c1c1c1c1c1", "test_a.py").diffOf("c1c1c1c1c1", "test_a.py", changed).
			blob("c1c1c1c1c1:test_a.py", then).blob("H:test_a.py", merged).blob("B:test_a.py", merged)
	}
	whole := full()
	if got, err := changes(whole); err != nil || got != nil {
		t.Fatalf("got %q, err %v", got, err)
	}
	for n := 1; n <= len(whole.ran); n++ {
		git := full()
		git.n = n
		if found, err := New(git).Changes("repo", "main", "work"); err == nil || found != nil {
			t.Errorf("%q: changes %q, err %v", git.failed, found, err)
		}
	}
	want := []string{"ACCEPTED TEST CHANGED test_a.py"}
	for name, git := range map[string]*fakeGit{"not at the merge base": full().tree("B"), "the branch's own": full().blob("B:test_a.py", then)} {
		if got, err := changes(git); err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: got %q, err %v", name, got, err)
		}
	}
}

// Beside a proof, a unit test is free and a helper is not.
func TestChangesUnitTestBesideProof(t *testing.T) {
	const before = "def check():\n    pass\n\n\ndef test_u():\n    assert 1\n"
	for after, want := range map[string][]string{
		strings.Replace(before, "assert 1", "assert 2", 1):  nil,
		strings.Replace(before, "    pass", "    raise", 1): {"ACCEPTED TEST CHANGED test_u.py"},
	} {
		git := comparisonOf("M test_u.py").registry("**ABC-001 a**\n- Implemented by: `proof`\n").
			diffOf("B", "test_u.py", changed).blob("B:test_u.py", before).blob("H:test_u.py", after)
		if got, err := changes(git); err != nil || !slices.Equal(got, want) {
			t.Errorf("%q: got %q, err %v", after, got, err)
		}
	}
}
