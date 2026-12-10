// Package checkreport reads the report of a `mise run --report-file` pass and renders it: a text table, a
// Markdown table for a CI job summary, and the annotations a CI shows on a failed task.
package checkreport

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// supportedVersion is the only version of the report format this package reads.
const supportedVersion = 1

// Failed is the status of a task that ran and failed.
const Failed = "failed"

// Task is one task the pass scheduled. Status is kept as mise wrote it, so that a status added by a later mise
// is shown, not dropped. ExitCode and DurationMS are nil for a task that did not run.
type Task struct {
	Name       string
	Status     string
	ExitCode   *int
	DurationMS *int64
}

// Report is the outcome of a pass: its own status and the tasks it scheduled, in the order mise played them.
type Report struct {
	Status     string
	DurationMS int64
	Tasks      []Task
}

// wire is the JSON of the report; pointers tell a missing field from a zero one.
type wire struct {
	Version    *int    `json:"version"`
	Status     *string `json:"status"`
	DurationMS int64   `json:"duration_ms"`
	Tasks      *[]struct {
		Name       string `json:"name"`
		Status     string `json:"status"`
		ExitCode   *int   `json:"exit_code"`
		DurationMS *int64 `json:"duration_ms"`
	} `json:"tasks"`
}

// Parse reads a report. A document that is not a version 1 report, or whose tasks lack a name or a status, is an
// error: a summary of a misread file would mislead.
func Parse(data string) (Report, error) {
	var w wire
	if err := json.Unmarshal([]byte(data), &w); err != nil {
		return Report{}, fmt.Errorf("not a mise report: %w", err)
	}
	switch {
	case w.Version == nil:
		return Report{}, errors.New("not a mise report: no version")
	case *w.Version != supportedVersion:
		return Report{}, fmt.Errorf("report version %d is not supported, only %d", *w.Version, supportedVersion)
	case w.Status == nil:
		return Report{}, errors.New("not a mise report: no status")
	case w.Tasks == nil:
		return Report{}, errors.New("not a mise report: no tasks")
	}
	r := Report{Status: *w.Status, DurationMS: w.DurationMS}
	for i, t := range *w.Tasks {
		if t.Name == "" || t.Status == "" {
			return Report{}, fmt.Errorf("task %d of the report has no name or no status", i+1)
		}
		r.Tasks = append(r.Tasks, Task{Name: t.Name, Status: t.Status, ExitCode: t.ExitCode, DurationMS: t.DurationMS})
	}
	return r, nil
}

// FormatDuration writes a duration the way a person reads it: 31ms, 0.4s, 3m14s, 1h02m05s.
func FormatDuration(ms int64) string {
	if ms < 100 {
		return fmt.Sprintf("%dms", ms)
	}
	if tenths := (ms + 50) / 100; tenths < 600 {
		return fmt.Sprintf("%d.%ds", tenths/10, tenths%10)
	}
	s := (ms + 500) / 1000
	if s < 3600 {
		return fmt.Sprintf("%dm%02ds", s/60, s%60)
	}
	return fmt.Sprintf("%dh%02dm%02ds", s/3600, s%3600/60, s%60)
}

// duration is the text of a task duration; a task that did not run has none.
func (t Task) duration() string {
	if t.DurationMS == nil {
		return "-"
	}
	return FormatDuration(*t.DurationMS)
}

// ordered puts the failed tasks first, then the others in the order of the report.
func (r Report) ordered() []Task {
	out := make([]Task, 0, len(r.Tasks))
	for _, wantFailed := range []bool{true, false} {
		for _, t := range r.Tasks {
			if (t.Status == Failed) == wantFailed {
				out = append(out, t)
			}
		}
	}
	return out
}

// isDependency says whether a task is not one of the suites; with no list of suites nothing is known, so nothing
// is marked.
func isDependency(name string, suites []string) bool {
	if len(suites) == 0 {
		return false
	}
	for _, s := range suites {
		if s == name {
			return false
		}
	}
	return true
}

