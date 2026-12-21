package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/Wihrt/mise/harness/internal/adapters/git"
	"github.com/Wihrt/mise/harness/internal/adapters/policyfile"
	"github.com/Wihrt/mise/harness/internal/adapters/srt"
	"github.com/Wihrt/mise/harness/internal/app/barrier"
	"github.com/Wihrt/mise/harness/internal/domain"
)

// runBarrier runs `harness barrier run --agent opencode [--policy <path>] -- <command> [args]`, which replaces the
// process by the command under srt, or `harness barrier policy --agent opencode [--policy <path>]`: the srt settings on stdout.
// Outside a git repository it fails with code 2 and writes nothing to stdout.
func runBarrier(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	var sub string
	var rest []string
	if len(args) > 0 {
		sub, rest = args[0], args[1:]
	}
	if sub != "policy" && sub != "run" {
		_, _ = fmt.Fprintln(stderr, usage)
		return 2
	}
	home := getenv("HOME")
	flags := flag.NewFlagSet("barrier "+sub, flag.ContinueOnError)
	flags.SetOutput(stderr)
	agent := flags.String("agent", "", "agent the settings are for (opencode)")
	path := flags.String("policy", home+"/.config/harness/barrier.toml", "declared policy")
	if err := flags.Parse(rest); err != nil || *agent != "opencode" {
		_, _ = fmt.Fprintln(stderr, usage)
		return 2
	}
	repo := git.NewRepo()
	if sub == "run" {
		return runUnderBarrier(flags.Args(), *path, home, stderr, repo)
	}
	if flags.NArg() > 0 {
		_, _ = fmt.Fprintln(stderr, usage)
		return 2
	}
	if err := barrier.NewPolicy(policyReader{}, repo, srt.Encode, home, sessionDir()).Run(".", *path, stdout); err != nil {
		_, _ = fmt.Fprintf(stderr, "harness: %v\n", err)
		return 2
	}
	return 0
}

// policyReader adapts policyfile.Read to the barrier use case.
type policyReader struct{}

func (policyReader) Read(path string) (domain.Policy, error) { return policyfile.Read(path) }

// runUnderBarrier replaces the process by command under the barrier. It returns only on failure: 127 when the
// command is not found, 2 otherwise.
func runUnderBarrier(command []string, policy, home string, stderr io.Writer, repo *git.Repo) int {
	if len(command) == 0 {
		_, _ = fmt.Fprintln(stderr, usage)
		return 2
	}
	err := barrier.NewRun(policyReader{}, repo, srt.Encode, srt.NewLauncher(), home, sessionDir()).Run(".", policy, command, os.Environ())
	_, _ = fmt.Fprintf(stderr, "harness: %v\n", err)
	if errors.Is(err, barrier.ErrNotFound) {
		return 127
	}
	return 2
}

// sessionDir is the session socket directory of the user who launches the command.
func sessionDir() string { return fmt.Sprintf("/run/user/%d", os.Getuid()) }
