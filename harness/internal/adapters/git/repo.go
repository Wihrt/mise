// Package git answers questions about a repository by running git.
package git

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Wihrt/mise/harness/internal/domain/factory"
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

// Subjects lists the subjects of the commits of base..HEAD, newest first.
func (r *Repo) Subjects(dir, base string) ([]string, error) {
	out, ok := run(dir, "log", "--format=%s", base+"..HEAD")
	if !ok {
		return nil, fmt.Errorf("git log %s..HEAD failed", base)
	}
	if out == "" {
		return nil, nil
	}
	return strings.Split(out, "\n"), nil
}

// Config is the value of a configuration key of the repository, and false when it is not set.
func (r *Repo) Config(dir, key string) (string, bool) {
	return run(dir, "config", "--get", key)
}

// AddedFiles lists the files under prefix that base..HEAD adds, relative to the repository root.
func (r *Repo) AddedFiles(dir, base, prefix string) ([]string, error) {
	out, ok := run(dir, "diff", "--name-only", "--diff-filter=A", base, "HEAD", "--", prefix)
	if !ok {
		return nil, fmt.Errorf("git diff %s HEAD failed", base)
	}
	return strings.Fields(out), nil
}

// HeadTree is the tree object of HEAD.
func (r *Repo) HeadTree(dir string) (string, error) {
	out, ok := run(dir, "rev-parse", "HEAD^{tree}")
	if !ok {
		return "", fmt.Errorf("git rev-parse HEAD^{tree} failed in %s", dir)
	}
	return out, nil
}

// Status is the porcelain status of the work tree, untracked files included.
func (r *Repo) Status(dir string) (string, error) {
	out, ok := run(dir, "status", "--porcelain")
	if !ok {
		return "", fmt.Errorf("git status failed in %s", dir)
	}
	return out, nil
}

// WriteState writes content to the file name of the git directory, which is a file, not a folder, in a linked worktree.
func (r *Repo) WriteState(dir, name, content string) error {
	path, ok := run(dir, "rev-parse", "--path-format=absolute", "--git-path", name)
	if !ok {
		return fmt.Errorf("git rev-parse --git-path %s failed in %s", name, dir)
	}
	return os.WriteFile(path, []byte(content), 0o600)
}

// LastSubject is the subject of the last commit.
func (r *Repo) LastSubject(dir string) (string, error) {
	out, ok := run(dir, "log", "-1", "--format=%s")
	if !ok {
		return "", fmt.Errorf("git log -1 failed in %s", dir)
	}
	return out, nil
}

// ReadState is the first line of the file name of the git directory, and an error when it is absent or empty.
func (r *Repo) ReadState(dir, name string) (string, error) {
	path, ok := run(dir, "rev-parse", "--path-format=absolute", "--git-path", name)
	if !ok {
		return "", fmt.Errorf("git rev-parse --git-path %s failed in %s", name, dir)
	}
	b, err := os.ReadFile(path) //nolint:gosec // G304: path comes from git rev-parse
	if err != nil {
		return "", err
	}
	v := strings.TrimSpace(string(b))
	if v == "" {
		return "", fmt.Errorf("%s is empty", path)
	}
	return v, nil
}

// Commits lists the commits of base..HEAD, oldest first, with their first parent and subject.
func (r *Repo) Commits(dir, base string) ([]factory.Commit, error) {
	out, ok := run(dir, "log", "--reverse", "--format=%H\t%P\t%s", base+"..HEAD")
	if !ok {
		return nil, fmt.Errorf("git log %s..HEAD failed", base)
	}
	var commits []factory.Commit
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		f := strings.SplitN(line, "\t", 3)
		commits = append(commits, factory.Commit{Sha: f[0], Parent: strings.Fields(f[1])[0], Subject: f[2]})
	}
	return commits, nil
}

// ReadStateOrEmpty is the content of the file name of the git directory, and "" when it is absent.
func (r *Repo) ReadStateOrEmpty(dir, name string) (string, error) {
	path, ok := run(dir, "rev-parse", "--path-format=absolute", "--git-path", name)
	if !ok {
		return "", fmt.Errorf("git rev-parse --git-path %s failed in %s", name, dir)
	}
	b, err := os.ReadFile(path) //nolint:gosec // G304: path comes from git rev-parse
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return string(b), err
}
