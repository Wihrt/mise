// Package check runs the check task and writes a proof of it, then judges that proof. It reaches
// git, the task runner and the file system through the ports below.
package check

import (
	"bytes"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/Wihrt/mise/harness/internal/domain"
	"github.com/Wihrt/mise/harness/internal/domain/proof"
)

const (
	proofFile = ".tdd/check-proof.json"
	logFile   = ".tdd/check.log"
)

// Git runs git in a directory and returns its exit code and standard output.
type Git interface {
	Run(dir string, args ...string) (code int, stdout string)
}

// Tasks runs a mise task, copying its output to out as it comes, and returns its exit code.
type Tasks interface {
	Stream(dir, task string, args []string, out io.Writer) int
}

// Files is the file system the proof lives in.
type Files interface {
	Read(path string) (string, error)
	IsFile(path string) bool
	// Put writes a file, creating its folder.
	Put(path, content string) error
}

// FileTypes tells the type of a file.
type FileTypes interface {
	// IsCharDevice tells whether a path is a character device.
	IsCharDevice(path string) bool
}

// Options is the command line of `harness check run`.
type Options struct {
	Repo string
	// Args are given to `mise run check`.
	Args []string
}

// Runner runs the check task and records the proof.
type Runner struct {
	git    Git
	tasks  Tasks
	files  Files
	types  FileTypes
	out    io.Writer
	getenv func(string) string
	now    func() time.Time
}

// NewRunner builds a Runner printing to out.
func NewRunner(g Git, t Tasks, f Files, ft FileTypes, out io.Writer, getenv func(string) string, now func() time.Time) *Runner {
	return &Runner{git: g, tasks: t, files: f, types: ft, out: out, getenv: getenv, now: now}
}

// state is the commit and the working tree of a repository.
func state(g Git, f FileTypes, repo string) (sha string, dirty int, err error) {
	code, head := g.Run(repo, "rev-parse", "HEAD")
	if code != 0 {
		return "", 0, fmt.Errorf("%s is not a git repository with a commit", repo)
	}
	code, status := g.Run(repo, "status", "--porcelain", "-uall")
	if code != 0 {
		return "", 0, fmt.Errorf("git status failed in %s", repo)
	}
	paths := domain.DirtyPaths(status, func(path string) bool { return f.IsCharDevice(filepath.Join(repo, path)) })
	return strings.TrimSpace(head), len(paths), nil
}

// toplevel is the root of the worktree holding repo, where the proof lives.
func toplevel(g Git, repo string) (string, error) {
	code, top := g.Run(repo, "rev-parse", "--show-toplevel")
	if code != 0 {
		return "", fmt.Errorf("%s is not in a git repository", repo)
	}
	return strings.TrimSpace(top), nil
}

// lastLine is the last line of a task output that holds something.
func lastLine(output string) string {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// Run returns the exit code of the check task, or 1 when the tree is dirty and nothing ran, or 2 when
// the proof cannot be written.
func (r *Runner) Run(o Options) int {
	sha, dirty, err := state(r.git, r.types, o.Repo)
	if err != nil {
		_, _ = fmt.Fprintf(r.out, "ERROR: %v\nFAIL\n", err)
		return 2
	}
	if dirty > 0 {
		_, _ = fmt.Fprintf(r.out, "DIRTY %d files\nFAIL\n", dirty)
		return 1
	}
	var log bytes.Buffer
	started := r.now()
	code := r.tasks.Stream(o.Repo, "check", o.Args, io.MultiWriter(r.out, &log))
	finished := r.now()
	_, after, err := state(r.git, r.types, o.Repo)
	p := proof.Proof{
		SHA: sha, CleanBefore: true, CleanAfter: err == nil && after == 0, ExitCode: code,
		StartedAt: started, FinishedAt: finished, LastLine: lastLine(log.String()),
		MutationBase: r.getenv("CHECK_BASE"),
	}
	if err := r.files.Put(filepath.Join(o.Repo, logFile), log.String()); err != nil {
		_, _ = fmt.Fprintf(r.out, "ERROR: %v\nFAIL\n", err)
		return 2
	}
	if err := r.files.Put(filepath.Join(o.Repo, proofFile), proof.Encode(p)); err != nil {
		_, _ = fmt.Fprintf(r.out, "ERROR: %v\nFAIL\n", err)
		return 2
	}
	_, _ = fmt.Fprintf(r.out, "PROOF %s exit=%d\n", proof.Short(sha), code)
	return code
}

// Verifier judges the proof of a repository.
type Verifier struct {
	git   Git
	files Files
	types FileTypes
	out   io.Writer
}

// NewVerifier builds a Verifier printing to out.
func NewVerifier(g Git, f Files, ft FileTypes, out io.Writer) *Verifier {
	return &Verifier{git: g, files: f, types: ft, out: out}
}

// Result is the verdict on a proof: Code is 0 when it holds, 1 when it does not, 2 when it cannot be read.
// Line is the last line of the checked run, set once the proof was read.
type Result struct {
	Code    int
	Reasons []string
	Line    string
	Read    bool
}

// OK says whether the proof holds.
func (r Result) OK() bool { return r.Code == 0 }

// Judge reads the proof of repo and judges it. An empty wantBase does not judge the mutation base.
func (v *Verifier) Judge(repo, wantBase string) Result {
	repo, err := toplevel(v.git, repo)
	if err != nil {
		return Result{Code: 2, Reasons: []string{fmt.Sprintf("ERROR: %v", err)}}
	}
	path := filepath.Join(repo, proofFile)
	if !v.files.IsFile(path) {
		return Result{Code: 1, Reasons: []string{fmt.Sprintf("MISSING %s", proofFile)}}
	}
	text, err := v.files.Read(path)
	var p proof.Proof
	if err == nil {
		p, err = proof.Parse(text)
	}
	if err != nil {
		return Result{Code: 2, Reasons: []string{fmt.Sprintf("ERROR: %s: %v", proofFile, err)}}
	}
	head, dirty, err := state(v.git, v.types, repo)
	if err != nil {
		return Result{Code: 2, Reasons: []string{fmt.Sprintf("ERROR: %v", err)}}
	}
	verdict := proof.Judge(p, head, dirty == 0, wantBase)
	code := 0
	if !verdict.Pass() {
		code = 1
	}
	return Result{Code: code, Reasons: verdict.Reasons, Line: p.LastLine, Read: true}
}

// Verify prints PASS (exit 0) or the reasons then FAIL (exit 1), or ERROR then FAIL (exit 2) for a proof
// that cannot be read. An empty wantBase does not judge the mutation base.
func (v *Verifier) Verify(repo, wantBase string) int {
	r := v.Judge(repo, wantBase)
	if r.Read {
		_, _ = fmt.Fprintf(v.out, "check: %s\n", r.Line)
	}
	if r.OK() {
		_, _ = fmt.Fprintln(v.out, "PASS")
		return 0
	}
	_, _ = fmt.Fprintf(v.out, "%s\nFAIL\n", strings.Join(r.Reasons, "\n"))
	return r.Code
}
