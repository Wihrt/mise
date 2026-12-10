package checkreport

import (
	"fmt"
	"html"
	"strings"

	"github.com/Wihrt/mise/harness/internal/domain/testreport"
)

const (
	// maxTestsPerSuite caps the failed tests listed under a suite in the text, maxMarkdownTests in the job summary.
	maxTestsPerSuite = 10
	maxMarkdownTests = 20
	// maxTextLines and maxMarkdownLines cap the lines of a failure message.
	maxTextLines     = 3
	maxMarkdownLines = 20
	// maxAnnotatedTests caps the annotations of failed tests in a pass.
	maxAnnotatedTests = 10
)

func failedCases(cases []testreport.Case) []testreport.Case {
	var out []testreport.Case
	for _, c := range cases {
		if c.Status == testreport.Failed {
			out = append(out, c)
		}
	}
	return out
}

// countFailed is the failed tests of the failed tasks and of the unowned reports: the ones that can be annotated.
func countFailed(r Report, tests testreport.Set) int {
	n := len(failedCases(tests.Other))
	for _, t := range r.Tasks {
		if t.Status == Failed {
			n += len(failedCases(tests.ByTask[t.Name]))
		}
	}
	return n
}

// countText is "2452 tests, 1 failed, 2 skipped".
func countText(cases []testreport.Case) string {
	total, failed, skipped := testreport.Count(cases)
	text := fmt.Sprintf("%d tests", total)
	if total == 1 {
		text = "1 test"
	}
	if failed > 0 {
		text += fmt.Sprintf(", %d failed", failed)
	}
	if skipped > 0 {
		text += fmt.Sprintf(", %d skipped", skipped)
	}
	return text
}

// failedTestLines lists the failed tests of a failed suite, indented under its line.
func failedTestLines(cases []testreport.Case) []string {
	if len(cases) == 0 {
		return []string{"  no test report: see the log"}
	}
	failed := failedCases(cases)
	if len(failed) == 0 {
		return []string{"  no failed test in the report: see the log"}
	}
	var out []string
	for i, c := range failed {
		if i == maxTestsPerSuite {
			out = append(out, fmt.Sprintf("  … and %d more", len(failed)-i))
			break
		}
		out = append(out, fmt.Sprintf("  FAIL %s (%s)", c.Label(), FormatDuration(c.DurationMS)))
		for _, l := range c.FirstLines(maxTextLines) {
			out = append(out, "      "+l)
		}
	}
	return out
}

// detailLines is what follows a failed suite in the text: its failed tests, or when the reports name none the end of
// its own output.
func detailLines(t Task, tests testreport.Set) []string {
	cases := tests.ByTask[t.Name]
	var out []string
	if tests.Enabled {
		out = failedTestLines(cases)
	}
	if len(failedCases(cases)) == 0 {
		out = append(out, tailLines(t.Tail)...)
	}
	return out
}

// otherLines is the tests of the report files that no task owns.
func otherLines(tests testreport.Set) []string {
	if len(tests.Other) == 0 {
		return nil
	}
	out := []string{"other reports: " + countText(tests.Other)}
	if failed := failedCases(tests.Other); len(failed) > 0 {
		out = append(out, failedTestLines(tests.Other)...)
	}
	return out
}

func warningLines(tests testreport.Set) []string {
	out := make([]string, 0, len(tests.Warnings))
	for _, w := range tests.Warnings {
		out = append(out, "warning: "+w)
	}
	return out
}

// markdownTests is the section of the job summary after the table: a block per failed suite with its failed tests
// in collapsible details, or the end of its output when the reports name none, then the unowned reports and the
// warnings.
func markdownTests(r Report, tests testreport.Set) string {
	var b strings.Builder
	for _, t := range r.ordered() {
		if t.Status != Failed {
			continue
		}
		name := html.EscapeString(t.Name)
		cases := tests.ByTask[t.Name]
		switch {
		case len(failedCases(cases)) > 0:
			fmt.Fprintf(&b, "#### Failed tests of %s\n\n%s", name, markdownCases(cases))
			continue
		case tests.Enabled && len(cases) == 0:
			fmt.Fprintf(&b, "No test report for %s: see the log.\n\n", name)
		case tests.Enabled:
			fmt.Fprintf(&b, "No failed test in the report of %s: see the log.\n\n", name)
		}
		if len(t.Tail) > 0 {
			fmt.Fprintf(&b, "<details><summary>Output of %s (last %s)</summary>\n\n```text\n%s\n```\n\n</details>\n\n",
				name, lineCount(len(t.Tail)), strings.ReplaceAll(strings.Join(t.Tail, "\n"), "```", "'''"))
		}
	}
	if failedCases(tests.Other) != nil {
		fmt.Fprintf(&b, "#### Failed tests of other reports\n\n%s", markdownCases(tests.Other))
	}
	for _, w := range tests.Warnings {
		fmt.Fprintf(&b, "> Warning: %s\n\n", w)
	}
	return b.String()
}

// markdownCases lists the failed tests as collapsible blocks, capped.
func markdownCases(cases []testreport.Case) string {
	failed := failedCases(cases)
	var b strings.Builder
	for i, c := range failed {
		if i == maxMarkdownTests {
			fmt.Fprintf(&b, "… and %d more\n\n", len(failed)-i)
			break
		}
		body := strings.ReplaceAll(strings.Join(c.FirstLines(maxMarkdownLines), "\n"), "```", "'''")
		fmt.Fprintf(&b, "<details><summary>%s (%s)</summary>\n\n```text\n%s\n```\n\n</details>\n\n",
			html.EscapeString(c.Label()), FormatDuration(c.DurationMS), body)
	}
	return b.String()
}
