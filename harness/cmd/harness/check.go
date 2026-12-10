package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/Wihrt/mise/harness/internal/adapters/fsys"
	"github.com/Wihrt/mise/harness/internal/adapters/git"
	"github.com/Wihrt/mise/harness/internal/adapters/mise"
	"github.com/Wihrt/mise/harness/internal/app/check"
)

var checkUsage = strings.Join([]string{
	"usage:",
	"  harness check run [--repo DIR] [-- ARGS...]       run `mise run check ARGS` and write .tdd/check-proof.json",
	"  harness check verify [--repo DIR] [--mutation-base REF]   say whether the proof holds for the current HEAD",
	"  harness check summary --report FILE --level LEVEL [--junit FILE]   print the result of each suite of a pass, from mise's --report-file",
	"Last output line is PASS or FAIL for verify, PROOF <sha> exit=<n> for run. Exit 0 PASS, 1 FAIL, 2 usage or unreadable proof or report.",
}, "\n")

// parseCheck reads the command line of `harness check`: the mode, the repository, the mutation base and the
// arguments for mise.
func parseCheck(args []string) (mode, repo, base string, rest []string, err error) {
	if i := slices.Index(args, "--"); i >= 0 {
		args, rest = args[:i], args[i+1:]
	}
	if len(args) == 0 || (args[0] != "run" && args[0] != "verify") {
		return "", "", "", nil, errors.New("a mode is required: run or verify")
	}
	fs := flag.NewFlagSet("harness check "+args[0], flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&repo, "repo", ".", "repository")
	if args[0] == "verify" {
		fs.StringVar(&base, "mutation-base", "", "mutation base the proof must have been made with")
	}
	if err = fs.Parse(args[1:]); err != nil {
		return "", "", "", nil, err
	}
	if fs.NArg() > 0 {
		return "", "", "", nil, fmt.Errorf("unrecognized arguments: %s", strings.Join(fs.Args(), " "))
	}
	return args[0], repo, base, rest, nil
}

// parseSummary reads the command line of `harness check summary`: the report and the level are both required.
func parseSummary(args []string) (report, level, junit string, err error) {
	fs := flag.NewFlagSet("harness check summary", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&report, "report", "", "report file written by mise run --report-file")
	fs.StringVar(&level, "level", "", "level of the pass")
	fs.StringVar(&junit, "junit", "", "write a JUnit report here (default: CHECK_JUNIT, or under GitLab CI .tdd/check-junit.xml)")
	if err = fs.Parse(args); err != nil {
		return "", "", "", err
	}
	if fs.NArg() > 0 {
		return "", "", "", fmt.Errorf("unrecognized arguments: %s", strings.Join(fs.Args(), " "))
	}
	if report == "" || level == "" {
		return "", "", "", errors.New("--report and --level are required")
	}
	return report, level, junit, nil
}

func runCheck(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	if len(args) > 0 && args[0] == "summary" {
		report, level, junit, err := parseSummary(args[1:])
		if errors.Is(err, flag.ErrHelp) {
			_, _ = fmt.Fprintln(stdout, checkUsage)
			return 0
		}
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "harness check summary: %v\n", err)
			return 2
		}
		return check.NewSummarizer(fsys.New(), stdout, stderr, getenv).Summarize(check.SummaryOptions{Report: report, Level: level, JUnit: junit})
	}
	mode, repo, base, rest, err := parseCheck(args)
	if errors.Is(err, flag.ErrHelp) {
		_, _ = fmt.Fprintln(stdout, checkUsage)
		return 0
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "%s\nharness check: %v\n", checkUsage, err)
		return 2
	}
	if mode == "verify" {
		return check.NewVerifier(git.NewRunner(), fsys.New(), stdout).Verify(repo, base)
	}
	return check.NewRunner(git.NewRunner(), mise.NewRunner(), fsys.New(), stdout, getenv, time.Now).Run(check.Options{Repo: repo, Args: rest})
}
