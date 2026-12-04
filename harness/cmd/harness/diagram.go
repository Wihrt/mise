package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/Wihrt/mise/harness/internal/domain/diagram"
)

// runDiagram implements `harness diagram`: IDENTICAL exit 0, DIFF exit 1, ERROR exit 2.
func runDiagram(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("diagram", flag.ContinueOnError)
	flags.SetOutput(stderr)
	_ = flags.String("repo", ".", "repository to read")
	specPath := flags.String("spec", "", "spec holding the \"## Diagramme\" section")
	_ = flags.String("base", "", "base revision")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	spec, err := os.ReadFile(*specPath)
	if err != nil {
		_, _ = fmt.Fprintf(stdout, "ERROR %v\n", err)
		return 2
	}
	if _, err := diagram.ParseSpec(string(spec)); err != nil {
		_, _ = fmt.Fprintf(stdout, "ERROR %v\n", err)
		return 2
	}
	_, _ = fmt.Fprintln(stdout, "ERROR not implemented")
	return 2
}
