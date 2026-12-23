package rules

import (
	"path"
	"slices"
	"strings"
)

// miseConfigs are the TOML configurations of mise, as the last segments of a path.
var miseConfigs = []string{
	"mise.toml", ".mise.toml", "mise.*.toml", ".mise.*.toml",
	"mise/config.toml", "mise/config.*.toml", "mise/conf.d/*.toml",
	".mise/config*.toml", ".mise/conf.d/*.toml",
	".config/mise/config*.toml", ".config/mise/mise*.toml",
}

// miserc select the environment mise loads: they declare no tool.
var miserc = []string{".miserc.toml", "miserc.toml"}

// controlFiles are the control files, as the last segments of a path, at any depth.
var controlFiles = append([]string{
	".tool-versions", "mise.lock", "mise.*.lock", ".mise.lock", ".mise.*.lock", ".env", ".miserc.toml", ".config/miserc.toml",
	// a file or a symlink that takes the place of the directory
	"mise", ".config",
	"stack.toml", "COVERAGE.md",
	".gitlab-ci.yml",
	".pre-commit-config.yaml", ".pre-commit-config.yml", "prek.toml", ".prekignore",
	"zizmor.yml", "zizmor.yaml", "shellcheckrc", ".mypy.ini", ".coveragerc.toml", ".pytest.ini", "pytest.toml", ".pytest.toml",
	"pyrightconfig.json",
	".golangci.*", ".gremlins.*", "typos.toml", "_typos.toml", ".typos.toml",
	".editorconfig", ".editorconfig-checker.json", ".ecrc", ".shellcheckrc", ".gitleaks.toml", ".gitleaksignore",
	".yamllint*", "cog.toml", "ruff.toml", ".ruff.toml", "mypy.ini", ".coveragerc", "setup.cfg", "tox.ini", "pytest.ini",
}, miseConfigs...)

// controlDirs are the directories whose whole content is a rule, at any depth.
var controlDirs = []string{"mise-tasks", ".mise-tasks", ".mise", ".config/mise", "mise/conf.d", "mise/tasks", ".github", ".gitlab"}

// IsMiseConfig tells whether a file is a mise configuration, whose [tools] are judged one by one.
func IsMiseConfig(file string) bool {
	return endsWith(miseConfigs, file) && !Matches(miserc, path.Base(file))
}

// IsControlFile tells whether a file decides how a merge request is judged. extra are the patterns the repository
// adds, matched against the whole path. pyproject.toml depends on its content: see ToolTableChanged.
func IsControlFile(file string, extra []string) bool {
	return endsWith(controlFiles, file) || inControlDir(file) || Matches(extra, file)
}

// endsWith matches each pattern against as many last segments of the path as the pattern has.
func endsWith(patterns []string, file string) bool {
	segments := strings.Split(file, "/")
	return slices.ContainsFunc(patterns, func(pattern string) bool {
		first := max(0, len(segments)-strings.Count(pattern, "/")-1)
		return Matches([]string{pattern}, strings.Join(segments[first:], "/"))
	})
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
