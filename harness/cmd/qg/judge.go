package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/Wihrt/mise/harness/internal/adapters/fsys"
	"github.com/Wihrt/mise/harness/internal/adapters/git"
	"github.com/Wihrt/mise/harness/internal/app/gate"
	"github.com/Wihrt/mise/harness/internal/app/local"
	"github.com/Wihrt/mise/harness/internal/app/quality"
	"github.com/Wihrt/mise/harness/internal/domain/rules"
)

// What the gates on changed functions share: their command line, their output and their control of `qg run`.

// judgement plays a gate: its lines, and whether it refuses nothing.
type judgement func(ctx context.Context, o gate.Range) ([]string, bool, error)

// parseRange reads the command line of a gate that takes a base and a repository.
func parseRange(name string, args []string) (gate.Range, error) {
	var o gate.Range
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.Base, "base", "", "git revision the merge request starts from")
	fs.StringVar(&o.Repo, "repo", ".", "repository")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if fs.NArg() > 0 {
		return o, fmt.Errorf("unrecognized arguments: %s", strings.Join(fs.Args(), " "))
	}
	if o.Base == "" {
		return o, errors.New("--base is required")
	}
	return o, nil
}

// runJudgement runs a gate: PASS exit 0, FAIL exit 1, or FAIL exit 2 when it cannot conclude.
func runJudgement(judge judgement, o gate.Range, stdout io.Writer) int {
	// An interrupted run still stops what it started and removes its overlays.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	lines, ok, err := committed(ctx, judge, o)
	if err == nil {
		err = ctx.Err()
	}
	switch {
	case err != nil:
		return cannotConclude(stdout, err)
	case !ok:
		_, _ = fmt.Fprintln(stdout, strings.Join(append(lines, "FAIL"), "\n"))
		return 1
	}
	_, _ = fmt.Fprintln(stdout, strings.Join(append(lines, "PASS"), "\n"))
	return 0
}

// cannotConclude answers a gate that cannot judge: ERROR, FAIL, exit 2.
func cannotConclude(stdout io.Writer, err error) int {
	_, _ = fmt.Fprintf(stdout, "ERROR: %s\nFAIL\n", rules.Escape(err.Error()))
	return 2
}

// committed judges a tree that is its commit: the functions are read from HEAD, and the tests run on the disk.
func committed(ctx context.Context, judge judgement, o gate.Range) ([]string, bool, error) {
	var modified strings.Builder
	status, err := local.NewDirty(git.NewRunner(), fsys.New(), &modified).Run(o.Repo)
	if err != nil {
		return nil, false, err
	}
	if status != 0 {
		return nil, false, fmt.Errorf("the working tree is modified, commit first: %s", strings.Join(strings.Fields(modified.String()), ", "))
	}
	if err := resolve(o.Repo, &o.Base); err != nil {
		return nil, false, err
	}
	return judge(ctx, o)
}

// judgementControl is a gate as a control of `qg run`, which has already judged the tree.
func judgementControl(ctx context.Context, name string, judge judgement, o gate.Range) quality.Control {
	return quality.Control{Name: name, Run: func() quality.Verdict {
		lines, ok, err := judge(ctx, o)
		switch {
		case err != nil:
			return quality.Verdict{Broken: true, Lines: []string{"ERROR: " + name + ": " + rules.Escape(err.Error())}}
		case !ok:
			return quality.Verdict{State: quality.Fail, Lines: lines}
		}
		return quality.Verdict{State: quality.Pass, Lines: lines}
	}}
}
