// Package git answers questions about a repository by running git.
package git

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Repo reads the state of the repository a directory belongs to.
type Repo struct{}

// NewRepo builds the adapter.
func NewRepo() *Repo { return &Repo{} }

// run returns git's trimmed output, and whether it succeeded.
func run(dir string, args ...string) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// The subcommands are fixed by this package; only the directory and the path come from the hook input.
	out, err := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...).Output() //nolint:gosec // G204
	return strings.TrimSpace(string(out)), err == nil
}

// Exists reports whether dir is a directory.
func (r *Repo) Exists(dir string) bool {
	info, err := os.Stat(dir)
	return err == nil && info.IsDir()
}

// InMainCheckout reports a directory in the main checkout of a repository that
// has commits; false outside git, in a linked worktree or in an empty repository.
func (r *Repo) InMainCheckout(dir string) bool {
	if inside, ok := run(dir, "rev-parse", "--is-inside-work-tree"); !ok || inside != "true" {
		return false
	}
	if _, ok := run(dir, "rev-parse", "--verify", "--quiet", "HEAD"); !ok {
		return false
	}
	gitDir, ok1 := run(dir, "rev-parse", "--path-format=absolute", "--git-dir")
	common, ok2 := run(dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	return ok1 && ok2 && gitDir == common
}

// Ignored reports whether git ignores path.
func (r *Repo) Ignored(dir, path string) bool {
	_, ok := run(dir, "check-ignore", "-q", path)
	return ok
}

// Default is the default branch: origin/HEAD, else main or master.
func (r *Repo) Default(dir string) string {
	if ref, ok := run(dir, "symbolic-ref", "--short", "refs/remotes/origin/HEAD"); ok {
		return strings.TrimPrefix(ref, "origin/")
	}
	for _, b := range []string{"main", "master"} {
		if _, ok := run(dir, "show-ref", "--verify", "--quiet", "refs/heads/"+b); ok {
			return b
		}
	}
	return ""
}

// Current is the checked-out branch, or "" on a detached HEAD.
func (r *Repo) Current(dir string) string {
	branch, _ := run(dir, "symbolic-ref", "--short", "HEAD")
	return branch
}

// Toplevel is the root of the work tree dir belongs to, and false outside one.
func (r *Repo) Toplevel(dir string) (string, bool) {
	top, ok := run(dir, "rev-parse", "--show-toplevel")
	return top, ok && top != ""
}

// CommonDir is the git directory shared by every work tree of dir's repository, and false outside one.
func (r *Repo) CommonDir(dir string) (string, bool) {
	common, ok := run(dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	return common, ok
}

// WorktreeHome is <main checkout>/.claude/worktrees, the root of dir's worktree, and whether dir is in a
// linked worktree of a repository with an origin remote that lies outside it.
func (r *Repo) WorktreeHome(dir string) (home, root string, misplaced bool) {
	gitDir, ok1 := run(dir, "rev-parse", "--path-format=absolute", "--git-dir")
	common, ok2 := run(dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	top, ok3 := run(dir, "rev-parse", "--show-toplevel")
	if !ok1 || !ok2 || !ok3 || gitDir == common {
		return "", "", false
	}
	if _, ok := run(dir, "remote", "get-url", "origin"); !ok {
		return "", "", false
	}
	mainRoot, err := filepath.EvalSymlinks(filepath.Dir(common))
	if err != nil {
		return "", "", false
	}
	top, err = filepath.EvalSymlinks(top)
	if err != nil {
		return "", "", false
	}
	home = filepath.Join(mainRoot, ".claude", "worktrees")
	return home, top, !strings.HasPrefix(top, home+string(filepath.Separator))
}

// ChangedFiles lists the files changed between base and HEAD, relative to dir. It fails when base is
// not an ancestor of HEAD.
func (r *Repo) ChangedFiles(dir, base string) ([]string, error) {
	if _, ok := run(dir, "merge-base", "--is-ancestor", base, "HEAD"); !ok {
		return nil, fmt.Errorf("%s is not an ancestor of HEAD", base)
	}
	out, ok := run(dir, "diff", "--name-only", "--relative", base+"...HEAD")
	if !ok {
		return nil, fmt.Errorf("git diff %s...HEAD failed", base)
	}
	return strings.Fields(out), nil
}

// TrackedFiles lists the files git tracks under dir, relative to dir, the deleted ones included.
func (r *Repo) TrackedFiles(dir string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", "-C", dir, "ls-files", "-z").Output() //nolint:gosec // G204: fixed subcommand
	if err != nil {
		return nil, fmt.Errorf("git ls-files in %s: %w", dir, err)
	}
	var files []string
	for _, f := range strings.Split(string(out), "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}
	return files, nil
}

// Prefix is the path of dir relative to the root of its work tree: "" at the root, else ending in "/".
func (r *Repo) Prefix(dir string) (string, bool) {
	return run(dir, "rev-parse", "--show-prefix")
}
