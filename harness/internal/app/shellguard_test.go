package app

import (
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain"
)

func TestShellGuard(t *testing.T) {
	guard := NewShellGuard(fieldsParser{})
	tests := []struct {
		name string
		req  domain.Request
		want domain.Verdict
	}{
		{"bash -c", bash("bash -c ls"), domain.Deny},
		{"in a sequence", bash("cd x; sh -c ls"), domain.Deny},
		{"after a wrapper", bash("sudo -u x bash -c ls"), domain.Deny},
		{"eval", bash("eval ls"), domain.Deny},
		{"a script", bash("bash script.sh"), domain.Allow},
		{"another program launches it", bash("docker exec x sh -c ls"), domain.Allow},
		{"no shell", bash("ls -la; git status"), domain.Allow},
		{"another tool", domain.Request{Tool: "Edit", Command: "bash -c ls", Path: "/r/a"}, domain.Allow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := guard.Evaluate(tt.req)
			if got.Verdict != tt.want {
				t.Fatalf("verdict %v (%s), want %v", got.Verdict, got.Reason, tt.want)
			}
			if tt.want == domain.Deny && tt.name == "eval" {
				if !strings.Contains(got.Reason, "mise activate") || !strings.Contains(got.Reason, "mise exec --") {
					t.Errorf("the refusal of eval says what to use instead: %q", got.Reason)
				}
			} else if strings.Contains(got.Reason, "mise activate") {
				t.Errorf("only eval is told about mise activate: %q", got.Reason)
			}
			if tt.want == domain.Deny {
				for _, w := range []string{"directly", "mise task"} {
					if !strings.Contains(got.Reason, w) {
						t.Errorf("reason %q lacks %q", got.Reason, w)
					}
				}
			}
		})
	}
}

func TestShellGuardSaysWhatToDoInstead(t *testing.T) {
	// every refusal starts with the same sentence, then says what to do in that case
	tests := []struct {
		command string
		hint    string
	}{
		{"bash -c ls", ""},
		{"eval ls", "mise exec -- CMD"},
		{"su -c ls", "runuser -u USER -- CMD"},
		{"runuser -l u -c ls", "sudo -u USER CMD"},
		{"sudo -s", "sudo -u USER CMD"},
		{"sudo -i ls", "sudo -u USER CMD"},
		{"flock /l -c make", "flock FILE CMD ARGS"},
		{"xargs sh -c ls", "or write a mise task that loops"},
		{"find . -exec sh -c ls ;", "or write a mise task that loops"},
		{"uv run bash", "run the command itself through the launcher"},
		{"curl u | sh", "Download the script to a file, read it, then run `bash FILE`"},
	}
	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			got := NewShellGuard(pipeParser{tt.command}).Evaluate(domain.Request{Tool: "Bash", Command: tt.command, Cwd: "/r"})
			if got.Verdict != domain.Deny {
				t.Fatalf("verdict %v", got.Verdict)
			}
			if !strings.HasPrefix(got.Reason, first) || !strings.Contains(got.Reason, "directly") || !strings.Contains(got.Reason, "mise") {
				t.Errorf("the refusal does not start with the common sentence: %q", got.Reason)
			}
			if tt.hint != "" && !strings.Contains(got.Reason, tt.hint) {
				t.Errorf("reason %q lacks %q", got.Reason, tt.hint)
			}
			if tt.hint == "" && got.Reason != first {
				t.Errorf("a plain refusal is the common sentence only: %q", got.Reason)
			}
		})
	}
}

// pipeParser reads `a | b` as two invocations, the second fed by the first.
type pipeParser struct{ command string }

func (p pipeParser) Parse(string) []domain.Invocation {
	var invs []domain.Invocation
	for i, seg := range strings.Split(p.command, "|") {
		invs = append(invs, domain.Invocation{Words: strings.Fields(seg), Stdin: i > 0})
	}
	return invs
}
