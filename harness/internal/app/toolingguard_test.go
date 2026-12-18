package app

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain"
)

// wordsParser reads a command as one `git commit` whose words are given by the table.
type wordsParser map[string][]string

func (w wordsParser) Parse(command string) []domain.Invocation {
	var invs []domain.Invocation
	for _, seg := range strings.Split(command, "&&") {
		seg = strings.TrimSpace(seg)
		if words, ok := w[seg]; ok {
			invs = append(invs, domain.Invocation{Words: words})
		}
	}
	return invs
}

type fakeToplevel map[string]string

func (f fakeToplevel) Toplevel(dir string) (string, bool) {
	top, ok := f[dir]
	return top, ok
}

type fakeAuditor struct {
	pass    map[string]bool
	missing []string
	err     error
	asked   []string // the snapshot directories audited
	roots   []string // the repositories they are the snapshot of
}

func (f *fakeAuditor) Audit(root, dir string) (bool, []string, error) {
	f.roots = append(f.roots, root)
	f.asked = append(f.asked, dir)
	return f.pass[dir], f.missing, f.err
}

// fakeIndex snapshots a repository to the directory snaps names, the repository itself by default.
type fakeIndex struct {
	snaps    map[string]string
	err      error
	taken    []string
	released int
}

func (f *fakeIndex) Snapshot(repo string) (string, func(), error) {
	f.taken = append(f.taken, repo)
	if f.err != nil {
		return "", nil, f.err
	}
	dir, ok := f.snaps[repo]
	if !ok {
		dir = repo
	}
	return dir, func() { f.released++ }, nil
}

