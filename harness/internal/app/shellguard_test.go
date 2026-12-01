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
