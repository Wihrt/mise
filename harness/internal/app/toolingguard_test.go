package app

import (
	"errors"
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
	asked   []string
}

func (f *fakeAuditor) Audit(repo string) (bool, []string, error) {
	f.asked = append(f.asked, repo)
	return f.pass[repo], f.missing, f.err
}

func TestToolingGuard(t *testing.T) {
	parser := wordsParser{
		"feat":       {"git", "commit", "-m", "feat: x"},
		"tooling":    {"git", "commit", "-m", "chore(tooling): x"},
		"docs":       {"git", "commit", "-m", "docs: x"},
		"docs-scope": {"git", "commit", "-am", "docs(adr): x"},
		"extra":      {"git", "commit", "-m", "chore(tooling-extra): x"},
		"nomsg":      {"git", "commit"},
		"file":       {"git", "commit", "-F", "msg"},
		"other":      {"git", "-C", "/other/sub", "commit", "-m", "feat: x"},
		"relative":   {"git", "-C", "sub", "commit", "-m", "feat: x"},
		"status":     {"git", "status"},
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
		{"no message", "nomsg", "/failing", nil, domain.Deny, []string{"-m", "MISSING a"}, nil},
		{"-F gives no readable message", "file", "/failing", nil, domain.Deny, []string{"-m"}, nil},
		{"anything passes on a passing repository", "feat", "/passing", nil, domain.Allow, nil, nil},
		{"a commit without message passes on a passing repository", "nomsg", "/passing", nil, domain.Allow, nil, nil},
		{"-C names another repository", "other", "/passing", nil, domain.Deny, []string{"/other"}, nil},
		{"a relative -C is read from the cwd", "relative", "/failing", nil, domain.Deny, []string{"/failing"}, nil},
		{"outside a repository", "feat", "/nowhere", nil, domain.Allow, nil, nil},
		{"not a commit", "status", "/failing", nil, domain.Allow, nil, nil},
		{"an audit error refuses with its message", "tooling", "/failing", errors.New("stack.toml: bad"), domain.Deny,
			[]string{"stack.toml: bad", "/failing", "harness local tooling --repo /failing"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			auditor := &fakeAuditor{pass: map[string]bool{"/passing": true}, missing: missing, err: tt.err}
			got := NewToolingGuard(parser, repos, auditor).Evaluate(domain.Request{Tool: "Bash", Command: tt.command, Cwd: tt.cwd})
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

func TestToolingGuardLeavesOtherToolsAndCommandsAlone(t *testing.T) {
	auditor := &fakeAuditor{}
	guard := NewToolingGuard(wordsParser{"feat": {"git", "commit", "-m", "feat: x"}}, fakeToplevel{"/r": "/r"}, auditor)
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
	guard := NewToolingGuard(parser, fakeToplevel{"/one": "/one", "/two": "/two"}, auditor)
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
