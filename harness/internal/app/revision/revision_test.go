package revision

import (
	"slices"
	"strings"
	"testing"
)

// fakeGit holds refs and resolves every revision to one commit, unless unknown.
type fakeGit struct {
	refs    []string
	unknown bool
}

func (g fakeGit) Run(_ string, args ...string) (int, string) {
	switch args[0] {
	case "show-ref":
		if slices.Contains(g.refs, args[len(args)-1]) {
			return 0, ""
		}
		return 1, ""
	case "rev-parse":
		if g.unknown {
			return 128, ""
		}
		return 0, "c0ffee\n"
	}
	return 1, ""
}

func TestCommit(t *testing.T) {
	const branch, tag = "refs/remotes/origin/main", "refs/tags/origin/main"
	sha := strings.Repeat("a1", 20)
	cases := map[string]struct {
		rev  string
		refs []string
		err  []string // words of the error; none: resolved
	}{
		"one ref":                     {"origin/main", []string{branch}, nil},
		"a tag and a branch":          {"origin/main", []string{branch, tag}, []string{"origin/main is ambiguous", tag, branch}},
		"behind a suffix":             {"origin/main~1", []string{branch, tag}, []string{"ambiguous"}},
		"an at-suffix":                {"origin/main@{1}", []string{branch, tag}, []string{"ambiguous"}},
		"a local and a remote":        {"main^", []string{"refs/heads/main", "refs/tags/main"}, []string{"ambiguous"}},
		"a remote head":               {"origin", []string{"refs/remotes/origin/HEAD", "refs/heads/origin"}, []string{"ambiguous"}},
		"a full name, planted around": {branch, []string{branch, "refs/tags/" + branch}, nil},
		"a full name that is a tag":   {branch, []string{"refs/tags/" + branch}, []string{"no ref " + branch}},
		"a full SHA with its name":    {sha, []string{"refs/tags/" + sha, "refs/heads/" + sha}, nil},
		"HEAD~1":                      {"HEAD~1", []string{"HEAD"}, nil},
		"a tag named HEAD":            {"HEAD", []string{"HEAD", "refs/tags/HEAD"}, []string{"ambiguous"}},
		"a message search":            {":/fix", nil, nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := Commit(fakeGit{refs: c.refs}, "repo", c.rev)
			if len(c.err) == 0 {
				if err != nil || got != "c0ffee" {
					t.Fatalf("%q, %v", got, err)
				}
				return
			}
			if err == nil {
				t.Fatalf("resolved to %q", got)
			}
			for _, w := range c.err {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("%q lacks %q", err, w)
				}
			}
		})
	}
	if _, err := Commit(failingGit{}, "repo", "main"); err == nil || !strings.Contains(err.Error(), "git show-ref --verify --quiet main failed with exit 128") {
		t.Errorf("show-ref failing: %v", err)
	}
	if _, err := Commit(fakeGit{unknown: true}, "repo", "nope"); err == nil || !strings.Contains(err.Error(), "nope is not a commit git knows") {
		t.Errorf("unknown: %v", err)
	}
}

func TestIsFullSHA(t *testing.T) {
	for rev, want := range map[string]bool{
		strings.Repeat("a1", 20): true, strings.Repeat("a1", 32): true, strings.Repeat("g", 40): false,
		strings.Repeat("g", 64): false, strings.Repeat("a1", 21): false, "a1": false,
	} {
		if got := isFullSHA(rev); got != want {
			t.Errorf("%s: %v", rev, got)
		}
	}
}

type failingGit struct{}

func (failingGit) Run(string, ...string) (int, string) { return 128, "" }

// treeGit is a commit that holds files, and symbolic links by their target.
type treeGit struct {
	files, links map[string]string
	fail         string
}

func (g treeGit) Run(_ string, args ...string) (int, string) {
	if args[0] == g.fail {
		return 128, ""
	}
	switch args[0] {
	case "ls-tree":
		var out string
		for name := range g.files {
			out += "100644 blob 0\t" + name + "\x00"
		}
		for name := range g.links {
			out += "120000 blob 0\t" + name + "\x00"
		}
		return 0, out + "160000 commit 0\tsub\x00"
	case "cat-file":
		_, name, _ := strings.Cut(args[2], ":./")
		if target, ok := g.links[name]; ok {
			return 0, target
		}
		text, ok := g.files[name]
		if !ok {
			return 128, ""
		}
		return 0, text
	}
	return 1, ""
}

func TestTree(t *testing.T) {
	git := treeGit{
		files: map[string]string{"a/x.go": "text", "kit/impl/y.go": "y", "etc/passwd": "not what an absolute link leads to"},
		links: map[string]string{"a/l.go": "x.go", "a/impl": "../kit/impl", "out": "../elsewhere", "loop": "loop", "abs": "/etc/passwd"},
	}
	tree, err := Open(git, "repo", "c0ffee")
	if err != nil {
		t.Fatal(err)
	}
	if got := tree.Paths(); !slices.Equal(got, []string{"a/impl", "a/l.go", "a/x.go", "abs", "etc/passwd", "kit/impl/y.go", "loop", "out", "sub"}) {
		t.Errorf("paths %q", got)
	}
	for name, want := range map[string]string{"a/x.go": "a/x.go", "a/l.go": "a/x.go", "a/impl/y.go": "kit/impl/y.go", "a/impl": "kit/impl"} {
		if got := tree.Resolve(name); got != want {
			t.Errorf("Resolve(%s) = %s, want %s", name, got, want)
		}
	}
	for name, want := range map[string]bool{"a/x.go": true, "a/l.go": true, "a/impl/y.go": true, "a/impl": false, "sub": false, "out": false, "loop": false, "abs": false, "gone": false, "abs/x": false} {
		if got := tree.IsFile(name); got != want {
			t.Errorf("IsFile(%s) = %v", name, got)
		}
	}
	if text, err := tree.Read("a/impl/y.go"); err != nil || text != "y" {
		t.Errorf("read %q %v", text, err)
	}
	if _, err := tree.Read("gone"); err == nil {
		t.Error("read a file that is not there")
	}
	git.fail = "ls-tree"
	if _, err := Open(git, "repo", "c0ffee"); err == nil {
		t.Error("opened what git cannot list")
	}
}
