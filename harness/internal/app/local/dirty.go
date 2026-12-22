package local

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/Wihrt/mise/harness/internal/domain"
)

// Git runs git in a directory and returns its exit code and standard output.
type Git interface {
	Run(dir string, args ...string) (code int, stdout string)
}

// FileTypes tells the type of a file.
type FileTypes interface {
	IsCharDevice(path string) bool
}

// Dirty tells which paths of a working tree are modified.
type Dirty struct {
	git    Git
	types  FileTypes
	stdout io.Writer
}

// NewDirty builds the use case.
func NewDirty(g Git, t FileTypes, stdout io.Writer) *Dirty {
	return &Dirty{git: g, types: t, stdout: stdout}
}

// Run prints one line per modified path of the tree of repo and returns 1, or nothing and 0 for a clean tree,
// or 2 when repo is not in a git repository or git status fails.
func (d *Dirty) Run(repo string) (int, error) {
	code, top := d.git.Run(repo, "rev-parse", "--show-toplevel")
	if code != 0 {
		return 2, fmt.Errorf("%s is not in a git repository", repo)
	}
	top = strings.TrimSpace(top)
	code, status := d.git.Run(repo, "status", "--porcelain", "-uall")
	if code != 0 {
		return 2, fmt.Errorf("git status failed in %s", repo)
	}
	paths := domain.DirtyPaths(status, func(path string) bool { return d.types.IsCharDevice(filepath.Join(top, path)) })
	for _, p := range paths {
		_, _ = fmt.Fprintln(d.stdout, p)
	}
	if len(paths) > 0 {
		return 1, nil
	}
	return 0, nil
}
