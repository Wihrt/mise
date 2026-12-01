package app

import (
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain"
)

func TestGitDir(t *testing.T) {
	tests := []struct {
		name  string
		words []string
		want  string
	}{
		{"no option", []string{"git", "commit", "-m", "x"}, "/cwd"},
		{"absolute -C", []string{"git", "-C", "/other", "commit"}, "/other"},
		{"relative -C", []string{"git", "-C", "sub", "commit"}, "/cwd/sub"},
		{"-C after -C", []string{"git", "-C", "/a", "-C", "b", "commit"}, "/a/b"},
		{"absolute -C resets", []string{"git", "-C", "a", "-C", "/b", "commit"}, "/b"},
		{"-c value is skipped", []string{"git", "-c", "-C", "commit"}, "/cwd"},
		{"-c then -C", []string{"git", "-c", "core.x=1", "-C", "/o", "commit"}, "/o"},
		{"other flags", []string{"git", "--no-pager", "-C", "/o", "commit"}, "/o"},
		{"-C of the subcommand is not git's", []string{"git", "commit", "-C", "HEAD", "-m", "x"}, "/cwd"},
		{"-C of the subcommand after git's", []string{"git", "-C", "/o", "commit", "-C", "HEAD"}, "/o"},
		{"-C without a value", []string{"git", "-C"}, "/cwd"},
		{"-c without a value", []string{"git", "-c"}, "/cwd"},
		{"no subcommand", []string{"git"}, "/cwd"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := gitDir(domain.Invocation{Words: tt.words}, "/cwd"); got != tt.want {
				t.Errorf("gitDir = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGitSub(t *testing.T) {
	tests := []struct {
		words []string
		subs  []string
		want  bool
	}{
		{[]string{"git", "commit"}, []string{"commit"}, true},
		{[]string{"git", "-C", "commit", "push"}, []string{"commit"}, false},
		{[]string{"git", "-C", "d", "commit"}, []string{"commit"}, true},
		{[]string{"git", "push"}, []string{"commit", "push"}, true},
		{[]string{"git", "status"}, []string{"commit"}, false},
		{[]string{"git"}, []string{"commit"}, false},
		{[]string{"gitk", "commit"}, []string{"commit"}, false},
		{nil, []string{"commit"}, false},
	}
	for _, tt := range tests {
		if got := gitSub(domain.Invocation{Words: tt.words}, tt.subs...); got != tt.want {
			t.Errorf("gitSub(%v, %v) = %v, want %v", tt.words, tt.subs, got, tt.want)
		}
	}
}
