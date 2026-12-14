package evidence

import (
	"path"
	"reflect"
	"regexp"
	"strings"
)

// FileChange is a file the merge request touches: its contents at the base and at HEAD, empty when it does not exist
// there.
type FileChange struct {
	Path          string
	Deleted       bool
	Before, After string
}

var (
	checkTasksLine = regexp.MustCompile(`(?m)^\s*CHECK_TASKS\s*=.*$`)
	sourcesLine    = regexp.MustCompile(`(?m)^.*#MISE sources=.*$`)
)

// RuleChanges names what the changes do to the rule the pass judges: the tasks it runs, their sources, the exceptions,
// the hooks, the CI and the deleted tests. They are shown to the reviewer, never refused.
func RuleChanges(changes []FileChange) []Finding {
	var out []Finding
	add := func(subject, file string) {
		out = append(out, Finding{Kind: RuleChanged, Subject: subject, Detail: file})
	}
	for _, c := range changes {
		p := c.Path
		if (p == "mise.toml" || p == ".config/mise.toml") && differ(checkTasksLine, c) {
			add("CHECK_TASKS", p)
		}
		if strings.HasPrefix(p, "mise-tasks/") && differ(sourcesLine, c) {
			add("sources", p)
		}
		if p == "stack.toml" && !reflect.DeepEqual(exceptionsTable(c.Before), exceptionsTable(c.After)) {
			add("exceptions", p)
		}
		if p == "COVERAGE.md" || strings.HasPrefix(p, "mise-tasks/mutation/") {
			add("exceptions", p)
		}
		if p == ".pre-commit-config.yaml" {
			add("hooks", p)
		}
		if strings.HasPrefix(p, ".github/workflows/") || p == ".gitlab-ci.yml" {
			add("ci", p)
		}
		if c.Deleted && isTest(p) {
			add("test", p)
		}
	}
	return out
}

// differ says whether the lines the pattern picks are not the same before and after.
func differ(re *regexp.Regexp, c FileChange) bool {
	return !reflect.DeepEqual(re.FindAllString(c.Before, -1), re.FindAllString(c.After, -1))
}

// exceptionsTable is the lines of the [exceptions] tables of a stack.toml, comments and blank lines left out.
func exceptionsTable(stack string) []string {
	var lines []string
	in := false
	for _, l := range strings.Split(stack, "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") {
			in = l == "[exceptions]" || strings.HasPrefix(l, "[exceptions.")
		}
		if in && l != "" && !strings.HasPrefix(l, "#") {
			lines = append(lines, l)
		}
	}
	return lines
}

func isTest(file string) bool {
	base := path.Base(file)
	return strings.HasSuffix(base, "_test.go") || strings.HasSuffix(base, ".bats") ||
		strings.HasPrefix(base, "test_") || strings.HasPrefix(file, "tests/") || strings.Contains(file, "/tests/")
}
