package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/Wihrt/mise/harness/internal/app/lint"
	"github.com/Wihrt/mise/harness/internal/domain"
)

// runLint runs `harness lint <claude> [--root <dir>]`: one line per problem, exit 1 when there is one.
func runLint(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "claude" {
		_, _ = fmt.Fprintln(stderr, usage)
		return 2
	}
	flags := flag.NewFlagSet("lint "+args[0], flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", ".", "repository root")
	if err := flags.Parse(args[1:]); err != nil {
		_, _ = fmt.Fprintln(stderr, usage)
		return 2
	}
	return report(args[0], lint.Claude(os.DirFS(*root), hookNames), stdout)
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
