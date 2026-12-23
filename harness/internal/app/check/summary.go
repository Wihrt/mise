package check

import (
	"cmp"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/Wihrt/mise/harness/internal/domain/checkreport"
	"github.com/Wihrt/mise/harness/internal/domain/testreport"
)

// defaultJUnit is where a GitLab CI job finds the JUnit file: under .tdd/, which the repo ignores, so that a file left
// by an earlier pass does not make the tree dirty for `check normal`.
const defaultJUnit = ".tdd/check-junit.xml"

// suiteJUnit is the JUnit file of the suite level, next to the suites' own files in the report folder.
const suiteJUnit = "check.xml"

// ReportFiles is the file system a pass report is read from and the CI reports are written to.
type ReportFiles interface {
	Read(path string) (string, error)
	// ReadTail returns the last max bytes of a file, from the start of a line.
	ReadTail(path string, max int64) (string, error)
	// ReadLimited returns a file of at most max bytes, and an error for a larger one.
	ReadLimited(path string, max int64) (string, error)
	// Append adds to the end of a file, creating it.
	Append(path, content string) error
	// Put writes a file, creating its folder.
	Put(path, content string) error
	// List names the .xml files of a folder, sorted; a folder that does not exist has none.
	List(dir string) ([]string, error)
}

// SummaryOptions is the command line of `qg check summary`.
type SummaryOptions struct {
	// Report is the file `mise run --report-file` wrote.
	Report string
	// Level is the level of the pass, named in the headings as `check <level>`.
	Level string
	// Title names the pass in the headings instead of its level; empty means none.
	Title string
	// JUnit is the file to write a JUnit report to; empty lets the environment decide.
	JUnit string
	// ReportsDir is the folder the suites wrote their JUnit files to (CHECK_REPORT_DIR); empty means none.
	ReportsDir string
	// Log is the output of the pass; the end of each failed suite's own output is quoted under it. Empty means none.
	Log string
	// Tail is how many lines of that output to quote; zero means DefaultTail.
	Tail int
	// Mask replaces what must not show in the text quoted from the suites; nil means nothing to hide.
	Mask *strings.Replacer
}

// DefaultTail is the number of lines quoted from the output of a failed suite.
const DefaultTail = 30

const (
	// maxLogBytes is how much of the end of the pass log is read: the tail of a failed suite is near the end.
	maxLogBytes = 8 << 20
	// maxReportBytes is the largest JUnit file read; a larger one is a warning and its suite stays at the suite level.
	maxReportBytes = 20 << 20
)

// renderer is one output of the summary. The text table is always on; the others are chosen from the environment
// of the CI the pass runs in.
type renderer interface {
	// target names what the renderer writes, for its error message.
	target() string
	render(r checkreport.Report, title string, suites []string, tests testreport.Set) error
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

func (t textTable) render(r checkreport.Report, title string, suites []string, tests testreport.Set) error {
	_, err := io.WriteString(t.out, checkreport.Table(r, title, suites, tests))
	return err
}

// githubAnnotations prints the ::error lines GitHub Actions turns into annotations.
type githubAnnotations struct{ out io.Writer }

func (githubAnnotations) target() string { return "standard output" }

func (g githubAnnotations) render(r checkreport.Report, title string, _ []string, tests testreport.Set) error {
	for _, line := range checkreport.Annotations(r, title, tests) {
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

func (g githubStepSummary) render(r checkreport.Report, title string, suites []string, tests testreport.Set) error {
	return g.files.Append(g.path, checkreport.Markdown(r, title, suites, tests)+"\n")
}

// gitlabJUnit writes the JUnit file GitLab shows in the merge request and the Tests tab of the pipeline.
type gitlabJUnit struct {
	files ReportFiles
	path  string
}

func (g gitlabJUnit) target() string { return g.path }

func (g gitlabJUnit) render(r checkreport.Report, title string, _ []string, tests testreport.Set) error {
	return g.files.Put(g.path, checkreport.JUnit(r, title))
}

// junitPath is the file of the JUnit report: the flag, else CHECK_JUNIT, else the default under GitLab CI; empty
// means no JUnit report.
func (s *Summarizer) junitPath(flag, reportsDir string) string {
	switch {
	case flag != "":
		return flag
	case s.getenv("CHECK_JUNIT") != "":
		return s.getenv("CHECK_JUNIT")
	case s.getenv("GITLAB_CI") == "true" && reportsDir != "":
		return path.Join(reportsDir, suiteJUnit)
	case s.getenv("GITLAB_CI") == "true":
		return defaultJUnit
	}
	return ""
}

// withTails quotes the end of the output of each failed suite. A log that cannot be read leaves the suite level alone.
func (s *Summarizer) withTails(report checkreport.Report, o SummaryOptions) checkreport.Report {
	if o.Log == "" {
		return report
	}
	log, err := s.files.ReadTail(o.Log, maxLogBytes)
	if err != nil {
		return report
	}
	return report.WithTails(log, cmp.Or(o.Tail, DefaultTail))
}

// tests reads the JUnit files the suites wrote and attributes them to the tasks of the report.
func (s *Summarizer) tests(dir string, report checkreport.Report) testreport.Set {
	tasks := make([]string, 0, len(report.Tasks))
	for _, t := range report.Tasks {
		tasks = append(tasks, t.Name)
	}
	return testreport.Load(s.files, dir, tasks, maxReportBytes)
}

// mask replaces, in place, what the suites wrote and the summary quotes: the tests and the tails.
func mask(report checkreport.Report, tests testreport.Set, hide func(string) string) {
	for _, t := range report.Tasks {
		for i := range t.Tail {
			t.Tail[i] = hide(t.Tail[i])
		}
	}
	cases := [][]testreport.Case{tests.Other}
	for _, c := range tests.ByTask {
		cases = append(cases, c)
	}
	for _, list := range cases {
		for i := range list {
			c := &list[i]
			c.Class, c.Name, c.Detail, c.File = hide(c.Class), hide(c.Name), hide(c.Detail), hide(c.File)
		}
	}
	for i := range tests.Warnings {
		tests.Warnings[i] = hide(tests.Warnings[i])
	}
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
	if path := s.junitPath(o.JUnit, o.ReportsDir); path != "" {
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
		_, _ = fmt.Fprintf(s.errOut, "qg check summary: %s: %v\n", o.Report, err)
		return 2
	}
	report = s.withTails(report, o)
	suites := strings.Fields(s.getenv("CHECK_TASKS"))
	tests := s.tests(o.ReportsDir, report)
	if o.Mask != nil {
		mask(report, tests, o.Mask.Replace)
	}
	code := 0
	title := cmp.Or(o.Title, "check "+o.Level)
	for _, r := range s.renderers(o) {
		if err := r.render(report, title, suites, tests); err != nil {
			_, _ = fmt.Fprintf(s.errOut, "qg check summary: %s: %v\n", r.target(), err)
			code = 1
		}
	}
	return code
}
