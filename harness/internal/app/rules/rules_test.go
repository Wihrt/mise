package rules

import (
	"slices"
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain/rules"
)

// fakeGit answers the commands it knows and fails the others, and its n-th command when n is set.
type fakeGit struct {
	answers map[string]string
	n       int
	ran     []string
	failed  string
}

func (f *fakeGit) Run(dir string, args ...string) (int, string) {
	command := strings.Join(args, " ")
	f.ran = append(f.ran, command)
	out, known := f.answers[command]
	// No ref is called like a revision: show-ref says 1.
	if strings.HasPrefix(command, "show-ref ") && len(f.ran) != f.n {
		return 1, ""
	}
	if dir != "repo" || !known || len(f.ran) == f.n {
		f.failed = command
		return 128, ""
	}
	return 0, out
}

const diffCommand = "diff --text --no-ext-diff --no-textconv --no-color --ignore-submodules=none --src-prefix=a/ --dst-prefix=b/ --no-renames --no-relative --name-status -z B H"

// comparisonOf is git for a range from B to H whose diff is the given "status path" lines; blobs are added by the test.
func comparisonOf(lines ...string) *fakeGit {
	var list strings.Builder
	for _, line := range lines {
		status, file, _ := strings.Cut(line, " ")
		list.WriteString(status + "\x00" + file + "\x00")
	}
	return &fakeGit{answers: map[string]string{
		"rev-parse --verify --quiet --end-of-options main^{commit}": "M\n",
		"rev-parse --verify --quiet --end-of-options work^{commit}": "H\n",
		"merge-base M H": "B\n",
		"ls-tree --full-tree --name-only B stack.toml": "",
		"ls-tree --full-tree --name-only B TESTS.md":   "",
		logCommand:  "",
		diffCommand: list.String(),
	}}
}

func (f *fakeGit) stack(content string) *fakeGit {
	f.answers["ls-tree --full-tree --name-only B stack.toml"] = "stack.toml\n"
	return f.blob("B:stack.toml", content)
}

func (f *fakeGit) blob(object, content string) *fakeGit {
	f.answers["cat-file blob "+object] = content
	return f
}

func changes(f *fakeGit) ([]string, error) {
	found, err := New(f).Changes("repo", "main", "work")
	var lines []string
	for _, c := range found {
		lines = append(lines, c.Line())
	}
	return lines, err
}

func TestChanges(t *testing.T) {
	const tools1, tools2 = "[tools]\ngo = \"1.2\"\n", "[tools]\ngo = \"1.3\"\n"
	const ruff = "[tool.ruff]\n"
	cases := map[string]struct {
		git  *fakeGit
		want []string
	}{
		"nothing": {comparisonOf(), nil},
		"code and control files": {comparisonOf("M a.go", "D .golangci.yml", "A mise-tasks/x").diffOf("B", "a.go", ""),
			[]string{"RULE FILE .golangci.yml", "RULE FILE mise-tasks/x"}},
		"mise modified": {comparisonOf("M mise.toml").blob("B:mise.toml", tools1).blob("H:mise.toml", tools2),
			[]string{"TOOL RAISED go 1.2 -> 1.3 in mise.toml"}},
		"mise added, deleted, retyped": {comparisonOf("A a/mise.toml", "D b/mise.toml", "T mise.toml"),
			[]string{"RULE FILE a/mise.toml", "RULE FILE b/mise.toml", "TEST DELETED b/mise.toml", "RULE FILE mise.toml"}},
		"mise named by the repository": {comparisonOf("M sub/mise.toml").stack("[rules]\nfiles = [\"sub/*\"]\n"),
			[]string{"RULE FILE sub/mise.toml"}},
		"extra pattern": {comparisonOf("M Makefile", "M a.go").diffOf("B", "a.go", "").stack("[rules]\nfiles = [\"Makefile\"]\n"),
			[]string{"RULE FILE Makefile"}},
		"pyproject, dependencies only": {comparisonOf("M pyproject.toml").blob("B:pyproject.toml", ruff).
			blob("H:pyproject.toml", ruff+"[project]\n"), nil},
		"pyproject, tool changed": {comparisonOf("M pyproject.toml").blob("B:pyproject.toml", ruff).
			blob("H:pyproject.toml", ruff+"line-length = 1\n"), []string{"RULE FILE pyproject.toml"}},
		"pyproject added and deleted": {comparisonOf("A a/pyproject.toml", "D b/pyproject.toml").
			blob("H:a/pyproject.toml", ruff).blob("B:b/pyproject.toml", ruff),
			[]string{"RULE FILE a/pyproject.toml", "RULE FILE b/pyproject.toml"}},
	}
	for name, c := range cases {
		got, err := changes(c.git)
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: got %q, err %v, want %q", name, got, err, c.want)
		}
	}
}

// Every git command of a comparison, when it fails, is an error and never an empty list.
func TestChangesGitFailureIsAnError(t *testing.T) {
	full := func() *fakeGit {
		return comparisonOf("M mise.toml", "M pyproject.toml").stack("").
			blob("B:mise.toml", "").blob("H:mise.toml", "").blob("B:pyproject.toml", "").blob("H:pyproject.toml", "")
	}
	whole := full()
	if _, err := changes(whole); err != nil || len(whole.ran) != 24 {
		t.Fatalf("ran %q, err %v", whole.ran, err)
	}
	for n := 1; n <= len(whole.ran); n++ {
		git := full()
		git.n = n
		found, err := New(git).Changes("repo", "main", "work")
		if err == nil || !strings.Contains(err.Error(), "git "+git.failed+" failed with exit 128") || found != nil {
			t.Errorf("%q: changes %q, err %v", git.ran, found, err)
		}
	}
}

func TestChangesNamesTheRevision(t *testing.T) {
	for command, want := range map[string]string{
		"rev-parse --verify --quiet --end-of-options main^{commit}": "main is not a commit git knows",
		"rev-parse --verify --quiet --end-of-options work^{commit}": "work is not a commit git knows",
		"merge-base M H": "main and work have no common ancestor",
	} {
		git := comparisonOf()
		delete(git.answers, command)
		if _, err := changes(git); err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("err = %v, want %q", err, want)
		}
	}
}

func TestChangesUnreadableDeclaration(t *testing.T) {
	for name, stack := range map[string]string{
		"unreadable stack.toml": "[rules\n",
		"wrong type":            "[rules]\nfiles = \"Makefile\"\n",
		"invalid pattern":       "[rules]\nfiles = [\"ok\", \"ci/[\"]\n",
		"invalid after a star":  "[rules]\nfiles = [\"*[\"]\n",
	} {
		found, err := New(comparisonOf("M stack.toml").stack(stack)).Changes("repo", "main", "work")
		if err == nil || !strings.HasPrefix(err.Error(), "stack.toml of the base: ") || found != nil {
			t.Errorf("%s: changes %v, err %v", name, []rules.Change(found), err)
		}
	}
}
