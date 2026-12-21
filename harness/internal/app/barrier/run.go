package barrier

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"github.com/Wihrt/mise/harness/internal/domain"
)

// ErrNotFound is returned when the command to run does not exist.
var ErrNotFound = errors.New("command not found")

// Launcher starts commands under the sandbox runtime.
type Launcher interface {
	// TempDir creates a directory the sandboxed command may use as its TMPDIR.
	TempDir() (string, error)
	// MakeDir creates a directory and its parents; a write path that does not exist is not opened by the sandbox.
	MakeDir(dir string) error
	// Exists reports whether the sandboxed command can be found.
	Exists(command string) bool
	// Children lists the names inside a directory.
	Children(dir string) []string
	// Present reports whether a file or directory exists at path.
	Present(path string) bool
	// GlobalExcludes is the content of the user's global git ignore file, empty when there is none.
	GlobalExcludes() string
	// WriteFile writes content to dir/name and returns its path.
	WriteFile(dir, name, content string) (string, error)
	// Exec replaces the process by the command under the sandbox with these settings; it returns only on failure.
	Exec(settings []byte, command, env []string) error
}

// RunRepo is a Repo that also tells where in the repository a directory lies.
type RunRepo interface {
	Repo
	// Prefix is the path of dir relative to the root of its repository: "" at the root, else ending in "/".
	Prefix(dir string) (string, bool)
}

// Run is the `barrier run` use case.
type Run struct {
	policies Policies
	repo     RunRepo
	encode   Encoder
	launcher Launcher
	home     string
	session  string
}

// NewRun builds the use case for a user whose home is home and whose session socket directory is session.
func NewRun(policies Policies, repo RunRepo, encode Encoder, launcher Launcher, home, session string) *Run {
	return &Run{policies: policies, repo: repo, encode: encode, launcher: launcher, home: home, session: session}
}

// Run replaces the process by command, started in dir under the settings of the policy at path. env is the
// environment of the command, to which the policy's variables and (these winning)  TMPDIR, CLAUDE_CODE_TMPDIR (srt overrides TMPDIR with it) and MISE_IGNORED_CONFIG_PATHS are added.
func (r *Run) Run(dir, path string, command, env []string) error {
	if !r.launcher.Exists(command[0]) {
		return fmt.Errorf("%w: %s", ErrNotFound, command[0])
	}
	root, ok := r.repo.Toplevel(dir)
	if !ok {
		return ErrNotARepository
	}
	common, ok := r.repo.CommonDir(dir)
	if !ok {
		return ErrNotARepository
	}
	policy, err := r.policies.Read(path)
	if err != nil {
		return err
	}
	tmp, err := r.launcher.TempDir()
	if err != nil {
		return err
	}
	for _, w := range policy.WritePaths(r.home) {
		if err := r.launcher.MakeDir(w); err != nil {
			return err
		}
	}
	computed := domain.Compute(policy, domain.Facts{Home: r.home, WorkRoot: root, GitCommonDir: common, TmpDir: tmp, SessionDir: r.session})
	computed.AllowRead = domain.ReopenAround(computed.AllowRead, computed.AllowWrite, r.launcher.Children)
	var settings bytes.Buffer
	if err := r.encode(&settings, computed); err != nil {
		return err
	}
	prefix, ok := r.repo.Prefix(dir)
	if !ok {
		return ErrNotARepository
	}
	patterns := domain.MaskExcludes(prefix, func(name string) bool { return r.launcher.Present(root + "/" + prefix + name) })
	excludes, err := r.launcher.WriteFile(tmp, "git-excludes", r.launcher.GlobalExcludes()+"\n"+strings.Join(patterns, "\n")+"\n")
	if err != nil {
		return err
	}
	env = withVars(env, policy.ExpandedEnv(r.home))
	env = withVars(env, map[string]string{
		"GIT_CONFIG_COUNT":          "1",
		"GIT_CONFIG_KEY_0":          "core.excludesFile",
		"GIT_CONFIG_VALUE_0":        excludes,
		"TMPDIR":                    tmp,
		"CLAUDE_CODE_TMPDIR":        tmp,
		"MISE_IGNORED_CONFIG_PATHS": r.home + "/.config/mise/config.local.toml",
	})
	return r.launcher.Exec(settings.Bytes(), command, env)
}

// withVars returns env with each variable set, replacing any earlier value.
func withVars(env []string, vars map[string]string) []string {
	var out []string
	for _, e := range env {
		name, _, _ := strings.Cut(e, "=")
		if _, replaced := vars[name]; !replaced {
			out = append(out, e)
		}
	}
	for name, value := range vars {
		out = append(out, name+"="+value)
	}
	return out
}
