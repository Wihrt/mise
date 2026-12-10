package checkreport

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/Wihrt/mise/harness/internal/domain/testreport"
)

// maxTailLine caps the length of a quoted line: a minified bundle or a progress bar must not fill the summary.
const maxTailLine = testreport.MaxLine

var (
	ansi = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)
	// taskHeader is the line mise prints before it runs a task, in its default output mode: `[name] $ command`.
	taskHeader = regexp.MustCompile(`^\[([^\]]+)\] \$ `)
	// trailer is the line mise prints after the last task, before its summary of the failures.
	trailer = regexp.MustCompile(`^Finished in [0-9.]+\S*$`)
)

// StripANSI removes colour and cursor escapes and carriage returns.
func StripANSI(s string) string {
	return strings.ReplaceAll(ansi.ReplaceAllString(s, ""), "\r", "")
}

// outputs splits the log of a pass by task. With `mise run --jobs 1` and its default output, each task's lines follow
// its `[task] $ command` header, and what mise prints after the last task (from `Finished in`) is its own. Lines
// before the first header, and the header lines themselves, belong to no task.
func outputs(log string) map[string][]string {
	lines := strings.Split(StripANSI(log), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if trailer.MatchString(lines[i]) {
			lines = lines[:i]
			break
		}
	}
	out := map[string][]string{}
	current := ""
	for _, line := range lines {
		if m := taskHeader.FindStringSubmatch(line); m != nil {
			current = m[1]
			continue
		}
		if current != "" {
			out[current] = append(out[current], line)
		}
	}
	return out
}

// tail is the last n non-blank lines, each capped; blank lines at the end are not output.
func tail(lines []string, n int) []string {
	end := len(lines)
	for end > 0 && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	start := max(0, end-n)
	var out []string
	for _, l := range lines[start:end] {
		l = strings.TrimRight(l, " \t")
		out = append(out, testreport.Truncate(l, maxTailLine))
	}
	return out
}

// WithTails sets, on each failed task, the end (last n lines) of its own output read from the log of the pass.
// Passed tasks keep no tail.
func (r Report) WithTails(log string, n int) Report {
	by := outputs(log)
	tasks := make([]Task, len(r.Tasks))
	for i, t := range r.Tasks {
		if t.Status == Failed {
			t.Tail = tail(by[t.Name], n)
		}
		tasks[i] = t
	}
	r.Tasks = tasks
	return r
}

// tailLines is the text rendering of a tail, indented under its suite.
func tailLines(lines []string) []string {
	if len(lines) == 0 {
		return nil
	}
	out := []string{"  last " + lineCount(len(lines)) + " of its output:"}
	for _, l := range lines {
		out = append(out, "    | "+l)
	}
	return out
}

// lineCount is "1 line" or "5 lines".
func lineCount(n int) string {
	if n == 1 {
		return "1 line"
	}
	return fmt.Sprintf("%d lines", n)
}
