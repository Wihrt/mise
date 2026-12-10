package check

import (
	"fmt"
	"io"
	"strings"

	"github.com/Wihrt/mise/harness/internal/domain/checkreport"
)

// ReportFiles is the file system a pass report is read from and a CI job summary appended to.
type ReportFiles interface {
	Read(path string) (string, error)
	// Append adds to the end of a file, creating it.
	Append(path, content string) error
}

// SummaryOptions is the command line of `harness check summary`.
type SummaryOptions struct {
	// Report is the file `mise run --report-file` wrote.
	Report string
	// Level is the level of the pass, named in the headings.
	Level string
}

// Summarizer renders the report of a pass for a person and for the CI that runs it.
type Summarizer struct {
	files  ReportFiles
	out    io.Writer
	errOut io.Writer
	getenv func(string) string
}

// NewSummarizer builds a Summarizer printing the table to out and its own failures to errOut.
func NewSummarizer(f ReportFiles, out, errOut io.Writer, getenv func(string) string) *Summarizer {
	return &Summarizer{files: f, out: out, errOut: errOut, getenv: getenv}
}

// Summarize prints the table, appends the Markdown to GITHUB_STEP_SUMMARY when it is set, and prints the
// annotations when GITHUB_ACTIONS is true. It returns 2 for a report it cannot read, 1 when the job summary
// cannot be written (the table is printed all the same), else 0.
func (s *Summarizer) Summarize(o SummaryOptions) int {
	data, err := s.files.Read(o.Report)
	var report checkreport.Report
	if err == nil {
		report, err = checkreport.Parse(data)
	}
	if err != nil {
		_, _ = fmt.Fprintf(s.errOut, "harness check summary: %s: %v\n", o.Report, err)
		return 2
	}
	suites := strings.Fields(s.getenv("CHECK_TASKS"))
	_, _ = io.WriteString(s.out, checkreport.Table(report, o.Level, suites))
	if s.getenv("GITHUB_ACTIONS") == "true" {
		for _, line := range checkreport.Annotations(report, o.Level) {
			_, _ = fmt.Fprintln(s.out, line)
		}
	}
	path := s.getenv("GITHUB_STEP_SUMMARY")
	if path == "" {
		return 0
	}
	if err := s.files.Append(path, checkreport.Markdown(report, o.Level, suites)+"\n"); err != nil {
		_, _ = fmt.Fprintf(s.errOut, "harness check summary: %s: %v\n", path, err)
		return 1
	}
	return 0
}
