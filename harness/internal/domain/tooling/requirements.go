package tooling

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Wihrt/mise/harness/internal/domain/catalog"
)

// Required are the needs the listed tools impose, in the fixed order of the report.
func Required(d Declaration) []Need {
	var out []Need
	for _, need := range knownNeeds {
		for _, id := range d.Tools {
			if tool, _ := catalog.Lookup(id); slices.Contains(tool.Needs, string(need)) {
				out = append(out, need)
				break
			}
		}
	}
	return out
}

// needLine judges a need that no exception dispenses. A required need must be
// reached by `check` or a hook; an optional one, present in the declaration, only
// has to name an existing task.
func needLine(d Declaration, need Need, tasks map[string]Task, reached map[string]bool, required bool) Line {
	name := string(need)
	task := strings.TrimSpace(d.Tests[need].Task)
	if task == "" {
		return Line{Kind: Missing, Requirement: name, Detail: "no [tests." + name + "] entry naming a task"}
	}
	if _, exists := tasks[task]; !exists {
		return Line{Kind: Missing, Requirement: name, Detail: "task " + task + " does not exist"}
	}
	if required && !reached[task] {
		return Line{Kind: Missing, Requirement: name, Detail: "task " + task + " is not reached by check or a hook"}
	}
	return Line{Kind: OK, Requirement: name}
}

// Needs is one line per required need: accepted by an exception; MISSING when
// its entry names no task, a task mise does not know, or a task neither `check`
// nor a hook reaches; OK otherwise. reached is the result of Reached. Then one
// line per need that is not required but has an entry: it must name an existing task.
func Needs(d Declaration, tasks map[string]Task, reached map[string]bool) []Line {
	var lines []Line
	required := Required(d)
	for _, need := range required {
		if reason, ok := d.Exceptions[need]; ok {
			lines = append(lines, Line{Kind: Accepted, Requirement: string(need), Detail: reason})
			continue
		}
		lines = append(lines, needLine(d, need, tasks, reached, true))
	}
	for _, need := range knownNeeds {
		if _, present := d.Tests[need]; present && !slices.Contains(required, need) {
			lines = append(lines, needLine(d, need, tasks, reached, false))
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
