package tooling

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Wihrt/mise/harness/internal/domain/catalog"
)

// MiseName is the name of a mise tool without its backend prefix and its owner:
// github:go-gremlins/gremlins and aqua:dadav/helm-schema give gremlins and helm-schema.
func MiseName(declared string) string {
	if _, rest, ok := strings.Cut(declared, ":"); ok {
		declared = rest
	}
	return declared[strings.LastIndex(declared, "/")+1:]
}

// PackageName is the name of a dependency written as in a dependency group ("pytest>=8" gives pytest).
func PackageName(spec string) string {
	name := spec
	for _, sep := range "<>=!~[;@ " {
		name, _, _ = strings.Cut(name, string(sep))
	}
	return name
}

// Dependencies is one MISSING line per requirement of the listed tools that its source does not
// provide: the tools mise installs, the packages of the project manifest, the scripts of setup, the files git tracks.
// It is one OK line when none is missing.
func Dependencies(listed []catalog.Tool, mise []Tool, pyprojectPkgs []string, setupScripts []string, tracked []string) []Line {
	var lines []Line
	for _, tool := range listed {
		for _, r := range tool.Requires {
			if !provided(r, mise, pyprojectPkgs, setupScripts, tracked) {
				lines = append(lines, Line{Kind: Missing, Requirement: "dependency", Detail: fmt.Sprintf("%s (%s, for %s)", r.Name, r.Source, tool.ID)})
			}
		}
	}
	if len(lines) == 0 {
		return []Line{{Kind: OK, Requirement: "dependencies"}}
	}
	return lines
}

func provided(r catalog.Requirement, mise []Tool, pkgs, scripts, tracked []string) bool {
	switch r.Source {
	case catalog.Mise:
		return slices.ContainsFunc(mise, func(t Tool) bool { return MiseName(t.Name) == r.Name })
	case catalog.MiseKey:
		return slices.ContainsFunc(mise, func(t Tool) bool { return t.Name == r.Name })
	case catalog.Pyproject:
		return slices.ContainsFunc(pkgs, func(p string) bool { return PackageName(p) == r.Name })
	case catalog.Tracked:
		return slices.Contains(tracked, r.Name)
	default:
		return slices.ContainsFunc(scripts, func(s string) bool { return strings.Contains(s, r.Install) })
	}
}

// SetupScripts are the bodies of the task setup and of the tasks it runs.
func SetupScripts(tasks map[string]Task) []string {
	var bodies []string
	for name := range reachFrom([]string{"setup"}, tasks) {
		bodies = append(bodies, tasks[name].Body)
	}
	return bodies
}

// SetupReached is MISSING when there is no task setup or when `check` does not reach it: reached are the tasks the
// `check` task runs (through its depends and its run), not the suites of CHECK_TASKS.
func SetupReached(tasks map[string]Task, reached map[string]bool) Line {
	if _, ok := tasks["setup"]; !ok {
		return Line{Kind: Missing, Requirement: "setup", Detail: "no task setup"}
	}
	if !reached["setup"] {
		return Line{Kind: Missing, Requirement: "setup", Detail: "check does not depend on setup"}
	}
	return Line{Kind: OK, Requirement: "setup"}
}
