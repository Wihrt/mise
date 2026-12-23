// Package gotool runs the go command on a module, with files replaced by an overlay: the module is never written.
package gotool

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

// buildTimeout bounds a go command that runs no test.
const buildTimeout = 10 * time.Minute

// Tool is the go command of the PATH.
type Tool struct {
	// ctx ends every command when the process is interrupted.
	ctx context.Context
}

// New builds the adapter.
func New(ctx context.Context) Tool { return Tool{ctx: ctx} }

// environment is the one of a go command run in dir: -mod=mod, which would write go.mod, is left out of GOFLAGS.
func environment(environ []string, dir string) []string {
	var env []string
	for _, kv := range environ {
		if flags, ok := strings.CutPrefix(kv, "GOFLAGS="); ok {
			kept := slices.DeleteFunc(strings.Fields(flags), func(f string) bool { return f == "-mod=mod" || f == "--mod=mod" })
			kv = "GOFLAGS=" + strings.Join(kept, " ")
		}
		env = append(env, kv)
	}
	return append(env, "PWD="+dir)
}

// run runs `go <args>` in dir. It returns its standard output and error when keep, nothing else: a command that prints
// a lot costs nothing. Past the timeout, or once the command ended, everything it started is killed, and the temporary
// folder of its own, where go builds, is removed: a go that is killed does not clean it.
func (t Tool) run(dir string, timeout time.Duration, keep bool, args ...string) (stdout, stderr string, err error) {
	tmp, err := os.MkdirTemp("", "qg-go-")
	if err != nil {
		return "", "", err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	ctx, cancel := context.WithTimeout(t.ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", args...) //nolint:gosec // G204: go, on the packages of the repository under judgement
	var out, errs bytes.Buffer
	cmd.Dir, cmd.Env = dir, append(environment(os.Environ(), dir), "GOTMPDIR="+tmp)
	if keep {
		cmd.Stdout, cmd.Stderr = &out, &errs
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = 2 * time.Second
	err = cmd.Run()
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	return out.String(), errs.String(), err
}

// Compiles says whether a build of the package of file, a path from dir, takes it.
func (t Tool) Compiles(dir, file string) (bool, error) {
	folder := "./" + path.Dir(file)
	stdout, stderr, err := t.run(dir, buildTimeout, true, "list", "-e", "-find", "-json=GoFiles,CgoFiles", folder)
	if err != nil {
		return false, fmt.Errorf("go list %s: %w: %s", folder, err, strings.TrimSpace(stderr))
	}
	var pkg struct{ GoFiles, CgoFiles []string }
	if err := json.Unmarshal([]byte(stdout), &pkg); err != nil {
		return false, fmt.Errorf("go list %s: %w", folder, err)
	}
	return slices.Contains(append(pkg.GoFiles, pkg.CgoFiles...), path.Base(file)), nil
}

// Overlay writes in a folder of the system what replaces the file at path, and the overlay file go reads.
func (t Tool) Overlay(file, source string) (string, func(), error) {
	dir, err := os.MkdirTemp("", "qg-overlay-")
	if err != nil {
		return "", nil, err
	}
	remove := func() { _ = os.RemoveAll(dir) }
	replacement, overlay := filepath.Join(dir, filepath.Base(file)), filepath.Join(dir, "overlay.json")
	// A map of strings always encodes.
	list, _ := json.Marshal(map[string]map[string]string{"Replace": {file: replacement}})
	if err := errors.Join(os.WriteFile(replacement, []byte(source), 0o600), os.WriteFile(overlay, list, 0o600)); err != nil {
		remove()
		return "", nil, err
	}
	return overlay, remove, nil
}

// args are those of a go command on a package, under an overlay when there is one.
func args(overlay, pkg string, command ...string) []string {
	if overlay != "" {
		command = append(command, "-overlay="+overlay)
	}
	return append(command, pkg)
}

// Build says whether the package compiles, and its test binary with it: a test file may take away what a replacement
// needs, and tests that do not compile say nothing of it.
func (t Tool) Build(dir, pkg, overlay string) bool {
	for _, command := range [][]string{{"build"}, {"test", "-c", "-vet=off"}} {
		if _, _, err := t.run(dir, buildTimeout, false, args(overlay, pkg, append(command, "-o", os.DevNull)...)...); err != nil {
			return false
		}
	}
	return true
}

// Test runs the tests of the package. Red, or still running after the timeout, is not an error.
func (t Tool) Test(dir, pkg, overlay string, timeout time.Duration) (bool, error) {
	_, _, err := t.run(dir, timeout, false, args(overlay, pkg, "test", "-vet=off", "-count=1", "-failfast")...)
	var exit *exec.ExitError
	switch {
	case t.ctx.Err() != nil:
		return false, fmt.Errorf("go test %s: %w", pkg, t.ctx.Err())
	case err == nil:
		return true, nil
	case errors.As(err, &exit):
		return false, nil
	}
	return false, fmt.Errorf("go test %s: %w", pkg, err)
}
