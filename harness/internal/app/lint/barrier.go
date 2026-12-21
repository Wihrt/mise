package lint

import "github.com/Wihrt/mise/harness/internal/domain"

// Barrier reports the weaknesses of the declared policy read from file, one problem each.
func Barrier(file string, policy domain.Policy, home string) []domain.Problem {
	var out []domain.Problem
	for _, w := range policy.Weaknesses(home) {
		out = append(out, domain.Problem{File: file, Text: w})
	}
	return out
}
