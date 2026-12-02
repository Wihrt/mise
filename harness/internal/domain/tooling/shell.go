package tooling

import (
	"regexp"
	"slices"
	"strings"
)

// shellTools are the tools that lint the task files.
var shellTools = []string{"shellcheck", "shfmt"}

// anyFile are the prek file types a task file can have: a restriction to any other type (go, python, yaml...)
// keeps the hook away from the task files.
var anyFile = []string{"file", "text", "executable", "shell", "bash", "sh"}

// Shell: when a task of the folder is a file git tracks, shellcheck and shfmt are in [tools] and a hook
// that runs by itself and selects the task files reaches, through `mise run <task>`, a task whose file
// names each of them. The audit runs neither tool: it checks that they are wired, textually. Only local
// hooks are followed; an upstream shellcheck or shfmt hook is not. A monorepo is judged at the root, like
// the hooks and prek rows. The exact version of a pin is the business of the tools row.
//
// A repository without task files has no such requirement: it gets no row.
func Shell(tools []Tool, tasks map[string]Task, hooks []Hook, tracked []string) (Line, bool) {
	files := taskFiles(tasks, tracked)
	if len(files) == 0 {
		return Line{}, false
	}
	selecting, problems := selectingHooks(hooks, files)
	reached := reachFrom(hookTasks(selecting), tasks)
	for _, tool := range shellTools {
		switch {
		case !hasTool(tools, tool):
			problems = append(problems, tool+" is not in [tools]")
		case !runsTool(tasks, reached, tool):
			problems = append(problems, "no hook that selects the task files runs a task that runs "+tool+" (a local `mise run <task>` hook is expected)")
		}
	}
	return verdict("shell", problems), true
}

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

// hookTasks are the tasks the hooks run, when they run by themselves.
func hookTasks(hooks []Hook) []string {
	var names []string
	for _, h := range hooks {
		if task, ok := HookTask(h); ok && h.Runs() {
			names = append(names, task)
		}
	}
	return names
}

// selectingHooks keeps the hooks that can select at least one of the files, and says which hooks
// run a task but have a pattern that cannot be read: Go's regexp reads the common subset of the
// Python expressions of prek, and a hook is not guessed at when it fails to compile.
func selectingHooks(hooks []Hook, files []string) (kept []Hook, problems []string) {
	for _, h := range hooks {
		if _, ok := HookTask(h); !ok {
			continue
		}
		selects, readable := h.Selects(files)
		switch {
		case !readable:
			problems = append(problems, "the files pattern of hook "+h.ID+" cannot be read")
		case selects:
			kept = append(kept, h)
		}
	}
	return kept, problems
}

// Selects reports whether the hook runs on at least one of the files, and whether its patterns could be read.
func (h Hook) Selects(files []string) (selects, readable bool) {
	if !restrictsToAnyFile(h) {
		return false, true
	}
	var include, exclude *regexp.Regexp
	var err error
	if h.Files != "" {
		if include, err = regexp.Compile(h.Files); err != nil {
			return false, false
		}
	}
	if h.Exclude != "" {
		if exclude, err = regexp.Compile(h.Exclude); err != nil {
			return false, false
		}
	}
	for _, f := range files {
		if (include == nil || include.MatchString(f)) && (exclude == nil || !exclude.MatchString(f)) {
			return true, true
		}
	}
	return false, true
}

// restrictsToAnyFile is false for a hook whose types leave out the task files: all of `types` must
// match a file, and at least one of `types_or`.
func restrictsToAnyFile(h Hook) bool {
	for _, t := range h.Types {
		if !slices.Contains(anyFile, t) {
			return false
		}
	}
	return len(h.TypesOr) == 0 || slices.ContainsFunc(h.TypesOr, func(t string) bool { return slices.Contains(anyFile, t) })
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
