package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"

	"github.com/Wihrt/mise/harness/internal/adapters/git"
	apprules "github.com/Wihrt/mise/harness/internal/app/rules"
	"github.com/Wihrt/mise/harness/internal/domain/rules"
)

// runRules implements `qg rules`: the changes to the rules, then PASS exit 0 or APPROVAL REQUIRED exit 1; ERROR and
// FAIL exit 2 when it cannot conclude.
func runRules(args []string, stdout io.Writer) int {
	changes, err := rulesChanges(args)
	if errors.Is(err, flag.ErrHelp) {
		return help(stdout, "usage: qg rules --base <rev> [--head <rev>] [--repo <dir>]")
	}
	if err != nil {
		_, _ = fmt.Fprintf(stdout, "ERROR: %s\nFAIL\n", rules.Escape(err.Error()))
		return 2
	}
	for _, c := range changes {
		_, _ = fmt.Fprintln(stdout, c.Line())
	}
	if slices.ContainsFunc(changes, rules.Change.NeedsApproval) {
		_, _ = fmt.Fprintln(stdout, "APPROVAL REQUIRED")
		return 1
	}
	_, _ = fmt.Fprintln(stdout, "PASS")
	return 0
}

// rulesChanges reads the command line and compares the two revisions.
func rulesChanges(args []string) ([]rules.Change, error) {
	flags := flag.NewFlagSet("rules", flag.ContinueOnError)
	// The error is printed on stdout with the verdict, escaped.
	flags.SetOutput(io.Discard)
	repo := flags.String("repo", ".", "repository to read")
	base := flags.String("base", "", "base revision: the comparison starts at its common ancestor with the head")
	head := flags.String("head", "HEAD", "revision under judgement")
	if err := flags.Parse(args); err != nil {
		return nil, err
	}
	if flags.NArg() > 0 {
		return nil, fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	if *base == "" {
		return nil, errors.New("--base is required")
	}
	return apprules.New(git.NewRunner()).Changes(*repo, *base, *head)
}
