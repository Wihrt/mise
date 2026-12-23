package rules

import "testing"

func TestIsControlFile(t *testing.T) {
	control := []string{
		// mise
		"mise.toml", ".mise.toml", "mise.ci.toml", ".mise.local.toml", ".tool-versions", "mise.lock",
		"mise-tasks/check", ".mise-tasks/lint", ".mise/config.toml", ".config/mise/conf.d/a.toml", ".config/mise.toml", ".config/mise.ci.toml",
		"services/api/mise.toml", "services/api/mise-tasks/test/go",
		// a directory replaced by a file or a symlink
		"mise-tasks", "services/.config/mise",
		// qg
		"stack.toml", "COVERAGE.md",
		// forge
		".github/workflows/ci.yml", ".gitlab-ci.yml", ".gitlab/ci/test.yml",
		// tools
		".pre-commit-config.yaml", ".golangci.yml", "harness/.golangci.toml", ".gremlins.yaml", "typos.toml", "_typos.toml", ".typos.toml",
		".editorconfig", ".editorconfig-checker.json", ".ecrc", ".shellcheckrc", ".gitleaks.toml", ".gitleaksignore", ".yamllint",
		".yamllint.yaml", "cog.toml", "ruff.toml", ".ruff.toml", "mypy.ini", ".coveragerc", "setup.cfg", "tox.ini", "pytest.ini",
	}
	for _, p := range control {
		if !IsControlFile(p, nil) {
			t.Errorf("%s is a control file", p)
		}
	}
	for _, p := range []string{
		"internal/mise.go", "docs/mise-tasks.md", "config/mise/a.toml", "pyproject.toml", "add.go", "golangci.yml", "github/ci.yml",
	} {
		if IsControlFile(p, nil) {
			t.Errorf("%s is not a control file", p)
		}
	}
}

func TestIsControlFileExtraPatterns(t *testing.T) {
	extra := []string{"Makefile", "ci/*.sh"}
	for p, want := range map[string]bool{"Makefile": true, "ci/run.sh": true, "sub/Makefile": false, "ci/a/run.sh": false} {
		if got := IsControlFile(p, extra); got != want {
			t.Errorf("IsControlFile(%s) = %v, want %v", p, got, want)
		}
	}
}

func TestIsMiseConfig(t *testing.T) {
	for p, want := range map[string]bool{
		"mise.toml": true, ".mise.toml": true, "a/mise.ci.toml": true, ".mise.local.toml": true,
		"mise.lock": false, ".tool-versions": false, "mise-tasks/check": false, "stack.toml": false,
	} {
		if got := IsMiseConfig(p); got != want {
			t.Errorf("IsMiseConfig(%s) = %v, want %v", p, got, want)
		}
	}
}