func TestToolingGuard(t *testing.T) {
	parser := wordsParser{
		"feat":          {"git", "commit", "-m", "feat: x"},
		"tooling":       {"git", "commit", "-m", "chore(tooling): x"},
		"docs":          {"git", "commit", "-m", "docs: x"},
		"docs-scope":    {"git", "commit", "-am", "docs(adr): x"},
		"extra":         {"git", "commit", "-m", "chore(tooling-extra): x"},
		"nomsg":         {"git", "commit"},
		"file":          {"git", "commit", "-F", "msg"},
		"other":         {"git", "-C", "/other/sub", "commit", "-m", "feat: x"},
		"relative":      {"git", "-C", "sub", "commit", "-m", "feat: x"},
		"status":        {"git", "status"},
		"reuse":         {"git", "commit", "-C", "HEAD", "-m", "feat: x"},
		"reuse-only":    {"git", "commit", "-C", "HEAD"},
		"fixup":         {"git", "commit", "--fixup", "HEAD", "-m", "docs: x"},
		"reuse-long":    {"git", "commit", "--reuse-message", "HEAD"},
		"heredoc":       {"git", "commit", "-m", "$(cat <<'EOF'\nchore(tooling): x\n\nbody\nEOF\n)"},
		"heredoc-feat":  {"git", "commit", "-m", "$(cat <<'EOF'\nfeat: x\nEOF\n)"},
		"variable":      {"git", "commit", "-m", "$MSG"},
		"cd-failing":    {"cd", "/failing"},
		"cd-sub":        {"cd", "sub"},
		"pushd-failing": {"pushd", "/failing"},
		"cd-up":         {"cd", ".."},
		"cd-passing":    {"cd", "/passing"},
		"cd-var":        {"cd", "$DIR"},
		"cd-home":       {"cd", "~"},
		"cd-flag":       {"cd", "-P", "/failing"},
		"cd-none":       {"cd"},
		"gitC":          {"git", "-C", "/failing", "commit", "-m", "feat: x"},
	}
	repos := fakeToplevel{"/failing": "/failing", "/failing/sub": "/failing", "/passing": "/passing", "/other/sub": "/other"}
	missing := []string{"MISSING a", "MISSING b", "MISSING c", "MISSING d", "MISSING e"}
	tests := []struct {
		name    string
		command string
		cwd     string
		err     error
		want    domain.Verdict
		reason  []string // substrings of the refusal
		absent  []string
	}{
		{"feat on a failing repository", "feat", "/failing", nil, domain.Deny,
			[]string{"/failing", "MISSING a; MISSING b; MISSING c", "and 2 more", "chore(tooling)"}, []string{"MISSING d"}},
		{"chore(tooling) passes", "tooling", "/failing", nil, domain.Allow, nil, nil},
		{"docs passes", "docs", "/failing", nil, domain.Allow, nil, nil},
		{"docs with a scope passes -am", "docs-scope", "/failing", nil, domain.Allow, nil, nil},
		{"chore(tooling-extra) is refused", "extra", "/failing", nil, domain.Deny, []string{"MISSING a"}, nil},
		{"no message", "nomsg", "/failing", nil, domain.Deny, []string{"-m", "MISSING a", "harness local tooling --repo /failing"}, nil},
		{"-F gives no readable message", "file", "/failing", nil, domain.Deny, []string{"-m"}, nil},
		{"anything passes on a passing repository", "feat", "/passing", nil, domain.Allow, nil, nil},
		{"a commit without message passes on a passing repository", "nomsg", "/passing", nil, domain.Allow, nil, nil},
		{"-C names another repository", "other", "/passing", nil, domain.Deny, []string{"/other"}, nil},
		{"a relative -C is read from the cwd", "relative", "/failing", nil, domain.Deny, []string{"/failing"}, nil},
		{"outside a repository", "feat", "/nowhere", nil, domain.Allow, nil, nil},
		{"not a commit", "status", "/failing", nil, domain.Allow, nil, nil},
		{"an audit error is a failing audit: tooling passes", "tooling", "/failing", errors.New("stack.toml: bad"), domain.Allow, nil, nil},
		{"an audit error is a failing audit: docs passes", "docs", "/failing", errors.New("stack.toml: bad"), domain.Allow, nil, nil},
		{"an audit error refuses the others with its message", "feat", "/failing", errors.New("stack.toml: bad"), domain.Deny,
			[]string{"ERROR: stack.toml: bad", "/failing", "chore(tooling)"}, []string{"MISSING"}},
		{"an audit error refuses a commit without message", "nomsg", "/failing", errors.New("stack.toml: bad"), domain.Deny,
			[]string{"ERROR: stack.toml: bad", "-m"}, nil},
		{"commit -C <rev> is not git -C <dir>", "reuse", "/failing", nil, domain.Deny, []string{"/failing"}, nil},
		{"commit -C <rev> without -m is unreadable", "reuse-only", "/failing", nil, domain.Deny, []string{"-m"}, []string{"Only chore"}},
		{"a fixup commit records another message", "fixup", "/failing", nil, domain.Deny, []string{"-m"}, []string{"Only chore"}},
		{"commit --reuse-message without -m is unreadable", "reuse-long", "/failing", nil, domain.Deny, []string{"-m"}, []string{"Only chore"}},
		{"a heredoc message is read", "heredoc", "/failing", nil, domain.Allow, nil, nil},
		{"a heredoc message of another type is refused as such", "heredoc-feat", "/failing", nil, domain.Deny, []string{"Only chore(tooling)"}, nil},
		{"a variable message is unreadable", "variable", "/failing", nil, domain.Deny, []string{"-m", "no variable"}, []string{"Only chore"}},
		{"cd to the failing repository", "cd-failing && feat", "/passing", nil, domain.Deny, []string{"/failing"}, nil},
		{"cd to the passing repository", "cd-passing && feat", "/failing", nil, domain.Allow, nil, nil},
		{"pushd is followed like cd", "pushd-failing && feat", "/passing", nil, domain.Deny, []string{"/failing"}, nil},
		{"cd relative", "cd-sub && feat", "/failing", nil, domain.Deny, []string{"/failing"}, nil},
		{"cd .. leaves the folder", "cd-up && feat", "/failing/sub", nil, domain.Deny, []string{"/failing"}, nil},
		{"cd after cd", "cd-passing && cd-failing && feat", "/passing", nil, domain.Deny, []string{"/failing"}, nil},
		{"cd then a git -C", "cd-passing && gitC", "/passing", nil, domain.Deny, []string{"/failing"}, nil},
		{"cd with a flag", "cd-flag && feat", "/passing", nil, domain.Deny, []string{"/failing"}, nil},
		{"cd to a variable judges the call's directory", "cd-var && feat", "/failing", nil, domain.Deny, []string{"/failing"}, nil},
		{"cd to a variable forgets the earlier cd", "cd-passing && cd-var && feat", "/failing", nil, domain.Deny, []string{"/failing"}, nil},
		{"cd ~ judges the call's directory", "cd-home && feat", "/passing", nil, domain.Allow, nil, nil},
		{"cd without a target judges the call's directory", "cd-none && feat", "/failing", nil, domain.Deny, []string{"/failing"}, nil},
		{"a cd after the commit does not matter", "feat && cd-failing", "/passing", nil, domain.Allow, nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			auditor := &fakeAuditor{pass: map[string]bool{"/passing": true}, missing: missing, err: tt.err}
			got := NewToolingGuard(parser, repos, &fakeIndex{}, everything{}, auditor).Evaluate(domain.Request{Tool: "Bash", Command: tt.command, Cwd: tt.cwd})
			if got.Verdict != tt.want {
				t.Fatalf("verdict %v (%s), want %v", got.Verdict, got.Reason, tt.want)
			}
			for _, w := range tt.reason {
				if !strings.Contains(got.Reason, w) {
					t.Errorf("reason %q lacks %q", got.Reason, w)
				}
			}
			for _, w := range tt.absent {
				if strings.Contains(got.Reason, w) {
					t.Errorf("reason %q holds %q", got.Reason, w)
				}
			}
		})
	}
}

