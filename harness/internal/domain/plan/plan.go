// Package plan reads the tasks of an implementation plan and tells which are delivered.
package plan

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Task is one task of a plan.
type Task struct{ Slug, Title string }

// Plan is the ordered tasks of a plan.
type Plan struct{ Tasks []Task }

var (
	titleLine = regexp.MustCompile(`^### Task (\d+): (.+)$`)
	slugLine  = regexp.MustCompile("^\\*\\*Slug\\*\\* `([^`]+)`")
)

// Parse reads the tasks of a plan: a `### Task N: title` heading, then its `**Slug** `slug`` line.
func Parse(markdown string) (Plan, error) {
	var p Plan
	number, title := "", ""
	flush := func() error {
		if number != "" {
			return fmt.Errorf("Task %s (%s) has no **Slug** line", number, title)
		}
		return nil
	}
	for _, line := range strings.Split(markdown, "\n") {
		if m := titleLine.FindStringSubmatch(line); m != nil {
			if err := flush(); err != nil {
				return Plan{}, err
			}
			number, title = m[1], m[2]
			continue
		}
		if m := slugLine.FindStringSubmatch(line); m != nil && number != "" {
			p.Tasks = append(p.Tasks, Task{Slug: m[1], Title: title})
			number = ""
		}
	}
	if err := flush(); err != nil {
		return Plan{}, err
	}
	if len(p.Tasks) == 0 {
		return Plan{}, errors.New("the plan has no task")
	}
	return p, nil
}

// Next is the first task no commit subject delivers: a subject `<type>(<slug>): ...` other than the
// acceptance commit.
func (p Plan) Next(subjects []string) (Task, bool) {
	for _, t := range p.Tasks {
		if !delivered(t.Slug, subjects) {
			return t, true
		}
	}
	return Task{}, false
}

func delivered(slug string, subjects []string) bool {
	for _, s := range subjects {
		acceptance := "test(" + slug + "): acceptance"
		if s == acceptance || strings.HasPrefix(s, acceptance+", ") {
			continue
		}
		if strings.Contains(s, "("+slug+"): ") {
			return true
		}
	}
	return false
}
