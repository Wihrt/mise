package app

import (
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain"
)

// oneCall parses a command into one invocation made of the given words.
type oneCall []string

func (w oneCall) Parse(string) []domain.Invocation {
	return []domain.Invocation{{Words: w}}
}

func evalBypass(words ...string) domain.Decision {
	return NewGitBypassGuard(oneCall(words)).Evaluate(bash("x"))
}

func TestGitBypassDenies(t *testing.T) {
	tests := []struct {
		form  string
		words []string
	}{
		{"--no-verify", []string{"git", "commit", "--no-verify", "-m", "x"}},
		{"--no-verify", []string{"git", "push", "--no-verify"}},
		{"--no-verify", []string{"git", "merge", "--no-verify", "x"}},
		{"--no-verify", []string{"git", "am", "--no-verify"}},
		{"--no-verify", []string{"git", "rebase", "--no-verify", "main"}},
		{"--no-verify", []string{"sudo", "git", "push", "--no-verify"}},
		{"core.hooksPath", []string{"git", "-c", "core.hooksPath=/dev/null", "commit"}},
		{"core.hooksPath", []string{"git", "-c", "CORE.HOOKSPATH=x", "push"}},
		{"core.hooksPath", []string{"git", "config", "core.hooksPath", "/tmp"}},
		{"core.hooksPath", []string{"git", "config", "--global", "core.hooksPath", "x"}},
		{"include.path", []string{"git", "-c", "include.path=x", "commit"}},
		{"includeIf", []string{"git", "-c", "includeIf.gitdir:x.path=y", "commit"}},
		{"GIT_CONFIG_COUNT", []string{"GIT_CONFIG_COUNT=1", "git", "commit"}},
		{"GIT_CONFIG_PARAMETERS", []string{"env", "GIT_CONFIG_PARAMETERS=x", "git", "push"}},
		{"SKIP", []string{"SKIP=lint-go", "git", "commit"}},
		{"HUSKY", []string{"HUSKY=0", "git", "push"}},
		{"PRE_COMMIT_ALLOW_NO_CONFIG", []string{"PRE_COMMIT_ALLOW_NO_CONFIG=1", "git", "commit"}},
		{"alias", []string{"git", "config", "alias.ci", "commit --no-verify"}},
		{"alias", []string{"git", "-c", "alias.ci=commit -n", "ci", "-m", "x"}},
		{"prek uninstall", []string{"prek", "uninstall"}},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.words, " "), func(t *testing.T) {
			d := evalBypass(tt.words...)
			if d.Verdict != domain.Deny {
				t.Fatalf("verdict %v, want deny", d.Verdict)
			}
			want := "Bypassing git hooks is refused (" + tt.form + "): fix what the hook reports, or ask the user to run the command."
			if d.Reason != want {
				t.Fatalf("reason %q, want %q", d.Reason, want)
			}
		})
	}
}

func TestGitBypassAllows(t *testing.T) {
	tests := [][]string{
		{"git", "commit", "-m", "x"},
		{"git", "push"},
		{"git", "push", "-n"},
		{"git", "config", "--get", "core.hooksPath"},
		{"git", "config", "-l"},
		{"git", "config"},
		{"git", "-c", "user.name=x", "commit", "-m", "x"},
		{"git", "log", "--no-verify-signatures"},
		{"grep", "--", "--no-verify", "file"},
		{"git", "config", "alias.st", "status"},
		{"git", "status", "--no-verify"},
		{"prek", "run", "--all-files"},
		{"prek"},
		{"SKIP=x", "mise", "run", "lint"},
		{"git"},
	}
	for _, words := range tests {
		t.Run(strings.Join(words, " "), func(t *testing.T) {
			if d := evalBypass(words...); d.Verdict != domain.Allow {
				t.Fatalf("verdict %v (%s), want allow", d.Verdict, d.Reason)
			}
		})
	}
}

func TestGitBypassIgnoresFlagInsideValue(t *testing.T) {
	for _, words := range [][]string{
		{"git", "commit", "-m", "x --no-verify"},
		{"git", "commit", "-F", "msg", "--cleanup=strip"},
	} {
		if d := evalBypass(words...); d.Verdict != domain.Allow {
			t.Errorf("%q: verdict %v, want allow", words, d.Verdict)
		}
	}
}

func TestGitBypassGroupedShortFlags(t *testing.T) {
	tests := []struct {
		words []string
		want  domain.Verdict
	}{
		{[]string{"git", "commit", "-nm", "x"}, domain.Deny},
		{[]string{"git", "commit", "-anm", "x"}, domain.Deny},
		{[]string{"git", "commit", "-n"}, domain.Deny},
		{[]string{"git", "commit", "-m", "-n"}, domain.Allow},
		{[]string{"git", "commit", "-mn"}, domain.Allow},
		{[]string{"git", "commit", "-am", "x", "-n"}, domain.Deny},
		{[]string{"git", "push", "-n"}, domain.Allow},
	}
	for _, tt := range tests {
		if d := evalBypass(tt.words...); d.Verdict != tt.want {
			t.Errorf("%q: verdict %v, want %v", tt.words, d.Verdict, tt.want)
		}
	}
}

func TestGitBypassNonBashIsAllowed(t *testing.T) {
	g := NewGitBypassGuard(oneCall{"git", "commit", "--no-verify"})
	if d := g.Evaluate(domain.Request{Tool: "Edit", Command: "x"}); d.Verdict != domain.Allow {
		t.Fatalf("verdict %v, want allow", d.Verdict)
	}
}
