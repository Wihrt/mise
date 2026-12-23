// Package mise runs mise tasks and reads mise.toml.
package mise

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/Wihrt/mise/harness/internal/app/gate"
)

// Runner runs `mise run <task>`.
type Runner struct{ environ []string }

// NewRunner builds the adapter over the process environment.
func NewRunner() *Runner { return &Runner{environ: slices.DeleteFunc(os.Environ(), skipsATask)} }

// skipsATask says whether a variable tells mise to report a task it does not run.
func skipsATask(kv string) bool {
	name, _, _ := strings.Cut(kv, "=")
	return name == "MISE_TASK_SKIP" || name == "MISE_TASK_SKIP_DEPENDS"
}

// goEnv returns the environment with -count=1 in GOFLAGS: go's test cache must
// not hide source changes.
func goEnv(environ []string) []string {
	env, flags := []string{}, []string{}
	for _, kv := range environ {
		if v, ok := strings.CutPrefix(kv, "GOFLAGS="); ok {
			flags = strings.Fields(v)
			continue
		}
		env = append(env, kv)
	}
	if !slices.Contains(flags, "-count=1") {
		flags = append(flags, "-count=1")
	}
	return append(env, "GOFLAGS="+strings.Join(flags, " "))
}

// Run runs the task in dir, standard output and error merged. Past the
// timeout the task and its children are killed.
func (r *Runner) Run(dir, task string, timeoutSeconds int) (gate.TaskResult, error) {
	return r.RunWith(dir, task, nil, timeoutSeconds)
}

// RunWith is Run with the variables env added to the environment of the task.
func (r *Runner) RunWith(dir, task string, env []string, timeoutSeconds int) (gate.TaskResult, error) {
	path, err := exec.LookPath("mise")
	if err != nil {
		return gate.TaskResult{}, gate.ErrNoMise
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutSeconds)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "run", task) //nolint:gosec // G204: the task is the one the gate is asked to judge
	var out bytes.Buffer
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = dir, append(goEnv(r.environ), env...), &out, &out
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 2 * time.Second
	err = cmd.Run()
	text := strings.ToValidUTF8(out.String(), "�")
	if ctx.Err() != nil {
		return gate.TaskResult{Code: 124, Output: text, TimedOut: true}, nil
	}
	var exit *exec.ExitError
	switch {
	case err == nil:
		return gate.TaskResult{Output: text}, nil
	case errors.As(err, &exit):
		code := exit.ExitCode()
		if ws, ok := exit.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			code = -int(ws.Signal())
		}
		return gate.TaskResult{Code: code, Output: text}, nil
	default:
		return gate.TaskResult{}, err
	}
}

// drainDelay is how long the output of a `mise run` that ended is still waited for: a process it left behind may hold it.
var drainDelay = time.Minute

// Exec runs `mise run <args>` in dir, standard output and error copied to out as they come. When ctx ends, the tasks and
// their children are killed. It returns the exit code, negative for a signal.
func (r *Runner) Exec(ctx context.Context, dir string, args []string, out io.Writer) (int, error) {
	path, err := exec.LookPath("mise")
	if err != nil {
		return 0, gate.ErrNoMise
	}
	cmd := exec.CommandContext(ctx, path, append([]string{"run"}, args...)...) //nolint:gosec // G204: the tasks are those the repository names for its gate
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = dir, r.environ, out, out
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = drainDelay
	err = cmd.Run()
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		return exit.ExitCode(), nil
	// ErrWaitDelay: mise ended in success, only its output stayed open.
	case err == nil || errors.Is(err, exec.ErrWaitDelay):
		return 0, nil
	}
	return 0, err
}

// Stream runs the task in dir with the arguments, the environment untouched, copying standard output
// and error to out as they come. It returns the exit code, 127 when mise cannot be started.
func (r *Runner) Stream(dir, task string, args []string, out io.Writer) int {
	path, err := exec.LookPath("mise")
	if err != nil {
		return 127
	}
	cmd := exec.CommandContext(context.Background(), path, append([]string{"run", task}, args...)...) //nolint:gosec // G204: the task is the one the proof is asked for
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = dir, r.environ, out, out
	err = cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode()
	}
	if err != nil {
		return 127
	}
	return 0
}
