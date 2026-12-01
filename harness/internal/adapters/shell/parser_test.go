package shell

import (
	"reflect"
	"slices"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name    string
		command string
		want    [][]string
	}{
		{"simple", "git push origin feat", [][]string{{"git", "push", "origin", "feat"}}},
		{"list and pipe", "helm template c | kubectl apply -f - && echo ok",
			[][]string{{"helm", "template", "c"}, {"kubectl", "apply", "-f", "-"}, {"echo", "ok"}}},
		{"quoted argument stays one word", `git commit -m "doc: kubectl delete is guarded"`,
			[][]string{{"git", "commit", "-m", "doc: kubectl delete is guarded"}}},
		{"command substitution is seen", `echo "$(kubectl delete pod x)"`,
			[][]string{{"echo", "$(kubectl delete pod x)"}, {"kubectl", "delete", "pod", "x"}}},
		{"subshell", "(cd /r && git merge feat)", [][]string{{"cd", "/r"}, {"git", "merge", "feat"}}},
		{"assignments are not words", "NO_PROXY=x kubectl get pods", [][]string{{"kubectl", "get", "pods"}}},
		{"unreadable line is cut on its separators", "git push 'origin ; gh pr merge", [][]string{{"git", "push", "'origin"}, {"gh", "pr", "merge"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NewParser().Parse(tt.command)
			if len(got) != len(tt.want) {
				t.Fatalf("Parse(%q) = %v, want %v", tt.command, got, tt.want)
			}
			for i := range got {
				if !slices.Equal(got[i].Words, tt.want[i]) {
					t.Errorf("invocation %d = %q, want %q", i, got[i].Words, tt.want[i])
				}
			}
		})
	}
}

func TestParseScopes(t *testing.T) {
	tests := []struct {
		command string
		want    []string
	}{
		{"cd a; git commit", []string{"cd@", "git@"}},
		{"(cd a); git commit", []string{"cd@1", "git@"}},
		{"(cd a && git commit)", []string{"cd@1", "git@1"}},
		{"echo $(cd a; ls)", []string{"echo@", "cd@1", "ls@1"}},
		{"(cd a; (cd b)); echo $(ls); git x", []string{"cd@1", "cd@1.2", "echo@", "ls@3", "git@"}},
		{"x <(cd a); y", []string{"x@", "cd@1", "y@"}},
	}
	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			var got []string
			for _, inv := range NewParser().Parse(tt.command) {
				got = append(got, inv.Name()+"@"+inv.Scope)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("scopes = %v, want %v", got, tt.want)
			}
		})
	}
}