func TestToolingGuardAuditsARepositoryOnce(t *testing.T) {
	parser := wordsParser{"a": {"git", "commit", "-m", "feat: x"}, "b": {"git", "commit", "-m", "fix: y"}, "c": {"git", "-C", "/two", "commit", "-m", "feat: z"}}
	auditor := &fakeAuditor{pass: map[string]bool{"/one": true, "/two": true}}
	guard := NewToolingGuard(parser, fakeToplevel{"/one": "/one", "/two": "/two"}, &fakeIndex{}, everything{}, auditor)
	if got := guard.Evaluate(domain.Request{Tool: "Bash", Command: "a && b && c && a", Cwd: "/one"}); got.Verdict != domain.Allow {
		t.Fatalf("%v", got)
	}
	if !reflect.DeepEqual(auditor.asked, []string{"/one", "/two"}) {
		t.Errorf("audits = %v, want one per repository", auditor.asked)
	}
}

func TestToolingGuardDoesNotAuditForAToolingOrDocsCommit(t *testing.T) {
	parser := wordsParser{
		"tooling": {"git", "commit", "-m", "chore(tooling): x"},
		"docs":    {"git", "commit", "-am", "docs(adr): x"},
		"feat":    {"git", "commit", "-m", "feat: x"},
		"nomsg":   {"git", "commit"},
	}
	for command, audited := range map[string]bool{"tooling": false, "docs": false, "tooling && docs": false, "feat": true, "nomsg": true, "tooling && feat": true} {
		auditor := &fakeAuditor{missing: []string{"MISSING m"}, err: errors.New("boom")}
		NewToolingGuard(parser, fakeToplevel{"/r": "/r"}, &fakeIndex{}, everything{}, auditor).Evaluate(domain.Request{Tool: "Bash", Command: command, Cwd: "/r"})
		if got := len(auditor.asked) > 0; got != audited {
			t.Errorf("%s: audited = %v, want %v", command, got, audited)
		}
	}
}

