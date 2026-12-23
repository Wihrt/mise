package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/Wihrt/mise/harness/internal/adapters/fsys"
	"github.com/Wihrt/mise/harness/internal/adapters/git"
	"github.com/Wihrt/mise/harness/internal/adapters/mise"
	"github.com/Wihrt/mise/harness/internal/app/check"
	"github.com/Wihrt/mise/harness/internal/app/gate"
	"github.com/Wihrt/mise/harness/internal/app/local"
)

var gateUsage = strings.Join([]string{
	"usage:",
	"  qg gate bodies --base REV [--repo DIR]",
	"  qg gate complexity --base REV [--repo DIR]",
	"  qg gate mutation --report REPORT [--base REV] [--repo DIR]",
	"  qg gate tests --report FILE --level normal|full [--reports DIR] [--base REV] [--repo DIR]",
	"  qg gate verdict --pass TEXT",
	"  qg gate coverage --task T --coverage REPORT [--coverage REPORT ...] [--repo DIR] [--baseline] [--timeout SECONDS] [--reuse-check]",
	"Last output line is PASS or FAIL. Exit 0 PASS, 1 FAIL, 2 usage or environment error.",
}, "\n")

// list is a repeatable flag.
type list struct{ values *[]string }

func (l list) String() string { return "" }

func (l list) Set(v string) error {
	*l.values = append(*l.values, v)
	return nil
}

// parseGate reads the command line of `qg gate`.
func parseGate(args []string) (gate.Options, error) {
	if len(args) == 0 {
		return gate.Options{}, errors.New("a mode is required: bodies, complexity, coverage, mutation or tests")
	}
	var o gate.Options
	if args[0] != "coverage" {
		return o, fmt.Errorf("unknown mode %q", args[0])
	}
	fs := flag.NewFlagSet("qg gate coverage", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.Task, "task", "", "mise task")
	fs.StringVar(&o.Repo, "repo", ".", "repository")
	fs.IntVar(&o.Timeout, "timeout", 540, "seconds per mise run (below the 600 s Bash tool cap)")
	fs.Var(list{&o.Coverage}, "coverage", "REPORT (repeatable)")
	fs.BoolVar(&o.ReuseCheck, "reuse-check", false, "read the reports of the proven check run instead of running the task")
	fs.BoolVar(&o.Baseline, "baseline", false, "write the findings to COVERAGE.md as initial debt")
	if err := fs.Parse(args[1:]); err != nil {
		return o, err
	}
	if fs.NArg() > 0 {
		return o, fmt.Errorf("unrecognized arguments: %s", strings.Join(fs.Args(), " "))
	}
	given := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
	for _, name := range []string{"task", "coverage"} {
		if !given[name] {
			return o, fmt.Errorf("--%s is required", name)
		}
	}
	return o, nil
}

// parseTests reads the command line of `qg gate tests`.
func parseTests(args []string) (gate.TestsOptions, error) {
	var o gate.TestsOptions
	fs := flag.NewFlagSet("qg gate tests", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.Report, "report", "", "mise report file of the pass")
	fs.StringVar(&o.Level, "level", "", "level of the pass: normal or full")
	fs.StringVar(&o.Reports, "reports", "", "folder of the JUnit files of the pass")
	fs.StringVar(&o.Base, "base", "", "git revision the merge request starts from")
	fs.StringVar(&o.Repo, "repo", ".", "repository")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if fs.NArg() > 0 {
		return o, fmt.Errorf("unrecognized arguments: %s", strings.Join(fs.Args(), " "))
	}
	if o.Report == "" {
		return o, errors.New("--report is required")
	}
	if o.Level != "normal" && o.Level != "full" {
		return o, errors.New("--level is required: normal or full")
	}
	return o, nil
}

// parseMutation reads the command line of `qg gate mutation`.
func parseMutation(args []string) (gate.MutationOptions, error) {
	var o gate.MutationOptions
	fs := flag.NewFlagSet("qg gate mutation", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.Report, "report", "", "gremlins JSON report")
	fs.StringVar(&o.Base, "base", "", "git revision the changed lines are taken from")
	fs.StringVar(&o.Repo, "repo", ".", "repository")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if fs.NArg() > 0 {
		return o, fmt.Errorf("unrecognized arguments: %s", strings.Join(fs.Args(), " "))
	}
	if o.Report == "" {
		return o, errors.New("--report is required")
	}
	return o, nil
}

// judgeMutation runs the mutation gate, then records its verdict.
func judgeMutation(o gate.MutationOptions, stdout, stderr io.Writer, getenv func(string) string) int {
	var code int
	if err := resolve(o.Repo, &o.Base); err != nil {
		code = cannotConclude(stdout, err)
	} else {
		code = gate.New(git.NewRunner(), fsys.New(), mise.NewRunner(), stdout).Mutation(o)
	}
	verdict := verdictFail
	if code == 0 {
		verdict = verdictPass
	}
	if err := writeVerdict(verdict, getenv); err != nil {
		_, _ = fmt.Fprintf(stderr, "qg gate mutation: cannot write the verdict: %v\n", err)
		return 2
	}
	return code
}

