package tooling

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Wihrt/mise/harness/internal/domain/catalog"
)

// needLine judges a need that no exception dispenses. A required need must be
// in CHECK_TASKS or run by a hook; an optional one, present in the declaration, only
// has to name an existing task.
func needLine(d Declaration, id string, need Need, tasks map[string]Task, covered map[string]bool, required bool) Line {
	name := id + "/" + string(need)
	task := strings.TrimSpace(d.Tests[id][need].Task)
	if task == "" {
		return Line{Kind: Missing, Requirement: name, Detail: "no [tests." + id + "." + string(need) + "] entry naming a task"}
	}
	if _, exists := tasks[task]; !exists {
		return Line{Kind: Missing, Requirement: name, Detail: "task " + task + " does not exist"}
	}
	if required && !covered[task] {
		return Line{Kind: Missing, Requirement: name, Detail: "task " + task + " is not in CHECK_TASKS or run by a hook"}
	}
	return Line{Kind: OK, Requirement: name}
}

// Needs is one line per need of each listed tool, in the fixed order of the needs: accepted by
// an exception; MISSING when its entry names no task, a task mise does not know, or a task that is
// neither in CHECK_TASKS nor run by a hook; OK otherwise. covered is the result of Covered. Then one
// line per entry under a tool that does not require it: it must name an existing task.
func Needs(d Declaration, tasks map[string]Task, covered map[string]bool) []Line {
	var lines []Line
	for _, need := range knownNeeds {
		for _, id := range d.Tools {
			if !requires(id, need) {
				continue
			}
			if reason, ok := d.Exceptions[id][need]; ok {
				lines = append(lines, Line{Kind: Accepted, Requirement: id + "/" + string(need), Detail: reason})
				continue
			}
			lines = append(lines, needLine(d, id, need, tasks, covered, true))
		}
	}
	for _, id := range d.Tools {
		for _, need := range knownNeeds {
			if _, present := d.Tests[id][need]; present && !requires(id, need) {
				lines = append(lines, needLine(d, id, need, tasks, covered, false))
			}
		}
	}
	return lines
}

// Finding is one way the declaration contradicts the repository.
type Finding struct {
	Requirement string
	Detail      string
}

// Coherence compares the declaration with the repository. A tool detected
// imposes its entry in tools; a tool listed but not detected is fine, except
// for the layout, which must match monorepo_root both ways.
func Coherence(d Declaration, detected []catalog.Tool, monorepoRoot bool) []Finding {
	var out []Finding
	for _, tool := range detected {
		if !slices.Contains(d.Tools, tool.ID) {
			out = append(out, Finding{Requirement: "declaration", Detail: fmt.Sprintf("tool %s detected by %s: add %q to tools", tool.ID, tool.Rule, tool.ID)})
		}
	}
	add := func(detail string) { out = append(out, Finding{Requirement: "declaration", Detail: detail}) }
	if monorepoRoot && d.Layout != "monorepo" {
		add(`monorepo_root = true in mise config: layout must be "monorepo"`)
	}
	if !monorepoRoot && d.Layout == "monorepo" {
		add(`layout = "monorepo" without monorepo_root = true in mise config`)
	}
	return out
}
