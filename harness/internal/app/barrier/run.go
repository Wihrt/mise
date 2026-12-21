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
	// Exists reports whether the sandboxed command can be found.
	Exists(command string) bool
	// Children lists the names inside a directory.
	Children(dir string) []string
	// Exec replaces the process by the command under the sandbox with these settings; it returns only on failure.
	Exec(settings []byte, command, env []string) error
}

// Run is the `barrier run` use case.
type Run struct {
	policies Policies
	repo     Repo
	encode   Encoder
	launcher Launcher
	home     string
}

// NewRun builds the use case for a user whose home is home.
func NewRun(policies Policies, repo Repo, encode Encoder, launcher Launcher, home string) *Run {
	return &Run{policies: policies, repo: repo, encode: encode, launcher: launcher, home: home}
}

// Run replaces the process by command, started in dir under the settings of the policy at path. env is the
// environment of the command, to which TMPDIR and MISE_IGNORED_CONFIG_PATHS are added.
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
	computed := domain.Compute(policy, domain.Facts{Home: r.home, WorkRoot: root, GitCommonDir: common, TmpDir: tmp})
	computed.AllowRead = domain.ReopenAround(computed.AllowRead, computed.AllowWrite, r.launcher.Children)
	var settings bytes.Buffer
	if err := r.encode(&settings, computed); err != nil {
		return err
	}
	env = withVars(env, map[string]string{
		"TMPDIR":                    tmp,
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
