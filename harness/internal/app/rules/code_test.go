package rules

import (
	"slices"
	"strings"
	"testing"
)

const (
	logCommand  = "log -z --reverse --no-show-signature --format=%H%x00%s%x00%B B..H"
	diffOptions = "diff --text --no-ext-diff --no-textconv --no-color --ignore-submodules=none --src-prefix=a/ --dst-prefix=b/ --no-renames --no-relative --inter-hunk-context=0 -U0 "
)

func filesOf(sha string) string {
	return "log --no-show-signature --no-ext-diff --no-textconv --no-color --ignore-submodules=none -1 -z --root --diff-merges=first-parent --no-renames --no-relative " +
		"--name-only --format= " + sha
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

// A file of tests the head empties is a deleted test; the registry of the head keeps the proofs of the base.
func TestChangesEmptiedAndUnregistered(t *testing.T) {
	const entry = "**ABC-001 a**\n- Implemented by: `a_test.go`, `proof`, `b_test.go`\n"
	git := comparisonOf("M TESTS.md", "M a_test.go").registry(entry).
		diffOf("B", "a_test.go", changed).blob("H:TESTS.md", "**ABC-001 a**\n- Implemented by: `a_test.go`\n").
		blob("B:a_test.go", "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n").blob("H:a_test.go", "package a\n")
	want := []string{"TEST DELETED a_test.go", "ACCEPTED TEST CHANGED proof", "ACCEPTED TEST CHANGED b_test.go"}
	if got, err := changes(git); err != nil || !slices.Equal(got, want) {
		t.Errorf("got %q, err %v", got, err)
	}
	// A registry deleted names nothing any more.
	gone := comparisonOf("D TESTS.md", "M kept").registry(entry).diffOf("B", "kept", changed).tree("B").tree("H")
	want = []string{"ACCEPTED TEST CHANGED a_test.go", "ACCEPTED TEST CHANGED proof", "ACCEPTED TEST CHANGED b_test.go"}
	if got, err := changes(gone); err != nil || !slices.Equal(got, want) {
		t.Errorf("got %q, err %v", got, err)
	}
	// What the range does not touch is not judged again.
	quiet := comparisonOf("M other_test.go").registry(entry).diffOf("B", "other_test.go", changed).tree("B").tree("H").
		blob("B:other_test.go", "package a\n").blob("H:other_test.go", "package a\n")
	if got, err := changes(quiet); err != nil || len(got) != 0 {
		t.Errorf("got %q, err %v", got, err)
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

// Beside a proof, a test module nobody there names is free; a named one is not.
func TestChangesUnitTestBesideProof(t *testing.T) {
	full := func(proof string) *fakeGit {
		return comparisonOf("M t/test_u.py").registry("**ABC-001 a**\n- Implemented by: `t/proof.py`\n").
			diffOf("B", "t/test_u.py", changed).blob("B:t/test_u.py", "a = 1\n").blob("H:t/test_u.py", "a = 2\n").
			tree("B", "t/proof.py", "t/test_u.py", "x/y.py").tree("H", "t/proof.py", "t/test_u.py").
			blob("B:t/proof.py", "pass\n").blob("H:t/proof.py", proof)
	}
	if got, err := changes(full("pass\n")); err != nil || got != nil {
		t.Errorf("free: got %q, err %v", got, err)
	}
	whole := full("import test_u\n")
	want := []string{"ACCEPTED TEST CHANGED t/test_u.py"}
	if got, err := changes(whole); err != nil || !slices.Equal(got, want) {
		t.Fatalf("named: got %q, err %v", got, err)
	}
	for n := 1; n <= len(whole.ran); n++ {
		git := full("import test_u\n")
		git.n = n
		if found, err := New(git).Changes("repo", "main", "work"); err == nil || found != nil {
			t.Errorf("%q: changes %q, err %v", git.failed, found, err)
		}
	}
}

const rawCommand = "diff --text --no-ext-diff --no-textconv --no-color --ignore-submodules=none --src-prefix=a/ --dst-prefix=b/ --no-renames --no-relative --raw -z B H"

func TestAddedGivesTheVersionsAndTheLinesOfTheKeptFiles(t *testing.T) {
	git := comparisonOf().
		answer(rawCommand, entries(":100644 100644 1 2 M", "a.py", ":000000 120000 0 3 A", "l.go", ":100644 100644 4 5 M", "b.md")).
		diffOf("B", "a.py", "@@ -0,0 +1,2 @@\n+a\n+b\n@@ -9 +12 @@\n-z\n+c\n").
		diffOf("B", "l.go", "@@ -0,0 +1 @@\n+x\n").
		blob("B:a.py", "old").blob("H:a.py", "new").blob("H:l.go", "x")
	got, err := New(git).Added("repo", "main", "work", func(file string) bool { return file != "b.md" })
	if err != nil || len(got) != 2 {
		t.Fatalf("%v, %v", got, err)
	}
	if one := got[0]; one.Path != "a.py" || one.Before != "old" || one.After != "new" || one.Link || !slices.Equal(one.Lines, []string{"a", "b", "c"}) {
		t.Errorf("%+v", one)
	}
	if one := got[1]; one.Path != "l.go" || one.Before != "" || one.After != "x" || !one.Link {
		t.Errorf("%+v", one)
	}
}

func TestAddedFailsWhenAVersionCannotBeRead(t *testing.T) {
	git := comparisonOf().
		answer(rawCommand, entries(":100644 100644 1 2 M", "a.py")).
		diffOf("B", "a.py", "@@ -0,0 +1 @@\n+a\n").
		blob("H:a.py", "new")
	if got, err := New(git).Added("repo", "main", "work", func(string) bool { return true }); err == nil {
		t.Errorf("%v", got)
	}
}

func TestAddedSkipsWhatAddsNothing(t *testing.T) {
	git := comparisonOf().
		answer(rawCommand, entries(":100644 000000 1 0 D", "gone.go", ":000000 160000 0 2 A", "sub.go", ":160000 160000 2 3 M", "moved.py",
			":160000 100644 2 4 T", "file.go")).
		diffOf("B", "file.go", "@@ -0,0 +1 @@\n+a\n").blob("H:file.go", "a")
	got, err := New(git).Added("repo", "main", "work", func(string) bool { return true })
	if err != nil || len(got) != 1 || got[0].Path != "file.go" || got[0].Before != "" || got[0].After != "a" {
		t.Errorf("%+v, %v", got, err)
	}
}

func TestDeletedGivesTheEarlierTextOfTheKeptFiles(t *testing.T) {
	git := comparisonOf().
		answer(rawCommand, entries(":100644 000000 1 0 D", "gone.go", ":100644 160000 1 2 T", "now_a_module.go",
			":160000 000000 2 0 D", "module.go", ":100644 000000 1 0 D", "b.md", ":100644 100644 1 2 M", "kept.go")).
		blob("B:gone.go", "was gone").blob("B:now_a_module.go", "was there")
	keep := func(file string) bool { return file != "b.md" }
	got, err := New(git).Deleted("repo", "main", "work", keep)
	want := []AddedFile{{Path: "gone.go", Before: "was gone"}, {Path: "now_a_module.go", Before: "was there"}}
	if err != nil || len(got) != 2 {
		t.Fatalf("%+v, %v", got, err)
	}
	for i, one := range got {
		if one.Path != want[i].Path || one.Before != want[i].Before || one.After != "" || one.Lines != nil {
			t.Errorf("%+v, want %+v", one, want[i])
		}
	}
}

func TestDeletedFailsWhenGitDoes(t *testing.T) {
	unread := comparisonOf().answer(rawCommand, entries(":100644 000000 1 0 D", "gone.go"))
	for name, git := range map[string]Git{"unknown revision": comparisonOf(), "no earlier text": unread} {
		if got, err := New(git).Deleted("repo", "main", "work", func(string) bool { return true }); err == nil {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestAddedRefusesANameThatIsNotUTF8(t *testing.T) {
	git := comparisonOf().answer(rawCommand, entries(":100644 100644 1 2 M", "a\ufffd.go"))
	got, err := New(git).Added("repo", "main", "work", func(string) bool { return true })
	if err == nil || !strings.Contains(err.Error(), "not UTF-8") {
		t.Errorf("%v, %v", got, err)
	}
}

func TestAddedFailsWhenTheRevisionIsUnknown(t *testing.T) {
	if _, err := New(comparisonOf()).Added("repo", "gone", "work", func(string) bool { return true }); err == nil {
		t.Error("an unknown base is not an empty list")
	}
}
