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
	"github.com/Wihrt/mise/harness/internal/domain/catalog"
)

// runDiagram implements `qg diagram`: IDENTICAL exit 0, DIFF exit 1, ERROR exit 2. Without
// --spec it prints the actual diagram of the files changed since --base.
func runDiagram(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("diagram", flag.ContinueOnError)
	flags.SetOutput(stderr)
	repo := flags.String("repo", ".", "repository to read")
	specPath := flags.String("spec", "", "spec holding the \"## Diagramme\" section")
	base := flags.String("base", "", "base revision")
	if err := flags.Parse(args); err != nil {
		return parseFailed(err)
	}
	fail := func(err error) int {
		_, _ = fmt.Fprintf(stdout, "ERROR %v\n", err)
		return 2
	}
	files := fsys.New()
	service := appdiagram.Service{
		Extractors: stackExtractors(),
		Changes:    resolvedChanges{git.NewRepo()},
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

// extractorsByTool holds the diagram extractor of each tool of the catalogue
// whose Diagram flag is set.
var extractorsByTool = map[string]appdiagram.Extractor{"go": goextract.New(), "python": pyextract.New()}

// stackExtractors keys the extractors by the stack skill of their tool, the
// name a detected folder carries.
func stackExtractors() map[string]appdiagram.Extractor {
	out := map[string]appdiagram.Extractor{}
	for _, t := range catalog.All() {
		if t.Diagram {
			out[t.Skill] = extractorsByTool[t.ID]
		}
	}
	return out
}
