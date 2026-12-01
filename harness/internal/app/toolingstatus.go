package app

import "io"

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

// Run prints the audit of the repository of cwd, one line `tooling: PASS` when
// it passes, nothing outside a git repository.
func (s *ToolingStatus) Run(cwd string) {
	root, ok := s.repos.Toplevel(cwd)
	if !ok {
		return
	}
	code, text := s.reporter.Text(root)
	if code == 0 {
		text = "tooling: PASS\n"
	}
	_, _ = io.WriteString(s.out, text)
}
