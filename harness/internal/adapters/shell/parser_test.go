package shell

import (
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain"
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

func TestParseStdin(t *testing.T) {
	tests := []struct {
		command string
		want    []string
	}{
		{"bash script.sh", []string{"bash:false"}},
		{"echo x | bash", []string{"echo:false", "bash:true"}},
		{"curl u | sh -s", []string{"curl:false", "sh:true"}},
		{"a | b | c", []string{"a:false", "b:true", "c:true"}},
		{"a |& b", []string{"a:false", "b:true"}},
		{"bash < f", []string{"bash:true"}},
		{"bash 0< f", []string{"bash:true"}},
		{"bash 3< f", []string{"bash:false"}},
		{"bash > out", []string{"bash:false"}},
		{"bash <<EOF\nls\nEOF", []string{"bash:true"}},
		{"bash <<-EOF\nls\nEOF", []string{"bash:true"}},
		{"bash <<< 'ls'", []string{"bash:true"}},
		{"a; b", []string{"a:false", "b:false"}},
		{"a && b | c", []string{"a:false", "b:false", "c:true"}},
	}
	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			var got []string
			for _, inv := range NewParser().Parse(tt.command) {
				got = append(got, inv.Name()+":"+strconv.FormatBool(inv.Stdin))
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("stdin = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseEnv(t *testing.T) {
	got := NewParser().Parse(`SKIP=a HUSKY="0 1" X= git push`)
	if len(got) != 1 || !slices.Equal(got[0].Env, []string{"SKIP=a", "HUSKY=0 1", "X="}) || !slices.Equal(got[0].Words, []string{"git", "push"}) {
		t.Fatalf("got %+v", got)
	}
}

func TestParseWrites(t *testing.T) {
	tests := []struct {
		command string
		want    []string
	}{
		{"echo x > a", []string{"a"}},
		{"echo x >> a", []string{"a"}},
		{"echo x >| a", []string{"a"}},
		{"echo x &> a", []string{"a"}},
		{"echo x &>> a", []string{"a"}},
		{"echo x <> a", []string{"a"}},
		{"echo x > a 2> b", []string{"a", "b"}},
		{"cat < a", nil},
		{"echo x", nil},
	}
	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			got := NewParser().Parse(tt.command)[0].Writes
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("writes = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseReadsShellString(t *testing.T) {
	tests := []struct {
		name    string
		command string
		want    []string // each invocation as words@scope, a * after the words when its string was read
		read    bool
	}{
		{"literal", `bash -c 'go test ./...'`, []string{"bash -c go test ./...*@", "go test ./...@1"}, true},
		{"two commands", `sh -c 'a && b'`, []string{"sh -c a && b*@", "a@1", "b@1"}, true},
		{"backslash in double quotes", `bash -c "g\h pr merge 12"`, []string{`bash -c g\h pr merge 12@`}, false},
		{"backslash in single quotes", `bash -c 'g\h pr merge 12'`, []string{`bash -c g\h pr merge 12@`}, false},
		{"backslash in a variable", `CMD='g\h pr merge 12'; bash -c "$CMD"`, []string{`bash -c $CMD@`}, false},
		{"variable", `CMD='gh pr merge 12'; bash -c "$CMD"`, []string{"bash -c $CMD*@", "gh pr merge 12@1"}, true},
		{"bare variable", `CMD='ls'; bash -c $CMD`, []string{"bash -c $CMD*@", "ls@1"}, true},
		{"two assignments", `CMD=a; CMD=b; bash -c "$CMD"`, []string{"bash -c $CMD@"}, false},
		{"computed", `CMD="$(cat f)"; bash -c "$CMD"`, []string{"cat f@1", "bash -c $CMD@"}, false},
		{"unset", `bash -c "$CMD"`, []string{"bash -c $CMD@"}, false},
		{"expansion in literal", `bash -c "echo $HOME"`, []string{"bash -c echo $HOME@"}, false},
		{"scope", `bash -c 'cd /clone && git commit -m x'`, []string{"bash -c cd /clone && git commit -m x*@", "cd /clone@1", "git commit -m x@1"}, true},
		{"nested", `bash -c 'bash -c "gh pr merge 1"'`, []string{`bash -c bash -c "gh pr merge 1"*@`, `bash -c gh pr merge 1*@1`, "gh pr merge 1@1.1"}, true},
		{"glued", `bash -lc 'go test'`, []string{"bash -lc go test*@", "go test@1"}, true},
		{"double dash", `bash -c -- 'go test'`, []string{"bash -c -- go test*@", "go test@1"}, true},
		{"other scope", `CMD='a'; (CMD='b'); bash -c "$CMD"`, []string{"bash -c $CMD@"}, false},
		{"assigned in a subshell", `(CMD='a'); bash -c "$CMD"`, []string{"bash -c $CMD@"}, false},
		{"export", `export CMD='go test'; bash -c "$CMD"`, []string{"bash -c $CMD@"}, false},
		{"prefix", `CMD='x' bash -c "$CMD"`, []string{"bash -c $CMD@"}, false},
		{"appended", `CMD+='x'; bash -c "$CMD"`, []string{"bash -c $CMD@"}, false},
		{"arguments after the string", `bash -c '$1 pr merge 1' x gh`, []string{"bash -c $1 pr merge 1 x gh@"}, false},
		{"arguments of the string", `bash -c '"$@"' x gh pr merge 1`, []string{`bash -c "$@" x gh pr merge 1@`}, false},
		{"zero after the string", `bash -c 'exec "$0" pr merge' gh`, []string{`bash -c exec "$0" pr merge gh@`}, false},
		{"variable read", `CMD='echo hi'; read CMD; bash -c "$CMD"`, []string{"read CMD@", "bash -c $CMD@"}, false},
		{"variable declared", `CMD='echo hi'; declare CMD='gh pr merge 1'; bash -c "$CMD"`, []string{"bash -c $CMD@"}, false},
		{"variable looped", `CMD='echo hi'; for CMD in 'gh pr merge 1'; do bash -c "$CMD"; done`, []string{"bash -c $CMD@"}, false},
		{"variable printf", `CMD='echo hi'; printf -v CMD 'gh pr merge 1'; bash -c "$CMD"`, []string{"printf -v CMD gh pr merge 1@", "bash -c $CMD@"}, false},
		{"variable echoed", `CMD='go test'; echo "$CMD"; bash -c "$CMD"`, []string{"echo $CMD@", "bash -c $CMD@"}, false},
		{"plain variable", `CMD='go test ./...'; bash -c "$CMD"`, []string{"bash -c $CMD*@", "go test ./...@1"}, true},
		{"behind a launcher", `env bash -c 'ls'`, []string{"env bash -c ls@"}, false},
		{"in a subshell", `(bash -c 'ls'); (bash -c 'pwd')`, []string{"bash -c ls*@1", "ls@1.2", "bash -c pwd*@3", "pwd@3.4"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, inv := range NewParser().Parse(tt.command) {
				got = append(got, strings.Join(inv.Words, " ")+map[bool]string{true: "*", false: ""}[inv.StringRead]+"@"+inv.Scope)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("Parse(%q) = %q, want %q", tt.command, got, tt.want)
			}
		})
	}
}

func TestParseStopsReadingAtMaxDepth(t *testing.T) {
	last := parse("bash -c 'ls'", domain.MaxDepth-1)
	if len(last) != 2 || !last[0].StringRead {
		t.Errorf("the string of the last level is read: %v", last)
	}
	deeper := parse("bash -c 'ls'", domain.MaxDepth)
	if len(deeper) != 1 || deeper[0].StringRead {
		t.Errorf("a string past the bound is not read: %v", deeper)
	}
}

func TestParseKeepsTheTimeKeyword(t *testing.T) {
	got := NewParser().Parse(`time bash -c 'ls'`)
	if len(got) != 1 || !slices.Equal(got[0].Words, []string{"time", "bash", "-c", "ls"}) || got[0].StringRead {
		t.Errorf("Parse = %v, want the time launcher kept and its string unread", got)
	}
}

func TestParseReadsOneLevelPerCall(t *testing.T) {
	got := parse(`bash -c 'bash -c ls'`, domain.MaxDepth-1)
	if len(got) != 2 || !got[0].StringRead || got[1].StringRead {
		t.Errorf("only the string of the last level is read: %v", got)
	}
}
