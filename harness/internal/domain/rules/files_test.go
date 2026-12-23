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
		"mise/config.toml", "a/mise/config.ci.toml", "mise/conf.d/a.toml", "mise/conf.d/sub/x", "mise/tasks/build", "a/mise/tasks/go/test",
		".miserc.toml", "a/.miserc.toml", ".config/miserc.toml",
		// a file or a symlink that takes the place of a directory
		"mise", "a/mise", ".config", "a/.config", "mise/conf.d", "mise/tasks",
		"mise.ci.lock", "mise.local.lock", ".mise.lock", ".mise.ci.lock", ".env", "a/.env",
		"prek.toml", ".pre-commit-config.yml", ".prekignore", "zizmor.yml", "zizmor.yaml", "shellcheckrc", ".mypy.ini",
		".coveragerc.toml", ".pytest.ini", "pytest.toml", ".pytest.toml", "pyrightconfig.json",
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
		"harness/internal/adapters/mise/config.go", "mise/config.go", "mise/runner.go", "mise/sub/config.toml", "mise/settings.toml",
		"miserc.toml", "a/miserc.toml", "a/conf.d/x.toml", "a/tasks/x", "premise/config.toml", ".config/other", "mise.d",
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
	for _, p := range []string{
		"mise.toml", ".mise.toml", "a/mise.ci.toml", ".mise.local.toml",
		"mise/config.toml", "a/mise/config.ci.toml", "mise/conf.d/a.toml",
		".mise/config.toml", ".mise/config.ci.toml", ".mise/conf.d/a.toml",
		".config/mise.toml", ".config/mise.ci.toml", ".config/mise/config.toml", ".config/mise/config.ci.toml",
		"a/.config/mise/conf.d/a.toml", ".config/mise/mise.toml", ".config/mise/mise-ci.toml",
	} {
		if !IsMiseConfig(p) {
			t.Errorf("%s is a mise configuration", p)
		}
	}
	for _, p := range []string{
		"mise.lock", ".tool-versions", "mise-tasks/check", "stack.toml", "mise", ".config",
		"mise/settings.toml", "mise/tasks/a.toml", "mise/conf.d/a.sh", "mise/conf.d/sub/a.toml", "mise/mise-ci.toml",
		".config/miserc.toml", ".miserc.toml", ".config/mise/miserc.toml",
	} {
		if IsMiseConfig(p) {
			t.Errorf("%s is not a mise configuration", p)
		}
	}
}
