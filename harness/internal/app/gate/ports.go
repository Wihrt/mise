// Package gate holds the coverage gate. It reaches git, the test task and the file system
// through the ports below.
package gate

import "errors"

// Git runs git in a directory and returns its exit code and standard output.
type Git interface {
	Run(dir string, args ...string) (code int, stdout string)
}

// Files is the file system the gate reads.
type Files interface {
	Read(path string) (string, error)
	Write(path, content string) error
	IsFile(path string) bool
	Remove(path string)
	// Resolve makes a path absolute, symbolic links followed.
	Resolve(path string) string
	// List names the .xml files of a folder, sorted; a folder that does not exist has none.
	List(dir string) ([]string, error)
	// MkdirAll creates a folder and the ones above it.
	MkdirAll(path string) error
	// ReadLimited returns a file of at most max bytes, and an error for a larger one.
	ReadLimited(path string, max int64) (string, error)
}

// TaskResult is the outcome of one `mise run`.
type TaskResult struct {
	Code     int
	Output   string
	TimedOut bool
}

// ErrNoMise reports that mise is not installed.
var ErrNoMise = errors.New("mise not found in PATH")

// Tasks runs a mise task in a directory, standard output and error merged.
type Tasks interface {
	Run(dir, task string, timeoutSeconds int) (TaskResult, error)
	// RunWith runs the task with more variables in its environment.
	RunWith(dir, task string, env []string, timeoutSeconds int) (TaskResult, error)
}

// Verifier says whether the check proof of a repository holds for its HEAD; when it does not,
// reasons says why.
type Verifier interface {
	Verify(repo string) (ok bool, reasons string)
}
