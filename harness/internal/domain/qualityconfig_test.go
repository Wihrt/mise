package domain

import "testing"

func TestQualityConfigMatches(t *testing.T) {
	for _, f := range []string{
		".golangci.yml", ".golangci.yaml", ".golangci.toml", "ruff.toml", ".ruff.toml", "pyproject.toml",
		".pre-commit-config.yaml", "mise.toml", ".mise.toml", ".gitlab-ci.yml", "renovate.json",
		"renovate.json5", ".coveragerc", ".gremlins.yaml", "stack.toml", "mise.local.toml", ".renovaterc",
		".renovaterc.json", "mise-tasks/lint/shellcheck", "mise-tasks/test/go", "mise-tasks/mutation",
		"mise-tasks/mutation-go", "mise-tasks/mutation/go", ".github/workflows/ci.yml", ".gitlab/ci/build.yml",
	} {
		for _, p := range []string{f, "/home/u/repo/" + f, "/home/u/repo/.claude/worktrees/x/" + f, "svc/api/" + f} {
			if !QualityConfig(p) {
				t.Errorf("QualityConfig(%q) = false, want true", p)
			}
		}
	}
}

func TestQualityConfigMatchesByNameNotSubstring(t *testing.T) {
	for _, p := range []string{
		"mise.toml.bak", "my-mise.toml", "docs/mise.md", "harness/go.mod", "lint/x.go", "mutation",
		"src/mutation.go", "mise-tasks/build/x", "mise-tasks/linting/x", "x-mise-tasks/lint/y", "a.github/workflows/y",
		"pre-mise-tasks/mutation", "main.go",
	} {
		if QualityConfig(p) {
			t.Errorf("QualityConfig(%q) = true, want false", p)
		}
	}
}
