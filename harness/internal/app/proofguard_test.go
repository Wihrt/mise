package app

import (
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain"
)

// redirParser reads "cmd words > target" as one invocation whose output is redirected to the target;
// a pipe cuts the line in two invocations.
type redirParser struct{}

func (redirParser) Parse(command string) []domain.Invocation {
	var invs []domain.Invocation
	for _, seg := range strings.Split(command, "|") {
		words := strings.Fields(seg)
		var inv domain.Invocation
		for i := 0; i < len(words); i++ {
			if words[i] == ">" || words[i] == ">>" {
				inv.Writes = append(inv.Writes, words[i+1])
				i++
				continue
			}
			inv.Words = append(inv.Words, words[i])
		}
		invs = append(invs, inv)
	}
	return invs
}

func TestProofGuard(t *testing.T) {
	tests := []struct {
		name string
		req  domain.Request
		want domain.Verdict
	}{
		{"write", domain.Request{Tool: "Write", Path: "/r/.tdd/check-proof.json"}, domain.Deny},
		{"edit", domain.Request{Tool: "Edit", Path: "/r/.tdd/check-proof.json"}, domain.Deny},
		{"write of another file", domain.Request{Tool: "Write", Path: "/r/.tdd/other.json"}, domain.Allow},
		{"redirection", domain.Request{Tool: "Bash", Command: "echo '{}' > .tdd/check-proof.json"}, domain.Deny},
		{"append", domain.Request{Tool: "Bash", Command: "echo x >> .tdd/check-proof.json"}, domain.Deny},
		{"tee", domain.Request{Tool: "Bash", Command: "echo x | tee .tdd/check-proof.json"}, domain.Deny},
		{"cp onto", domain.Request{Tool: "Bash", Command: "cp /tmp/p .tdd/check-proof.json"}, domain.Deny},
		{"cp from", domain.Request{Tool: "Bash", Command: "cp .tdd/check-proof.json /tmp/p"}, domain.Allow},
		{"mv", domain.Request{Tool: "Bash", Command: "mv /tmp/p .tdd/check-proof.json"}, domain.Deny},
		{"rm", domain.Request{Tool: "Bash", Command: "rm -f .tdd/check-proof.json"}, domain.Deny},
		{"cat", domain.Request{Tool: "Bash", Command: "cat .tdd/check-proof.json"}, domain.Allow},
		{"redirect elsewhere", domain.Request{Tool: "Bash", Command: "cat .tdd/check-proof.json > /tmp/out"}, domain.Allow},
		{"harness check run", domain.Request{Tool: "Bash", Command: "harness check run"}, domain.Allow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NewProofGuard(redirParser{}).Evaluate(tt.req)
			if got.Verdict != tt.want {
				t.Fatalf("verdict = %v, want %v (%s)", got.Verdict, tt.want, got.Reason)
			}
			if tt.want == domain.Deny && got.Reason != proofRefusal {
				t.Errorf("reason = %q", got.Reason)
			}
		})
	}
}
