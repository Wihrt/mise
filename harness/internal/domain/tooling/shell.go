package tooling

import (
	"regexp"
	"slices"
	"strings"
)

// shellTools are the tools that lint the task files, with the ids of their upstream hooks.
var shellTools = map[string][]string{
	"shellcheck": {"shellcheck"},
	"shfmt":      {"shfmt", "shfmt-src", "shfmt-docker"},
}

// shellToolNames are the tools in the order the row reports them.
var shellToolNames = []string{"shellcheck", "shfmt"}

// Shell: when a task of the folder is a file git tracks, each of shellcheck and shfmt is run by a hook of the
// folder's own prek configuration that runs by itself and selects the task files. Two ways serve a tool: a
// local hook that reaches, through `mise run <task>`, a task whose file names the tool (the tool must then be
// in [tools]), or an upstream hook whose id is the tool's (it brings its own binary: no pin required; the
// audit assumes it selects shell scripts, as the default types of its manifest are not read). The audit runs
// neither tool: it checks that they are wired, textually. A hook that selects at least one task file counts.
// Every folder of a monorepo is judged on its own tasks and hooks. The exact version of a pin is the business
// of the tools row.
//
// A folder without task files has no such requirement: it gets no row.
func Shell(tools []Tool, tasks map[string]Task, hooks []Hook, tracked []string, prekPresent bool) (Line, bool) {
	files := taskFiles(tasks, tracked)
	if len(files) == 0 {
		return Line{}, false
	}
	if !prekPresent {
		return verdict("shell", []string{"no prek configuration in this folder"}), true
	}
	var problems []string
	for _, tool := range shellToolNames {
		problems = append(problems, toolProblems(tool, tools, tasks, hooks, files)...)
	}
	return verdict("shell", problems), true
}

// toolProblems is what is wrong with the wiring of one tool: the hooks that would run it, then whether
// one of them runs by itself and selects the task files.
func toolProblems(tool string, tools []Tool, tasks map[string]Task, hooks []Hook, files []string) []string {
	var serving []Hook
	for _, h := range hooks {
		if serves(h, tool, tasks) {
			serving = append(serving, h)
		}
	}
	if len(serving) == 0 {
		return []string{"no hook runs " + tool + " (a local `mise run <task>` hook or the upstream hook " + tool + " is expected)"}
	}
	var problems []string
	for _, h := range serving {
		if !h.Runs() {
			problems = append(problems, "hook "+h.ID+" runs only on request")
			continue
		}
		selects, readable := h.Selection.selects(files)
		switch {
		case !readable:
			problems = append(problems, "the files pattern of hook "+h.ID+" cannot be read")
		case !selects:
			problems = append(problems, "hook "+h.ID+" does not select the task files")
		case h.upstream() || hasTool(tools, tool):
			return nil
		default:
			problems = append(problems, tool+" is not in [tools]")
		}
	}
	return problems
}

// serves tells whether the hook would run the tool: an upstream hook of its id, or a local `mise run` hook
// whose task, or one it composes, has a file that names the tool.
func serves(h Hook, tool string, tasks map[string]Task) bool {
	if h.upstream() {
		return slices.Contains(shellTools[tool], h.ID)
	}
	task, ok := HookTask(h)
	return ok && runsTool(tasks, reachFrom([]string{task}, tasks), tool)
}

// upstream reports a hook of a repository other than the project's own: not local, not builtin, not meta.
func (h Hook) upstream() bool { return h.Repo != "local" && h.Repo != "builtin" && h.Repo != "meta" }

// taskFiles are the files of the tasks of the folder that git tracks.
func taskFiles(tasks map[string]Task, tracked []string) []string {
	var files []string
	for _, name := range sortedNames(tasks) {
		if f := tasks[name].File; f != "" && slices.Contains(tracked, f) {
			files = append(files, f)
		}
	}
	return files
}

// hasTool tells whether [tools] holds the tool, pinned or not.
func hasTool(tools []Tool, name string) bool {
	return slices.ContainsFunc(tools, func(t Tool) bool {
		return t.Name == name || strings.HasSuffix(t.Name, "/"+name) || strings.HasSuffix(t.Name, ":"+name)
	})
}

// runsTool tells whether a reached task has a file with a line, not a comment, that names the tool as a word.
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
