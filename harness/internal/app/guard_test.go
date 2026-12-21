package app

import (
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain"
)

type byTool map[string]domain.Decision

func (b byTool) Evaluate(req domain.Request) domain.Decision { return b[req.Path] }

func TestGuardEvaluate(t *testing.T) {
	ask := domain.Decision{Verdict: domain.Ask, Reason: "ask1"}
	ask2 := domain.Decision{Verdict: domain.Ask, Reason: "ask2"}
	hint := domain.Decision{Verdict: domain.Hint, Reason: "hint"}
	deny := domain.Denied("deny1")
	deny2 := domain.Denied("deny2")
	tests := []struct {
		name     string
		policies []Policy
		paths    []string
		want     domain.Decision
	}{
		{"no request", []Policy{byTool{"a": deny}}, nil, domain.Allowed()},
		{"hint is allow", []Policy{byTool{"a": hint}}, []string{"a"}, domain.Allowed()},
		{"first ask", []Policy{byTool{"a": ask}, byTool{"a": ask2}}, []string{"a"}, ask},
		{"deny over ask", []Policy{byTool{"a": ask}, byTool{"a": deny}}, []string{"a"}, deny},
		{"first deny", []Policy{byTool{"a": deny}, byTool{"a": deny2}}, []string{"a"}, deny},
		{"deny of a later request over ask", []Policy{byTool{"a": ask, "b": deny}}, []string{"a", "b"}, deny},
		{"first ask across requests", []Policy{byTool{"a": ask, "b": ask2}}, []string{"a", "b"}, ask},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var reqs []domain.Request
			for _, p := range tt.paths {
				reqs = append(reqs, domain.Request{Path: p})
			}
			if got := NewGuard(tt.policies...).Evaluate(reqs); got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
