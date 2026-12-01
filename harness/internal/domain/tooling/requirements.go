package tooling

import (
	"slices"
	"strings"
)

// Required are the needs the declaration imposes, in the fixed order of the report.
func Required(d Declaration) []Need {
	if len(d.Languages) > 0 {
		return []Need{Unit, Architecture, Acceptance, Mutation}
	}
	if slices.Contains(d.Packages, "helm") {
		return []Need{Unit, Mutation}
	}
	return nil
}

// needLine judges a need that no exception dispenses.
func needLine(d Declaration, need Need, tasks map[string]Task, reached map[string]bool) Line {
	name := string(need)
	task := strings.TrimSpace(d.Tests[need].Task)
	if task == "" {
		return Line{Kind: Missing, Requirement: name, Detail: "no [tests." + name + "] entry naming a task"}
	}
	if _, exists := tasks[task]; !exists {
		return Line{Kind: Missing, Requirement: name, Detail: "task " + task + " does not exist"}
	}
	if !reached[task] {
		return Line{Kind: Missing, Requirement: name, Detail: "task " + task + " is not reached by check or a hook"}
	}
	return Line{Kind: OK, Requirement: name}
}

// Needs is one line per required need: accepted by an exception; MISSING when
// its entry names no task, a task mise does not know, or a task neither `check`
// nor a hook reaches; OK otherwise. reached is the result of Reached.
func Needs(d Declaration, tasks map[string]Task, reached map[string]bool) []Line {
	var lines []Line
	for _, need := range Required(d) {
		name := string(need)
		if reason, ok := d.Exceptions[need]; ok {
			lines = append(lines, Line{Kind: Accepted, Requirement: name, Detail: reason})
			continue
		}
		lines = append(lines, needLine(d, need, tasks, reached))
	}
	return lines
}

// Facts are what the repository holds, as seen from the judged folder.
type Facts struct {
	GoMod            bool
	PyprojectWithSrc bool
	Dockerfile       bool
	Chart            bool
	MonorepoRoot     bool
}

// Finding is one way the declaration contradicts the repository.
type Finding struct {
	Detail string
}

// Coherence compares the declaration with the facts. A file present imposes the
// declaration; a declaration without its file is fine, except for the layout,
// which must match monorepo_root both ways.
func Coherence(d Declaration, f Facts) []Finding {
	var out []Finding
	add := func(detail string) { out = append(out, Finding{Detail: detail}) }
	if f.GoMod && !slices.Contains(d.Languages, "go") {
		add(`go.mod present: add "go" to languages`)
	}
	if f.PyprojectWithSrc && !slices.Contains(d.Languages, "python") {
		add(`pyproject.toml with src/ present: add "python" to languages`)
	}
	if f.Dockerfile && !slices.Contains(d.Packages, "docker") {
		add(`Dockerfile present: add "docker" to packages`)
	}
	if f.Chart && !slices.Contains(d.Packages, "helm") {
		add(`Chart.yaml present: add "helm" to packages`)
	}
	if f.MonorepoRoot && d.Layout != "monorepo" {
		add(`monorepo_root = true in mise config: layout must be "monorepo"`)
	}
	if !f.MonorepoRoot && d.Layout == "monorepo" {
		add(`layout = "monorepo" without monorepo_root = true in mise config`)
	}
	return out
}
