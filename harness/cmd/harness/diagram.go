package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Wihrt/mise/harness/internal/adapters/fsys"
	"github.com/Wihrt/mise/harness/internal/adapters/git"
	"github.com/Wihrt/mise/harness/internal/adapters/goextract"
	"github.com/Wihrt/mise/harness/internal/adapters/pyextract"
	appdiagram "github.com/Wihrt/mise/harness/internal/app/diagram"
)

// runDiagram implements `harness diagram`: IDENTICAL exit 0, DIFF exit 1, ERROR exit 2. Without
// --spec it prints the actual diagram of the files changed since --base.
func runDiagram(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("diagram", flag.ContinueOnError)
	flags.SetOutput(stderr)
	repo := flags.String("repo", ".", "repository to read")
	specPath := flags.String("spec", "", "spec holding the \"## Diagramme\" section")
	base := flags.String("base", "", "base revision")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	fail := func(err error) int {
		_, _ = fmt.Fprintf(stdout, "ERROR %v\n", err)
		return 2
	}
	files := fsys.New()
	service := appdiagram.Service{
		Extractors: map[string]appdiagram.Extractor{"stack-go-app": goextract.New(), "stack-py-app": pyextract.New()},
		Changes:    git.NewRepo(),
		Has:        func(rel string) bool { return files.Exists(filepath.Join(*repo, rel)) },
	}
	if *base == "" {
		return fail(errors.New("--base is required"))
	}
	if *specPath == "" {
		actual, err := service.Actual(*repo, *base)
		if err != nil {
			return fail(err)
		}
		_, _ = fmt.Fprint(stdout, actual)
		return 0
	}
	spec, err := os.ReadFile(*specPath)
	if err != nil {
		return fail(err)
	}
	actual, gaps, err := service.Run(*repo, string(spec), *base)
	if err != nil {
		return fail(err)
	}
	_, _ = fmt.Fprint(stdout, actual)
	if len(gaps) == 0 {
		_, _ = fmt.Fprintln(stdout, "IDENTICAL")
		return 0
	}
	_, _ = fmt.Fprintln(stdout, "DIFF")
	for _, g := range gaps {
		_, _ = fmt.Fprintln(stdout, g)
	}
	return 1
}
