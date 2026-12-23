package main

import (
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/Wihrt/mise/harness/internal/app"
	"github.com/Wihrt/mise/harness/internal/app/lint"
	"github.com/Wihrt/mise/harness/internal/domain"
	"github.com/Wihrt/mise/harness/internal/domain/rules"
)

// runLint runs `qg lint <claude|unicode> [--root <dir>]`: one line per problem, exit 1 when there is one.
func runLint(args []string, stdout, stderr io.Writer) int {
	if len(args) < 1 {
		_, _ = fmt.Fprintln(stderr, usage)
		return 2
	}
	tool, rest := args[0], args[1:]
	if asksHelp(tool) {
		return help(stdout, usage)
	}
	if tool != "claude" && tool != "unicode" {
		_, _ = fmt.Fprintln(stderr, usage)
		return 2
	}
	flags := flag.NewFlagSet("lint "+tool, flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", ".", "repository root")
	if err := flags.Parse(rest); err != nil {
		_, _ = fmt.Fprintln(stderr, usage)
		return parseFailed(err)
	}
	repo := os.DirFS(*root)
	if info, err := fs.Stat(repo, "."); err != nil || !info.IsDir() {
		_, _ = fmt.Fprintf(stderr, "qg lint: --root %s is not a folder\n", rules.Escape(*root))
		return 2
	}
	if tool == "unicode" {
		return report(tool, lint.Unicode(repo, flags.Args()), stdout)
	}
	return report(tool, lint.Claude(repo, app.HookNames), stdout)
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
