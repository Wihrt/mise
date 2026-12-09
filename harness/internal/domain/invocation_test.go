package domain

import (
	"slices"
	"testing"
)

func words(w ...string) Invocation { return Invocation{Words: w} }

func TestUnwrap(t *testing.T) {
	tests := []struct {
		name string
		in   Invocation
		want []string
	}{
		{"plain", words("git", "push"), []string{"git", "push"}},
		{"assignment", words("NO_PROXY=x", "kubectl", "get"), []string{"kubectl", "get"}},
		{"wrappers", words("sudo", "env", "A=b", "helm", "upgrade"), []string{"helm", "upgrade"}},
		{"empty", words(), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.in.Unwrap().Words; !slices.Equal(got, tt.want) {
				t.Errorf("Unwrap() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestOperands(t *testing.T) {
	tests := []struct {
		name       string
		in         Invocation
		valueFlags []string
		want       []string
	}{
		{"flag with its value", words("kubectl", "--context", "prod", "-n", "app", "delete", "pod"), []string{"--context", "-n"}, []string{"delete", "pod"}},
		{"flag carrying its value", words("kubectl", "--context=prod", "get", "pods"), []string{"--context"}, []string{"get", "pods"}},
		{"unknown flag takes no value", words("git", "push", "-u", "origin", "feat"), []string{"-c", "-C"}, []string{"push", "origin", "feat"}},
		{"value flag at the end", words("git", "-C"), []string{"-C"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.in.Operands(tt.valueFlags...); !slices.Equal(got, tt.want) {
				t.Errorf("Operands() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFlagValue(t *testing.T) {
	tests := []struct {
		name string
		in   Invocation
		want string
	}{
		{"separate word", words("helm", "--kube-context", "kind-dev", "uninstall"), "kind-dev"},
		{"joined", words("kubectl", "--context=prod", "apply"), "prod"},
		{"absent", words("kubectl", "apply"), ""},
		{"flag without value", words("kubectl", "--context"), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.in.FlagValue("--context", "--kube-context"); got != tt.want {
				t.Errorf("FlagValue() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFlagValuesCollectsEveryForm(t *testing.T) {
	inv := words("gh", "api", "x", "-f", "a=1", "--field=b=2", "-Xput", "-F", "c=3")
	if got, want := inv.FlagValues("-f", "--field", "-F"), []string{"a=1", "b=2", "c=3"}; !slices.Equal(got, want) {
		t.Errorf("FlagValues(-f --field -F) = %q, want %q", got, want)
	}
	if got, want := inv.FlagValues("-X"), []string{"put"}; !slices.Equal(got, want) {
		t.Errorf("FlagValues(-X) = %q, want %q", got, want)
	}
	if got := inv.FlagValues("--method"); got != nil {
		t.Errorf("FlagValues(--method) = %q, want nil", got)
	}
}

func TestFlagValuesLongNameTakesNoGluedForm(t *testing.T) {
	inv := words("gh", "api", "--methodput", "-X")
	if got := inv.FlagValues("--method", "-X"); got != nil {
		t.Errorf("FlagValues = %q, want nil", got)
	}
}

func TestAssignments(t *testing.T) {
	tests := []struct {
		name string
		inv  Invocation
		want []string
	}{
		{"before the program", words("FOO=1", "git", "x"), []string{"FOO=1"}},
		{"given to env", words("env", "A=1", "B=2", "git"), []string{"A=1", "B=2"}},
		{"given to sudo", words("sudo", "SKIP=x", "git"), []string{"SKIP=x"}},
		{"from the shell line", Invocation{Words: []string{"env", "B=2", "git"}, Env: []string{"A=1"}}, []string{"A=1", "B=2"}},
		{"none", words("git", "x"), nil},
		{"an argument is not one", words("git", "commit", "-m", "A=1"), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.inv.Assignments(); !slices.Equal(got, tt.want) {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}
