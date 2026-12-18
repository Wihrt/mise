package app

import (
	"path/filepath"

	"github.com/Wihrt/mise/harness/internal/domain"
)

// Existence tells whether a file or a folder is on disk.
type Existence interface {
	Exists(path string) bool
}

// ConfigGuard hands every write on an existing quality configuration file to the user.
type ConfigGuard struct{ files Existence }

// NewConfigGuard builds the policy.
func NewConfigGuard(files Existence) *ConfigGuard { return &ConfigGuard{files: files} }

// Evaluate implements Policy.
func (g *ConfigGuard) Evaluate(req domain.Request) domain.Decision {
	if req.EditsFile() && domain.QualityConfig(req.Path) && g.files.Exists(onDisk(req)) {
		return domain.Asked(req.Path + " is a quality configuration file (lint, tests, mutation, CI, Renovate): confirm the change was asked for.")
	}
	return domain.Allowed()
}

func onDisk(req domain.Request) string {
	if filepath.IsAbs(req.Path) {
		return req.Path
	}
	return filepath.Join(req.Cwd, req.Path)
}