// total is the counts by status, the failures first, then in order of appearance, and the pass status.
func (r Report) total(level string) string {
	if len(r.Tasks) == 0 {
		return fmt.Sprintf("check %s: no task ran, %s", level, r.Status)
	}
	counts := map[string]int{}
	var order []string
	for _, t := range r.ordered() {
		if counts[t.Status] == 0 {
			order = append(order, t.Status)
		}
		counts[t.Status]++
	}
	parts := make([]string, 0, len(order))
	for _, s := range order {
		parts = append(parts, fmt.Sprintf("%d %s", counts[s], s))
	}
	return fmt.Sprintf("check %s total: %s (%d tasks) in %s, %s",
		level, strings.Join(parts, ", "), len(r.Tasks), FormatDuration(r.DurationMS), r.Status)
}

// Table is the text summary: one line per task, the failures first, then the total.
func Table(r Report, level string, suites []string) string {
	if len(r.Tasks) == 0 {
		return r.total(level) + "\n"
	}
	rows := [][]string{{"SUITE", "RESULT", "TIME", ""}}
	for _, t := range r.ordered() {
		var notes []string
		if t.ExitCode != nil && t.Status == Failed {
			notes = append(notes, fmt.Sprintf("exit %d", *t.ExitCode))
		}
		if isDependency(t.Name, suites) {
			notes = append(notes, "(dependency)")
		}
		note := strings.Join(notes, " ")
		rows = append(rows, []string{t.Name, t.Status, t.duration(), note})
	}
	var b strings.Builder
	for _, line := range pad(rows) {
		b.WriteString(strings.TrimRight(line, " ") + "\n")
	}
	b.WriteString(r.total(level) + "\n")
	return b.String()
}

// pad aligns the columns of rows with two spaces between them.
func pad(rows [][]string) []string {
	widths := make([]int, len(rows[0]))
	for _, row := range rows {
		for i, cell := range row {
			widths[i] = max(widths[i], len([]rune(cell)))
		}
	}
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		var b strings.Builder
		for i, cell := range row {
			b.WriteString(cell + strings.Repeat(" ", widths[i]-len([]rune(cell))+2))
		}
		lines = append(lines, b.String())
	}
	return lines
}

// Markdown is the summary for a CI job page: a heading naming the level, a table, then the total.
func Markdown(r Report, level string, suites []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "### check %s\n\n", level)
	if len(r.Tasks) > 0 {
		b.WriteString("| Suite | Résultat | Durée |\n|---|---|---|\n")
		for _, t := range r.ordered() {
			name := strings.ReplaceAll(t.Name, "|", `\|`)
			if isDependency(t.Name, suites) {
				name += " (dépendance)"
			}
			fmt.Fprintf(&b, "| %s | %s | %s |\n", name, strings.ReplaceAll(t.Status, "|", `\|`), t.duration())
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "**Total** : %s\n", strings.TrimPrefix(r.total(level), "check "+level+" "))
	return b.String()
}

// escape makes a value safe in a GitHub workflow command; property values also escape their separators.
func escape(s string, property bool) string {
	s = strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A").Replace(s)
	if property {
		s = strings.NewReplacer(":", "%3A", ",", "%2C").Replace(s)
	}
	return s
}

// Annotations are the GitHub Actions error lines of the failed tasks.
func Annotations(r Report, level string) []string {
	var out []string
	for _, t := range r.Tasks {
		if t.Status != Failed {
			continue
		}
		var detail []string
		if t.ExitCode != nil {
			detail = append(detail, fmt.Sprintf("exit %d", *t.ExitCode))
		}
		detail = append(detail, t.duration())
		out = append(out, fmt.Sprintf("::error title=%s::%s",
			escape("check "+level, true), escape(fmt.Sprintf("%s failed (%s)", t.Name, strings.Join(detail, ", ")), false)))
	}
	return out
}
