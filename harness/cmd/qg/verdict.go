package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/Wihrt/mise/harness/internal/adapters/fsys"
)

// verdictFail is the content of the verdict of a mutation suite that refuses.
const verdictFail, verdictPass = "FAIL\n", "PASS\n"

// writeVerdict records what a suite concluded where `qg run` reads it: $CHECK_REPORT_DIR/<task>.verdict, the task of
// mise with ':' written '-'. Outside a task of a pass there is nothing to write. A FAIL is never replaced.
func writeVerdict(verdict string, getenv func(string) string) error {
	dir, task := getenv("CHECK_REPORT_DIR"), getenv("MISE_TASK_NAME")
	if dir == "" || task == "" {
		return nil
	}
	files := fsys.New()
	path := filepath.Join(dir, strings.ReplaceAll(task, ":", "-")+".verdict")
	if previous, err := files.Read(path); err == nil && previous == verdictFail {
		return nil
	}
	return files.Put(path, verdict)
}

// parseVerdict reads the command line of `qg gate verdict`.
func parseVerdict(args []string) (string, error) {
	fs := flag.NewFlagSet("qg gate verdict", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	text := fs.String("pass", "", "why the suite passes")
	if err := fs.Parse(args); err != nil {
		return "", err
	}
	if fs.NArg() > 0 {
		return "", fmt.Errorf("unrecognized arguments: %s", strings.Join(fs.Args(), " "))
	}
	if *text == "" {
		return "", errors.New("--pass <why> is required")
	}
	return *text, nil
}

// runVerdict runs `qg gate verdict --pass <why>`: the verdict of a suite that has no report to judge.
func runVerdict(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	text, err := parseVerdict(args)
	if errors.Is(err, flag.ErrHelp) {
		return help(stdout, gateUsage)
	}
	if err == nil {
		err = writeVerdict(verdictPass, getenv)
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "qg gate verdict: %v\n", err)
		return 2
	}
	_, _ = fmt.Fprintf(stdout, "%s\nPASS\n", text)
	return 0
}
