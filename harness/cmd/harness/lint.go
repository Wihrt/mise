package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/Wihrt/mise/harness/internal/adapters/policyfile"
	"github.com/Wihrt/mise/harness/internal/app/lint"
	"github.com/Wihrt/mise/harness/internal/domain"
)

// runLint runs `harness lint <claude|unicode|barrier> [--root <dir>] [--policy <path>]`: one line per problem, exit 1 when there is one.
func runLint(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	if len(args) < 1 {
		_, _ = fmt.Fprintln(stderr, usage)
		return 2
	}
	tool, rest := args[0], args[1:]
	if tool != "claude" && tool != "unicode" && tool != "barrier" {
		_, _ = fmt.Fprintln(stderr, usage)
		return 2
	}
	flags := flag.NewFlagSet("lint "+tool, flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", ".", "repository root")
	policy := flags.String("policy", getenv("HOME")+"/.config/harness/barrier.toml", "declared barrier policy")
	if err := flags.Parse(rest); err != nil {
		_, _ = fmt.Fprintln(stderr, usage)
		return 2
	}
	if tool == "barrier" {
		declared, err := policyfile.Read(*policy)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "harness: %v\n", err)
			return 2
		}
		return report(tool, lint.Barrier(*policy, declared, getenv("HOME")), stdout)
	}
	repo := os.DirFS(*root)
	if tool == "unicode" {
		return report(tool, lint.Unicode(repo, flags.Args()), stdout)
	}
	return report(tool, lint.Claude(repo, hookNames), stdout)
}

// report prints the problems of a lint and returns its exit code.
func report(tool string, problems []domain.Problem, stdout io.Writer) int {
	for _, p := range problems {
		_, _ = fmt.Fprintln(stdout, p.String(tool))
	}
	if len(problems) > 0 {
		return 1
	}
	return 0
}
