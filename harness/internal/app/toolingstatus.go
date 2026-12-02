package app

import (
	"io"
	"strings"
)

// Reporter prints the tooling audit of a repository as the audit command does.
type Reporter interface {
	// Text is the report and its exit code (0 PASS, 1 FAIL, 2 error).
	Text(repo string) (code int, text string)
}

// ToolingStatus shows, at the start of a session, whether the repository is tooled.
// It informs and never refuses.
type ToolingStatus struct {
	repos    Toplevel
	reporter Reporter
	out      io.Writer
}

// NewToolingStatus builds the use case.
func NewToolingStatus(repos Toplevel, reporter Reporter, out io.Writer) *ToolingStatus {
	return &ToolingStatus{repos: repos, reporter: reporter, out: out}
}

// notToolled closes the report of a repository that fails its audit.
const notToolled = "Until the audit passes, only chore(tooling) and docs commits pass; a repository without stack.toml starts with the repo-init skill."

// Run prints the state of the repository of cwd: `tooling: PASS`, or `tooling: FAIL`
// with the MISSING and ERROR lines of the audit and what it means for commits.
// Outside a git repository it prints nothing.
func (s *ToolingStatus) Run(cwd string) {
	root, ok := s.repos.Toplevel(cwd)
	if !ok {
		return
	}
	code, text := s.reporter.Text(root)
	if code == 0 {
		_, _ = io.WriteString(s.out, "tooling: PASS\n")
		return
	}
	var report strings.Builder
	report.WriteString("tooling: FAIL\n")
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "MISSING ") || strings.HasPrefix(line, "ERROR:") {
			report.WriteString(line + "\n")
		}
	}
	report.WriteString(notToolled + "\n")
	_, _ = io.WriteString(s.out, report.String())
}
