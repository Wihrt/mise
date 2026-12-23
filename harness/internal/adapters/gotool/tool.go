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
	// tmp is the GOTMPDIR of the environment, "" when it has none.
	tmp string
}

// New builds the adapter.
func New(ctx context.Context) Tool { return Tool{ctx: ctx, tmp: os.Getenv("GOTMPDIR")} }

// unspoken are the variables that name the verdict of a suite or the files the pass writes: the tests a go command runs
// under a replaced body must not speak for the pass.
var unspoken = []string{"CHECK_REPORT_DIR", "MISE_TASK_NAME", "CHECK_JUNIT", "GITHUB_STEP_SUMMARY"}

// environment is the one of a go command run in dir: -mod=mod, which would write go.mod, is left out of GOFLAGS, and
// the unspoken variables are left out.
func environment(environ []string, dir string) []string {
	var env []string
	for _, kv := range environ {
		if name, _, _ := strings.Cut(kv, "="); slices.Contains(unspoken, name) {
			continue
		}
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
// folder of its own, where go builds, is removed: a go that is killed does not clean it. That folder is made in the
// GOTMPDIR of the environment when there is one.
func (t Tool) run(dir string, timeout time.Duration, keep bool, args ...string) (stdout, stderr string, err error) {
	tmp, err := os.MkdirTemp(t.tmp, "qg-go-")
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

// list runs `go list` on one package and reads the fields asked for; a package go cannot load is not an error.
func (t Tool) list(dir, pkg, fields string, into any) error {
	stdout, stderr, err := t.run(dir, buildTimeout, true, "list", "-e", "-find", "-json="+fields, pkg)
	if err != nil {
		return fmt.Errorf("go list %s: %w: %s", pkg, err, strings.TrimSpace(stderr))
	}
	if err := json.Unmarshal([]byte(stdout), into); err != nil {
		return fmt.Errorf("go list %s: %w", pkg, err)
	}
	return nil
}

// target is how go is asked for the package of a folder. Under vendor/, it compiles a package under its import path, and
// refuses the folder of one that modules.txt does not list: the import path is taken when it leads to the folder.
func (t Tool) target(dir, pkg string) (string, error) {
	name, vendored := strings.CutPrefix(pkg, "./vendor/")
	if !vendored {
		return pkg, nil
	}
	var found struct{ Dir string }
	if err := t.list(dir, name, "Dir", &found); err != nil {
		return "", err
	}
	if found.Dir == filepath.Join(dir, pkg) {
		return name, nil
	}
	return pkg, nil
}

// Compiles says whether a build of the package of file, a path from dir, takes it.
func (t Tool) Compiles(dir, file string) (bool, error) {
	folder, err := t.target(dir, "./"+path.Dir(file))
	if err != nil {
		return false, err
	}
	var pkg struct{ GoFiles, CgoFiles []string }
	if err := t.list(dir, folder, "GoFiles,CgoFiles", &pkg); err != nil {
		return false, err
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
	pkg, err := t.target(dir, pkg)
	if err != nil {
		return false
	}
	for _, command := range [][]string{{"build"}, {"test", "-c", "-vet=off"}} {
		if _, _, err := t.run(dir, buildTimeout, false, args(overlay, pkg, append(command, "-o", os.DevNull)...)...); err != nil {
			return false
		}
	}
	return true
}

// Test runs the tests of the package. Red, or still running after the timeout, is not an error.
func (t Tool) Test(dir, pkg, overlay string, timeout time.Duration) (bool, error) {
	pkg, err := t.target(dir, pkg)
	if err != nil {
		return false, err
	}
	_, _, err = t.run(dir, timeout, false, args(overlay, pkg, "test", "-vet=off", "-count=1", "-failfast")...)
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
