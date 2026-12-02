package tooling

import (
	"regexp"
	"strings"
)

// shellTools are the tools that lint the task files.
var shellTools = []string{"shellcheck", "shfmt"}

// Shell: when the repository has task files under mise-tasks/, shellcheck and shfmt are pinned to an
// exact version and a hook that runs by itself reaches a task whose file names each of them. The audit
// runs neither tool: it checks that they are wired. A monorepo is judged at the root, like the hooks
// and prek rows, but over the task files of the whole repository, so a service's scripts are not left out.
//
// A repository without task files has no such requirement: it gets no row.
func Shell(tools []Tool, tasks map[string]Task, hooks []Hook, tracked []string) (Line, bool) {
	if !hasTaskFiles(tracked) {
		return Line{}, false
	}
	reached := Reached("", tasks, hooks)
	var problems []string
	for _, tool := range shellTools {
		if p := unpinned(tools, tool); p != "" {
			problems = append(problems, p)
		} else if !runsTool(tasks, reached, tool) {
			problems = append(problems, "no hook runs a task that runs "+tool)
		}
	}
	return verdict("shell", problems), true
}

// hasTaskFiles tells whether git tracks a file under a mise-tasks folder.
func hasTaskFiles(tracked []string) bool {
	for _, f := range tracked {
		if strings.HasPrefix(f, "mise-tasks/") || strings.Contains(f, "/mise-tasks/") {
			return true
		}
	}
	return false
}

// unpinned is what is wrong with the tool in [tools], "" when it is pinned to an exact version.
func unpinned(tools []Tool, name string) string {
	found := false
	for _, t := range tools {
		if t.Name == name || strings.HasSuffix(t.Name, "/"+name) || strings.HasSuffix(t.Name, ":"+name) {
			found = true
			if exact(t) {
				return ""
			}
		}
	}
	if found {
		return name + " is not pinned to an exact version"
	}
	return name + " is not in [tools]"
}

// runsTool tells whether a reached task has a file that names the tool.
func runsTool(tasks map[string]Task, reached map[string]bool, tool string) bool {
	word := regexp.MustCompile(`(^|[^\w-])` + regexp.QuoteMeta(tool) + `($|[^\w-])`)
	for name := range reached {
		for _, line := range strings.Split(tasks[name].Body, "\n") {
			if !strings.HasPrefix(strings.TrimSpace(line), "#") && word.MatchString(line) {
				return true
			}
		}
	}
	return false
}
