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
	// maxMarkdown caps the Markdown one pass appends to the job summary: GitHub refuses a step summary over 1 MiB.
	maxMarkdown = 800 * 1024
)

// truncatedNote replaces the sections of the job summary that did not fit.
const truncatedNote = "> Output truncated: GitHub limits a job summary to 1 MiB.\n\n"

func failedCases(cases []testreport.Case) []testreport.Case {
	var out []testreport.Case
	for _, c := range cases {
		if c.Status == testreport.Failed {
			out = append(out, c)
		}
	}
	return out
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

// markdownTests is what follows the table of the job summary, as blocks that are kept or dropped whole: for a failed
// suite its failed tests in collapsible details, or the end of its output when the reports name none; then the
// unowned reports and the warnings.
func markdownTests(r Report, tests testreport.Set) []string {
	var blocks []string
	for _, t := range r.ordered() {
		if t.Status != Failed {
			continue
		}
		name := html.EscapeString(t.Name)
		cases := tests.ByTask[t.Name]
		if len(failedCases(cases)) > 0 {
			blocks = append(blocks, fmt.Sprintf("#### Failed tests of %s\n\n%s", name, markdownCases(cases)))
			continue
		}
		switch {
		case tests.Enabled && len(cases) == 0:
			blocks = append(blocks, fmt.Sprintf("No test report for %s: see the log.\n\n", name))
		case tests.Enabled:
			blocks = append(blocks, fmt.Sprintf("No failed test in the report of %s: see the log.\n\n", name))
		}
		if len(t.Tail) > 0 {
			blocks = append(blocks, fmt.Sprintf("<details><summary>Output of %s (last %s)</summary>\n\n```text\n%s\n```\n\n</details>\n\n",
				name, lineCount(len(t.Tail)), strings.ReplaceAll(strings.Join(t.Tail, "\n"), "```", "'''")))
		}
	}
	if failedCases(tests.Other) != nil {
		blocks = append(blocks, fmt.Sprintf("#### Failed tests of other reports\n\n%s", markdownCases(tests.Other)))
	}
	for _, w := range tests.Warnings {
		blocks = append(blocks, fmt.Sprintf("> Warning: %s\n\n", html.EscapeString(w)))
	}
	return blocks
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
