package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/Wihrt/mise/harness/internal/adapters/fsys"
	"github.com/Wihrt/mise/harness/internal/app/check"
)

var checkUsage = strings.Join([]string{
	"usage:",
	"  qg check summary --report FILE --level LEVEL [--junit FILE] [--reports DIR] [--log FILE [--tail N]]   print the result of each suite of a pass (mise's --report-file), its failed tests (JUnit files in DIR) or the end of its output (LOG)",
	"Exit 0 PASS, 2 usage or unreadable report.",
}, "\n")

// parseSummary reads the command line of `qg check summary`: the report and the level are both required.
func parseSummary(args []string) (o check.SummaryOptions, err error) {
	fs := flag.NewFlagSet("qg check summary", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.Report, "report", "", "report file written by mise run --report-file")
	fs.StringVar(&o.Level, "level", "", "level of the pass")
	fs.StringVar(&o.JUnit, "junit", "", "write a JUnit report here (default: CHECK_JUNIT, or under GitLab CI check.xml in --reports)")
	fs.StringVar(&o.ReportsDir, "reports", "", "folder of the JUnit files the suites wrote (CHECK_REPORT_DIR)")
	fs.StringVar(&o.Log, "log", "", "output of the pass: the end of each failed suite's own output is quoted")
	fs.IntVar(&o.Tail, "tail", 0, "lines quoted from a failed suite's output (default 30)")
	if err = fs.Parse(args); err != nil {
		return check.SummaryOptions{}, err
	}
	if fs.NArg() > 0 {
		return check.SummaryOptions{}, fmt.Errorf("unrecognized arguments: %s", strings.Join(fs.Args(), " "))
	}
	if o.Report == "" || o.Level == "" || o.Tail < 0 {
		return check.SummaryOptions{}, errors.New("--report and --level are required, --tail is not negative")
	}
	return o, nil
}

// runCheck runs `qg check summary`, the only check command qg carries.
func runCheck(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	mode, rest := "", []string(nil)
	if len(args) > 0 {
		mode, rest = args[0], args[1:]
	}
	if asksHelp(mode) {
		return help(stdout, checkUsage)
	}
	if mode != "summary" {
		_, _ = fmt.Fprintln(stderr, checkUsage)
		return 2
	}
	opts, err := parseSummary(rest)
	if errors.Is(err, flag.ErrHelp) {
		_, _ = fmt.Fprintln(stdout, checkUsage)
		return 0
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "qg check summary: %v\n", err)
		return 2
	}
	return check.NewSummarizer(fsys.New(), stdout, stderr, getenv).Summarize(opts)
}
