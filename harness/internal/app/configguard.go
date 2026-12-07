package app

import "github.com/Wihrt/mise/harness/internal/domain"

// ConfigGuard hands every write on a quality configuration file to the user.
type ConfigGuard struct{}

// NewConfigGuard builds the policy.
func NewConfigGuard() *ConfigGuard { return &ConfigGuard{} }

// Evaluate implements Policy.
func (g *ConfigGuard) Evaluate(req domain.Request) domain.Decision {
	if req.EditsFile() && domain.QualityConfig(req.Path) {
		return domain.Asked(req.Path + " is a quality configuration file (lint, tests, mutation, CI, Renovate): confirm the change was asked for.")
	}
	return domain.Allowed()
}
