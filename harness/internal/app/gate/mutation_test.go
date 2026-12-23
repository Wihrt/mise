package gate

import (
	"strings"
	"testing"
)

type diffGit struct {
	code int
	diff string
	args []string
}

func (g *diffGit) Run(_ string, args ...string) (int, string) {
	if args[0] == "merge-base" && g.code == 0 && strings.Join(args, " ") == "merge-base main HEAD" {
		return 0, "ancestor\n"
	}
	g.args = args
	return g.code, g.diff
}

const livedReport = `{"files":[{"file_name":"a.go","mutations":[` +
	`{"type":"T","status":"LIVED","line":3,"column":1},{"type":"T","status":"SKIPPED","line":5,"column":1},` +
	`{"type":"T","status":"TIMED OUT","line":6,"column":1}]}],"mutants_killed":4,"mutants_lived":1,"mutants_not_viable":2}`

func runMutation(g Git, files fakeFiles, o MutationOptions) (int, string) {
	var out strings.Builder
	code := New(g, files, nil, &out).Mutation(o)
	return code, out.String()
}

func TestMutationReportsCountersAndFindings(t *testing.T) {
	code, out := runMutation(&diffGit{}, fakeFiles{"r.json": livedReport}, MutationOptions{Report: "r.json"})
	want := "LIVED a.go:3 T\nTIMED OUT a.go:6 T\nMUTANTS killed=4 lived=1 not_covered=0 timed_out=1 errored=0 not_viable=2 skipped=1\nFAIL\n"
	if code != 1 || out != want {
		t.Errorf("code %d out %q", code, out)
	}
}

func TestMutationPassesOnCleanReport(t *testing.T) {
	code, out := runMutation(&diffGit{}, fakeFiles{"r.json": `{"files":null}`}, MutationOptions{Report: "r.json"})
	if code != 0 || out != "MUTANTS killed=0 lived=0 not_covered=0 timed_out=0 errored=0 not_viable=0 skipped=0\nPASS\n" {
		t.Errorf("code %d out %q", code, out)
	}
}

func TestMutationAsksGitForTheDiffOfTheBase(t *testing.T) {
	g := &diffGit{diff: "+++ b/a.go\n@@ -5 +5 @@\n+x\n"}
	code, out := runMutation(g, fakeFiles{"r.json": livedReport}, MutationOptions{Report: "r.json", Base: "main", Repo: "/r"})
	if got := strings.Join(g.args, " "); got != "diff --text --no-ext-diff --no-textconv --no-color --ignore-submodules=none --src-prefix=a/ --dst-prefix=b/ "+
		"--find-renames --relative --inter-hunk-context=0 -U0 --diff-filter=AMR ancestor -- *.go" {
		t.Errorf("git args %q", got)
	}
	if code != 1 || !strings.Contains(out, "SKIPPED ON CHANGED LINE a.go:5 T") {
		t.Errorf("code %d out %q", code, out)
	}
}

func TestMutationErrors(t *testing.T) {
	for name, c := range map[string]struct {
		g     *diffGit
		files fakeFiles
		base  string
	}{
		"missing report": {&diffGit{}, fakeFiles{}, ""},
		"invalid report": {&diffGit{}, fakeFiles{"r.json": "nope"}, ""},
		"git failure":    {&diffGit{code: 128}, fakeFiles{"r.json": livedReport}, "nowhere"},
	} {
		code, out := runMutation(c.g, c.files, MutationOptions{Report: "r.json", Base: c.base})
		if code != 2 || !strings.HasPrefix(out, "ERROR: ") || !strings.HasSuffix(out, "\nFAIL\n") {
			t.Errorf("%s: code %d out %q", name, code, out)
		}
	}
}
