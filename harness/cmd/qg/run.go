package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/Wihrt/mise/harness/internal/adapters/fsys"
	"github.com/Wihrt/mise/harness/internal/adapters/git"
	"github.com/Wihrt/mise/harness/internal/adapters/mise"
	"github.com/Wihrt/mise/harness/internal/app/check"
	appcriteria "github.com/Wihrt/mise/harness/internal/app/criteria"
	"github.com/Wihrt/mise/harness/internal/app/gate"
	"github.com/Wihrt/mise/harness/internal/app/quality"
	"github.com/Wihrt/mise/harness/internal/app/revision"
	apprules "github.com/Wihrt/mise/harness/internal/app/rules"
	domaincriteria "github.com/Wihrt/mise/harness/internal/domain/criteria"
	"github.com/Wihrt/mise/harness/internal/domain/evidence"
	"github.com/Wihrt/mise/harness/internal/domain/rules"
)

const runUsage = "usage: qg run --base <rev> [--repo <dir>]"

// parseRun reads the command line of `qg run`.
func parseRun(args []string) (quality.Options, error) {
	var o quality.Options
	fs := flag.NewFlagSet("qg run", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.Base, "base", "", "git revision the merge request starts from")
	fs.StringVar(&o.Repo, "repo", ".", "repository")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if fs.NArg() > 0 {
		return o, fmt.Errorf("unrecognized arguments: %s", fs.Arg(0))
	}
	if o.Base == "" {
		return o, errors.New("--base is required")
	}
	return o, nil
}

// miseEnv is the mise of the pass: what it resolves, and `mise run`. The runner is built at each run, so that the tasks
// see what the gate exported.
type miseEnv struct{}

func (miseEnv) Env(ctx context.Context, dir string) (map[string]string, error) {
	return mise.NewReader().Env(ctx, dir)
}

func (miseEnv) Configs(ctx context.Context, dir string, ignored []string) ([]string, error) {
	return mise.NewReader().Configs(ctx, dir, ignored)
}

func (miseEnv) TaskFiles(ctx context.Context, dir string) ([]string, error) {
	return mise.NewReader().TaskFiles(ctx, dir)
}

func (miseEnv) EnvSources(ctx context.Context, dir string) (map[string][]string, error) {
	return mise.NewReader().EnvSources(ctx, dir)
}

func (miseEnv) Redacted(ctx context.Context, dir string) ([]string, error) {
	return mise.NewReader().Redacted(ctx, dir)
}

func (miseEnv) Run(ctx context.Context, dir string, args []string, out io.Writer) (int, error) {
	return mise.NewRunner().Exec(ctx, dir, args, out)
}

// runQuality runs `qg run`: every control, then PASS exit 0, FAIL exit 1 or FAIL exit 2.
func runQuality(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	o, err := parseRun(args)
	if errors.Is(err, flag.ErrHelp) {
		return help(stdout, runUsage)
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "%s\nqg run: %v\n", runUsage, err)
		_, _ = fmt.Fprintln(stdout, "FAIL")
		return 2
	}
	// An interrupted pass still stops what it started, and ends in FAIL.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	deps := qualityDeps(ctx, stdout, stderr, getenv)
	deps.Gates = changedGates(ctx, o.Repo)
	return quality.New(deps).Run(o)
}

// changedGates are the gates on the code of the merge request: those on complexity and on production code in test
// folders read the commits only, the bodies one runs the tests of the repository.
func changedGates(ctx context.Context, repo string) func(base, head string) (static, late []quality.Control) {
	return func(base, head string) ([]quality.Control, []quality.Control) {
		o := gate.Range{Repo: repo, Base: base, Head: head}
		return []quality.Control{complexityControl(ctx, o), testCodeControl(o)}, []quality.Control{bodiesControl(ctx, o)}
	}
}

func qualityDeps(ctx context.Context, stdout, stderr io.Writer, getenv func(string) string) quality.Deps {
	files := fsys.New()
	return quality.Deps{
		Context: ctx, Git: git.NewRunner(), Mise: miseEnv{}, Files: files, Out: stdout, Getenv: getenv, Setenv: os.Setenv,
		Rules: func(dir, base, head string) ([]rules.Change, error) {
			return apprules.New(git.NewRunner()).Changes(dir, base, head)
		},
		Criteria: func(dir, head string) ([]string, int, error) {
			violations, planned, err := committedCriteria(dir, head)
			lines := make([]string, 0, len(violations))
			for _, v := range violations {
				lines = append(lines, fmt.Sprint(v))
			}
			return lines, planned, err
		},
		Tests: func(o gate.TestsOptions) ([]evidence.Finding, error) {
			return gate.New(git.NewRunner(), files, mise.NewRunner(), stdout).JudgeTests(o)
		},
		Exceptions: func(dir, head string) (evidence.Exceptions, error) {
			return gate.New(git.NewRunner(), files, mise.NewRunner(), stdout).TestExceptions(dir, head)
		},
		Summarize: func(o check.SummaryOptions) { check.NewSummarizer(files, stdout, stderr, getenv).Summarize(o) },
	}
}

// testCodeControl is the gate on production code kept in test folders, as a control of `qg run`.
func testCodeControl(o gate.Range) quality.Control {
	return quality.Control{Name: "test code", Run: func() quality.Verdict {
		lines, err := gate.New(git.NewRunner(), fsys.New(), mise.NewRunner(), io.Discard).TestCode(o.Repo, o.Head)
		switch {
		case err != nil:
			return quality.Verdict{Broken: true, Lines: []string{"ERROR: test code: " + rules.Escape(err.Error())}}
		case len(lines) > 0:
			return quality.Verdict{State: quality.Fail, Lines: lines}
		}
		return quality.Verdict{State: quality.Pass}
	}}
}

// committedCriteria judges the registry of a commit: the files of the commit, never those of the disk.
func committedCriteria(dir, head string) ([]domaincriteria.Violation, int, error) {
	tree, err := revision.Open(git.NewRunner(), dir, head)
	if err != nil {
		return nil, 0, err
	}
	files := commitFiles{tree: tree, dir: dir}
	return appcriteria.Service{Tracked: files, Files: files, IsFile: files.IsFile}.Run(dir, "")
}

// commitFiles are the files of a commit, under the names they would have in dir.
type commitFiles struct {
	tree *revision.Tree
	dir  string
}

func (f commitFiles) TrackedFiles(string) ([]string, error) { return f.tree.Paths(), nil }

// name is the path in the commit of a path under dir.
func (f commitFiles) name(path string) string {
	rel, err := filepath.Rel(f.dir, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(rel)
}

func (f commitFiles) IsFile(path string) bool { return f.tree.IsFile(f.name(path)) }

func (f commitFiles) ReadRaw(path string, limit int64) (string, error) {
	text, err := f.tree.Read(f.name(path))
	return text[:min(int64(len(text)), limit)], err
}