func TestCdTarget(t *testing.T) {
	tests := []struct {
		name string
		dir  string
		ops  []string
		want string
	}{
		{"absolute", "/a", []string{"/b/c"}, "/b/c"},
		{"absolute is cleaned", "/a", []string{"/b/../c/"}, "/c"},
		{"relative", "/a", []string{"b"}, "/a/b"},
		{"parent", "/a/b", []string{".."}, "/a"},
		{"variable", "/a", []string{"$X"}, "/call"},
		{"substitution", "/a", []string{"$(pwd)"}, "/call"},
		{"backtick", "/a", []string{"`pwd`"}, "/call"},
		{"home", "/a", []string{"~"}, "/call"},
		{"home user", "/a", []string{"~/x"}, "/call"},
		{"glob star", "/a", []string{"*"}, "/call"},
		{"glob question", "/a", []string{"?"}, "/call"},
		{"nothing", "/a", nil, "/call"},
		{"two operands", "/a", []string{"b", "c"}, "/call"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cdTarget(tt.dir, "/call", tt.ops); got != tt.want {
				t.Errorf("cdTarget = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestToolingGuardLeavesOtherToolsAndCommandsAlone(t *testing.T) {
	auditor := &fakeAuditor{}
	guard := NewToolingGuard(wordsParser{"feat": {"git", "commit", "-m", "feat: x"}}, fakeToplevel{"/r": "/r"}, &fakeIndex{}, everything{}, auditor)
	for _, req := range []domain.Request{
		{Tool: "Edit", Path: "/r/a", Cwd: "/r"},
		{Tool: "Bash", Command: "ls", Cwd: "/r"},
	} {
		if got := guard.Evaluate(req); got.Verdict != domain.Allow {
			t.Errorf("%+v: %v", req, got)
		}
	}
	if len(auditor.asked) != 0 {
		t.Errorf("the audit ran for %v", auditor.asked)
	}
}

func TestToolingGuardJudgesEveryCommitOfTheCall(t *testing.T) {
	parser := wordsParser{"a": {"git", "commit", "-m", "chore(tooling): x"}, "b": {"git", "-C", "/two", "commit", "-m", "feat: y"}}
	auditor := &fakeAuditor{missing: []string{"MISSING m"}}
	guard := NewToolingGuard(parser, fakeToplevel{"/one": "/one", "/two": "/two"}, &fakeIndex{}, everything{}, auditor)
	got := guard.Evaluate(domain.Request{Tool: "Bash", Command: "a && b", Cwd: "/one"})
	if got.Verdict != domain.Deny || !strings.Contains(got.Reason, "/two") {
		t.Errorf("the second commit is refused: %v", got)
	}
}

func TestCite(t *testing.T) {
	tests := []struct {
		missing []string
		want    string
	}{
		{nil, ""},
		{[]string{"a"}, "a"},
		{[]string{"a", "b", "c"}, "a; b; c"},
		{[]string{"a", "b", "c", "d"}, "a; b; c; and 1 more"},
		{[]string{"a", "b", "c", "d", "e", "f"}, "a; b; c; and 3 more"},
	}
	for _, tt := range tests {
		if got := cite(tt.missing); got != tt.want {
			t.Errorf("cite(%v) = %q, want %q", tt.missing, got, tt.want)
		}
	}
}

type scopedParser []domain.Invocation

func (p scopedParser) Parse(string) []domain.Invocation { return p }

func TestToolingGuardFollowsACdOnlyInItsScope(t *testing.T) {
	inv := func(scope string, words ...string) domain.Invocation {
		return domain.Invocation{Words: words, Scope: scope}
	}
	feat := []string{"git", "commit", "-m", "feat: x"}
	repos := fakeToplevel{"/failing": "/failing", "/passing": "/passing"}
	tests := []struct {
		name string
		invs scopedParser
		cwd  string
		want domain.Verdict
	}{
		{"a cd then the commit, same scope", scopedParser{inv("", "cd", "/failing"), inv("", feat...)}, "/passing", domain.Deny},
		{"a cd in a subshell that ended", scopedParser{inv("1", "cd", "/failing"), inv("", feat...)}, "/passing", domain.Allow},
		{"a cd in a subshell that ended, the other way", scopedParser{inv("1", "cd", "/passing"), inv("", feat...)}, "/failing", domain.Deny},
		{"the commit in the subshell of the cd", scopedParser{inv("1", "cd", "/failing"), inv("1", feat...)}, "/passing", domain.Deny},
		{"the commit in a subshell nested in the scope of the cd", scopedParser{inv("1", "cd", "/failing"), inv("1.2", feat...)}, "/passing", domain.Deny},
		{"a cd of the top level reaches the subshell", scopedParser{inv("", "cd", "/failing"), inv("1", feat...)}, "/passing", domain.Deny},
		{"a cd of a sibling subshell", scopedParser{inv("1", "cd", "/failing"), inv("2", feat...)}, "/passing", domain.Allow},
		{"a cd of an outer subshell after the inner one", scopedParser{inv("1", "cd", "/failing"), inv("1.2", "cd", "/passing"), inv("1", feat...)}, "/passing", domain.Deny},
		{"a scope that is a prefix of a number only", scopedParser{inv("1", "cd", "/failing"), inv("12", feat...)}, "/passing", domain.Allow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			auditor := &fakeAuditor{pass: map[string]bool{"/passing": true}, missing: []string{"MISSING m"}}
			got := NewToolingGuard(tt.invs, repos, &fakeIndex{}, everything{}, auditor).Evaluate(domain.Request{Tool: "Bash", Command: "x", Cwd: tt.cwd})
			if got.Verdict != tt.want {
				t.Errorf("verdict %v (%s), want %v", got.Verdict, got.Reason, tt.want)
			}
		})
	}
}

func TestCurrentDir(t *testing.T) {
	dirs := map[string]string{"": "/top", "1": "/one", "1.2": "/two"}
	for scope, want := range map[string]string{"": "/top", "1": "/one", "1.2": "/two", "1.2.3": "/two", "1.3": "/one", "2": "/top", "2.1": "/top"} {
		if got := currentDir(dirs, scope); got != want {
			t.Errorf("currentDir(%q) = %q, want %q", scope, got, want)
		}
	}
}

func TestToolingGuardAuditsTheSnapshot(t *testing.T) {
	parser := wordsParser{"feat": {"git", "commit", "-m", "feat: x"}}
	auditor := &fakeAuditor{pass: map[string]bool{"/snap": true}}
	index := &fakeIndex{snaps: map[string]string{"/repo": "/snap"}}
	got := NewToolingGuard(parser, fakeToplevel{"/repo": "/repo"}, index, everything{}, auditor).Evaluate(domain.Request{Tool: "Bash", Command: "feat", Cwd: "/repo"})
	if got.Verdict != domain.Allow {
		t.Errorf("verdict %v (%s), want Allow", got.Verdict, got.Reason)
	}
	if !reflect.DeepEqual(auditor.asked, []string{"/snap"}) {
		t.Errorf("audited %v, want [/snap]", auditor.asked)
	}
	if !reflect.DeepEqual(auditor.roots, []string{"/repo"}) {
		t.Errorf("snapshot of %v, want [/repo]", auditor.roots)
	}
}

func TestToolingGuardCitesTheRealRepo(t *testing.T) {
	parser := wordsParser{"feat": {"git", "commit", "-m", "feat: x"}}
	for name, err := range map[string]error{"missing line": nil, "audit error": errors.New("mise does not trust /snap")} {
		t.Run(name, func(t *testing.T) {
			auditor := &fakeAuditor{missing: []string{"MISSING x"}, err: err}
			index := &fakeIndex{snaps: map[string]string{"/repo": "/snap"}}
			got := NewToolingGuard(parser, fakeToplevel{"/repo": "/repo"}, index, everything{}, auditor).Evaluate(domain.Request{Tool: "Bash", Command: "feat", Cwd: "/repo"})
			if got.Verdict != domain.Deny || !strings.Contains(got.Reason, "--repo /repo") || strings.Contains(got.Reason, "/snap") {
				t.Errorf("verdict %v, reason %q", got.Verdict, got.Reason)
			}
			if err != nil && !strings.Contains(got.Reason, "ERROR: mise does not trust /repo") {
				t.Errorf("reason %q does not name the repository in the error", got.Reason)
			}
		})
	}
}

func TestToolingGuardSnapshotErrorFails(t *testing.T) {
	parser := wordsParser{"feat": {"git", "commit", "-m", "feat: x"}}
	auditor := &fakeAuditor{pass: map[string]bool{"/repo": true}}
	index := &fakeIndex{err: errors.New("boom")}
	got := NewToolingGuard(parser, fakeToplevel{"/repo": "/repo"}, index, everything{}, auditor).Evaluate(domain.Request{Tool: "Bash", Command: "feat", Cwd: "/repo"})
	if got.Verdict != domain.Deny || !strings.Contains(got.Reason, "ERROR: boom") {
		t.Errorf("verdict %v, reason %q", got.Verdict, got.Reason)
	}
	if len(auditor.asked) != 0 {
		t.Errorf("audited %v after a failed snapshot", auditor.asked)
	}
}

func TestToolingGuardReleasesTheSnapshot(t *testing.T) {
	parser := wordsParser{"feat": {"git", "commit", "-m", "feat: x"}}
	for name, pass := range map[string]bool{"refusal": false, "accord": true} {
		t.Run(name, func(t *testing.T) {
			index := &fakeIndex{}
			auditor := &fakeAuditor{pass: map[string]bool{"/repo": pass}}
			NewToolingGuard(parser, fakeToplevel{"/repo": "/repo"}, index, everything{}, auditor).Evaluate(domain.Request{Tool: "Bash", Command: "feat", Cwd: "/repo"})
			if index.released != 1 {
				t.Errorf("released %d times, want 1", index.released)
			}
		})
	}
}

func TestToolingGuardSnapshotsOncePerRepo(t *testing.T) {
	parser := wordsParser{"a": {"git", "commit", "-m", "feat: x"}, "b": {"git", "commit", "-m", "fix: y"}}
	index := &fakeIndex{}
	auditor := &fakeAuditor{pass: map[string]bool{"/repo": true}}
	NewToolingGuard(parser, fakeToplevel{"/repo": "/repo"}, index, everything{}, auditor).Evaluate(domain.Request{Tool: "Bash", Command: "a && b", Cwd: "/repo"})
	if len(index.taken) != 1 {
		t.Errorf("snapshots %v, want one", index.taken)
	}
}

// everything is a file system where every file exists: a declared repository.
type everything struct{}

func (everything) Exists(string) bool { return true }

func TestToolingGuardHintsWithoutStackToml(t *testing.T) {
	parser := wordsParser{"feat": {"git", "commit", "-m", "feat: x"}}
	auditor := &fakeAuditor{missing: []string{"MISSING m"}}
	got := NewToolingGuard(parser, fakeToplevel{"/r": "/r"}, &fakeIndex{}, existing{}, auditor).Evaluate(domain.Request{Tool: "Bash", Command: "feat", Cwd: "/r"})
	if got.Verdict != domain.Hint || !strings.Contains(got.Reason, "repo-init") || !strings.Contains(got.Reason, "/r") {
		t.Errorf("got %v (%s)", got.Verdict, got.Reason)
	}
	if len(auditor.asked) != 0 {
		t.Errorf("auditor called: %v", auditor.asked)
	}
}

func TestToolingGuardStillDeniesWithStackToml(t *testing.T) {
	parser := wordsParser{"feat": {"git", "commit", "-m", "feat: x"}}
	auditor := &fakeAuditor{missing: []string{"MISSING m"}}
	files := existing{"/r/stack.toml": true}
	got := NewToolingGuard(parser, fakeToplevel{"/r": "/r"}, &fakeIndex{}, files, auditor).Evaluate(domain.Request{Tool: "Bash", Command: "feat", Cwd: "/r"})
	if got.Verdict != domain.Deny {
		t.Errorf("got %v (%s)", got.Verdict, got.Reason)
	}
}

func TestToolingGuardDenyWinsOverHint(t *testing.T) {
	parser := wordsParser{
		"undeclared": {"git", "-C", "/one", "commit", "-m", "feat: x"},
		"declared":   {"git", "-C", "/two", "commit", "-m", "feat: x"},
	}
	repos := fakeToplevel{"/one": "/one", "/two": "/two"}
	files := existing{"/two/stack.toml": true}
	for _, command := range []string{"undeclared && declared", "declared && undeclared"} {
		auditor := &fakeAuditor{missing: []string{"MISSING m"}}
		got := NewToolingGuard(parser, repos, &fakeIndex{}, files, auditor).Evaluate(domain.Request{Tool: "Bash", Command: command, Cwd: "/one"})
		if got.Verdict != domain.Deny {
			t.Errorf("%s: got %v (%s)", command, got.Verdict, got.Reason)
		}
	}
}
