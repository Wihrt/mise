package check

import (
	"fmt"
	"io"
	"strings"

	"github.com/Wihrt/mise/harness/internal/domain/checkreport"
)

// defaultJUnit is where a GitLab CI job finds the JUnit file: under .tdd/, which the repo ignores, so that a file left
// by an earlier pass does not make the tree dirty for `check normal`.
const defaultJUnit = ".tdd/check-junit.xml"

// ReportFiles is the file system a pass report is read from and the CI reports are written to.
type ReportFiles interface {
	Read(path string) (string, error)
	// Append adds to the end of a file, creating it.
	Append(path, content string) error
	// Put writes a file, creating its folder.
	Put(path, content string) error
}

// SummaryOptions is the command line of `harness check summary`.
type SummaryOptions struct {
	// Report is the file `mise run --report-file` wrote.
	Report string
	// Level is the level of the pass, named in the headings.
	Level string
	// JUnit is the file to write a JUnit report to; empty lets the environment decide.
	JUnit string
}

// renderer is one output of the summary. The text table is always on; the others are chosen from the environment
// of the CI the pass runs in.
type renderer interface {
	// target names what the renderer writes, for its error message.
	target() string
	render(r checkreport.Report, level string, suites []string) error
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

// textTable prints the table on standard output.
type textTable struct{ out io.Writer }

func (textTable) target() string { return "standard output" }

func (t textTable) render(r checkreport.Report, level string, suites []string) error {
	_, err := io.WriteString(t.out, checkreport.Table(r, level, suites))
	return err
}

// githubAnnotations prints the ::error lines GitHub Actions turns into annotations.
type githubAnnotations struct{ out io.Writer }

func (githubAnnotations) target() string { return "standard output" }

func (g githubAnnotations) render(r checkreport.Report, level string, _ []string) error {
	for _, line := range checkreport.Annotations(r, level) {
		if _, err := fmt.Fprintln(g.out, line); err != nil {
			return err
		}
	}
	return nil
}

// githubStepSummary appends the Markdown table to the job summary file of GitHub Actions.
type githubStepSummary struct {
	files ReportFiles
	path  string
}

func (g githubStepSummary) target() string { return g.path }

func (g githubStepSummary) render(r checkreport.Report, level string, suites []string) error {
	return g.files.Append(g.path, checkreport.Markdown(r, level, suites)+"\n")
}

// gitlabJUnit writes the JUnit file GitLab shows in the merge request and the Tests tab of the pipeline.
type gitlabJUnit struct {
	files ReportFiles
	path  string
}

func (g gitlabJUnit) target() string { return g.path }

func (g gitlabJUnit) render(r checkreport.Report, level string, _ []string) error {
	return g.files.Put(g.path, checkreport.JUnit(r, level))
}

// junitPath is the file of the JUnit report: the flag, else CHECK_JUNIT, else the default under GitLab CI; empty
// means no JUnit report.
func (s *Summarizer) junitPath(flag string) string {
	switch {
	case flag != "":
		return flag
	case s.getenv("CHECK_JUNIT") != "":
		return s.getenv("CHECK_JUNIT")
	case s.getenv("GITLAB_CI") == "true":
		return defaultJUnit
	}
	return ""
}

// renderers are the outputs this run asks for, the text table first.
func (s *Summarizer) renderers(o SummaryOptions) []renderer {
	out := []renderer{textTable{s.out}}
	if s.getenv("GITHUB_ACTIONS") == "true" {
		out = append(out, githubAnnotations{s.out})
	}
	if path := s.getenv("GITHUB_STEP_SUMMARY"); path != "" {
		out = append(out, githubStepSummary{s.files, path})
	}
	if path := s.junitPath(o.JUnit); path != "" {
		out = append(out, gitlabJUnit{s.files, path})
	}
	return out
}

// Summarize renders the report with every output the environment asks for. It returns 2 for a report it cannot
// read, 1 when an output fails (the others are still produced), else 0.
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
	code := 0
	for _, r := range s.renderers(o) {
		if err := r.render(report, o.Level, suites); err != nil {
			_, _ = fmt.Fprintf(s.errOut, "harness check summary: %s: %v\n", r.target(), err)
			code = 1
		}
	}
	return code
}
