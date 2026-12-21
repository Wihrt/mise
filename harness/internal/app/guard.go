package app

import "github.com/Wihrt/mise/harness/internal/domain"

// Guard runs several policies on every request of a call and keeps the strongest answer.
type Guard struct{ policies []Policy }

// NewGuard builds a guard from policies, in the order they are asked.
func NewGuard(policies ...Policy) Guard { return Guard{policies: policies} }

// Evaluate returns the first deny, else the first ask, else allow; a hint counts as allow.
func (g Guard) Evaluate(reqs []domain.Request) domain.Decision {
	var ask *domain.Decision
	for _, req := range reqs {
		for _, p := range g.policies {
			d := p.Evaluate(req)
			switch d.Verdict {
			case domain.Deny:
				return d
			case domain.Ask:
				if ask == nil {
					ask = &d
				}
			}
		}
	}
	if ask != nil {
		return *ask
	}
	return domain.Allowed()
}
