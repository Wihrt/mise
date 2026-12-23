package rules

import (
	"path"
	"slices"
	"strings"
)

// miseConfigs are the names of the TOML configuration of mise.
var miseConfigs = []string{"mise.toml", ".mise.toml", "mise.*.toml", ".mise.*.toml"}

// controlNames are the names of the control files, at any depth.
var controlNames = append([]string{
	".tool-versions", "mise.lock",
	"stack.toml", "COVERAGE.md",
	".gitlab-ci.yml",
	".pre-commit-config.yaml", ".golangci.*", ".gremlins.*", "typos.toml", "_typos.toml", ".typos.toml",
	".editorconfig", ".editorconfig-checker.json", ".ecrc", ".shellcheckrc", ".gitleaks.toml", ".gitleaksignore",
	".yamllint*", "cog.toml", "ruff.toml", ".ruff.toml", "mypy.ini", ".coveragerc", "setup.cfg", "tox.ini", "pytest.ini",
}, miseConfigs...)

// controlDirs are the directories whose whole content is a rule, at any depth.
var controlDirs = []string{"mise-tasks", ".mise-tasks", ".mise", ".config/mise", ".github", ".gitlab"}

// IsMiseConfig tells whether a file is a mise configuration, whose [tools] are judged one by one.
func IsMiseConfig(file string) bool { return Matches(miseConfigs, path.Base(file)) }

// IsControlFile tells whether a file decides how a merge request is judged. extra are the patterns the repository
// adds, matched against the whole path. pyproject.toml depends on its content: see ToolTableChanged.
func IsControlFile(file string, extra []string) bool {
	return Matches(controlNames, path.Base(file)) || inControlDir(file) || Matches(extra, file)
}

// inControlDir also holds for the directory itself: a file or a symlink that takes its place.
func inControlDir(file string) bool {
	whole := "/" + file + "/"
	return slices.ContainsFunc(controlDirs, func(dir string) bool { return strings.Contains(whole, "/"+dir+"/") })
}

// Matches tells whether one of the patterns of path.Match covers the name. The caller has checked the patterns.
func Matches(patterns []string, name string) bool {
	return slices.ContainsFunc(patterns, func(pattern string) bool {
		ok, _ := path.Match(pattern, name)
		return ok
	})
}