func runGate(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	if len(args) > 0 && args[0] == "verdict" {
		return runVerdict(args[1:], stdout, stderr, getenv)
	}
	if len(args) > 0 && asksHelp(args[0]) {
		return help(stdout, gateUsage)
	}
	run, err := gateCommand(args, stdout, stderr, getenv)
	if errors.Is(err, flag.ErrHelp) {
		return help(stdout, gateUsage)
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "%s\nqg gate: %v\n", gateUsage, err)
		return 2
	}
	return run()
}

// gateCommand reads the command line of a gate and gives what runs it.
func gateCommand(args []string, stdout, stderr io.Writer, getenv func(string) string) (run func() int, err error) {
	mode, rest := "", []string(nil)
	if len(args) > 0 {
		mode, rest = args[0], args[1:]
	}
	switch mode {
	case "tests":
		run, err = testsGate(rest, stdout, getenv)
	case "bodies":
		var o gate.BodiesOptions
		o, err = parseBodies(rest)
		run = func() int { return runJudgement(judgeBodies, o, stdout) }
	case "complexity":
		var o gate.Range
		o, err = parseRange("qg gate complexity", rest)
		run = func() int { return runJudgement(judgeComplexity, o, stdout) }
	case "mutation":
		var o gate.MutationOptions
		o, err = parseMutation(rest)
		run = func() int { return judgeMutation(o, stdout, stderr, getenv) }
	default:
		var o gate.Options
		o, err = parseGate(args)
		run = func() int {
			return gate.New(git.NewRunner(), fsys.New(), mise.NewRunner(), stdout).WithVerifier(proofVerifier{}).Run(o)
		}
	}
	return run, err
}

// testsGate reads the command line of `qg gate tests` and gives what runs it.
func testsGate(args []string, stdout io.Writer, getenv func(string) string) (func() int, error) {
	o, err := parseTests(args)
	o.CheckTasks = strings.Fields(getenv("CHECK_TASKS"))
	o.Summary = getenv("GITHUB_STEP_SUMMARY")
	return func() int {
		if err := resolve(o.Repo, &o.Base); err != nil {
			return cannotConclude(stdout, err)
		}
		return gate.New(git.NewRunner(), fsys.New(), mise.NewRunner(), stdout).Tests(o)
	}, err
}

var localUsage = strings.Join([]string{
	"usage:",
	"  qg local forge --repo DIR   print the forge CLI (gh, glab) for the host of DIR's origin",
	"  qg local cas-reels ID       print the lines of cas-reels.md that name ID",
	"  qg local stack --repo DIR   print the stack of each service of DIR (one line per folder of a monorepo)",
	"  qg local tooling --repo DIR audit the tooling DIR's stack.toml requires (one line per requirement, then PASS or FAIL)",
	"  qg local dirty --repo DIR   print the modified paths of DIR's working tree (decoy devices left out), exit 1 when there are some",
	"  qg local tools --repo DIR   print the tools detected in DIR (and its config_roots), one per line",
	"  qg local catalog --repo DIR check the catalogue against the skills of DIR (then PASS or FAIL)",
	"The local directory is $CLAUDE_LOCAL_DIR, default ~/.claude/local.",
}, "\n")

func runLocal(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	l := local.New(localDir(getenv), git.NewRunner(), fsys.New(), stdout)
	command, rest := "", []string(nil)
	if len(args) > 0 {
		command, rest = args[0], args[1:]
	}
	if repo, ok := strings.CutPrefix(strings.Join(rest, "="), "--repo="); ok && (command == "forge" || command == "stack" || command == "tools" || command == "catalog" || command == "dirty") && len(rest) <= 2 && repo != "" {
		call := map[string]func(string) (int, error){"forge": l.Forge, "stack": l.Stack, "tools": l.Tools, "catalog": l.Catalog, "dirty": local.NewDirty(git.NewRunner(), fsys.New(), stdout).Run}[command]
		code, err := call(repo)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "qg local: %v\n", err)
		}
		return code
	}
	if repo, ok := strings.CutPrefix(strings.Join(rest, "="), "--repo="); ok && command == "tooling" && len(rest) <= 2 && repo != "" {
		return newAudit(stdout).Run(repo)
	}
	if command == "cas-reels" && len(rest) == 1 {
		return l.CasReels(rest[0])
	}
	_, _ = fmt.Fprintln(stderr, localUsage)
	return 2
}

// localDir is the directory of the machine-local files of the harness.
func localDir(getenv func(string) string) string {
	if dir := getenv("CLAUDE_LOCAL_DIR"); dir != "" {
		return dir
	}
	return getenv("HOME") + "/.claude/local"
}

// proofVerifier adapts the check verifier to the gate: its reasons, joined.
type proofVerifier struct{}

func (proofVerifier) Verify(repo string) (bool, string) {
	r := check.NewVerifier(git.NewRunner(), fsys.New(), fsys.New(), io.Discard).Judge(repo, "")
	return r.OK(), strings.Join(r.Reasons, "; ")
}
