package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/Wihrt/mise/harness/internal/adapters/git"
	appplan "github.com/Wihrt/mise/harness/internal/app/plan"
)

// osReader reads files from the disk.
type osReader struct{}

func (osReader) ReadFile(path string) ([]byte, error) { return os.ReadFile(path) } //nolint:gosec // G304: the plan is named by the caller

// runPlan implements `qg plan next`: NEXT <slug> exit 0, DONE exit 1, ERROR <message> exit 2.
func runPlan(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "next" {
		return runPlanNext(args[1:], stdout, stderr)
	}
	_, _ = fmt.Fprintln(stderr, usage)
	return 2
}

func runPlanNext(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("plan next", flag.ContinueOnError)
	flags.SetOutput(stderr)
	repo := flags.String("repo", ".", "repository to read")
	planPath := flags.String("plan", "", "plan file")
	base := flags.String("base", "", "base revision")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *planPath == "" || *base == "" {
		_, _ = fmt.Fprintln(stdout, "ERROR --plan and --base are required")
		return 2
	}
	task, ok, err := appplan.New(osReader{}, git.NewRepo()).Next(*repo, *planPath, *base)
	if err != nil {
		_, _ = fmt.Fprintf(stdout, "ERROR %v\n", err)
		return 2
	}
	if !ok {
		_, _ = fmt.Fprintln(stdout, "DONE")
		return 1
	}
	_, _ = fmt.Fprintf(stdout, "NEXT %s\n", task.Slug)
	return 0
}
