package domain

import (
	"path"
	"path/filepath"
	"slices"
	"strings"
)

var (
	// qualityNames are the files whose base name marks a quality configuration.
	qualityNames = []string{
		".golangci.yml", ".golangci.yaml", ".golangci.toml", "ruff.toml", ".ruff.toml",
		"pyproject.toml", ".pre-commit-config.yaml", "mise.toml", ".mise.toml", ".gitlab-ci.yml",
		"renovate.json", "renovate.json5", ".coveragerc", ".gremlins.yaml", "stack.toml",
	}
	// qualityDirs are the directories whose every file is a quality configuration.
	qualityDirs = []string{"mise-tasks/lint/", "mise-tasks/test/", "mise-tasks/mutation/", ".github/workflows/", ".gitlab/ci/"}
)

// QualityConfig reports whether a path is a lint, test, mutation, CI or Renovate configuration.
func QualityConfig(p string) bool {
	p = filepath.ToSlash(p)
	base := path.Base(p)
	if slices.Contains(qualityNames, base) || strings.HasPrefix(base, ".renovaterc") {
		return true
	}
	if ok, _ := path.Match("mise.*.toml", base); ok {
		return true
	}
	rooted := "/" + p
	if strings.HasPrefix(base, "mutation") && strings.Contains(rooted, "/mise-tasks/") {
		return true
	}
	return slices.ContainsFunc(qualityDirs, func(d string) bool { return strings.Contains(rooted, "/"+d) })
}
