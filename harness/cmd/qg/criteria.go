package main

import (
	"flag"
	"fmt"
	"io"

	"github.com/Wihrt/mise/harness/internal/adapters/fsys"
	"github.com/Wihrt/mise/harness/internal/adapters/git"
	appcriteria "github.com/Wihrt/mise/harness/internal/app/criteria"
)

// runCriteria implements `qg criteria`: the violations, then PASS exit 0 or FAIL exit 1; ERROR exit 2.
func runCriteria(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("criteria", flag.ContinueOnError)
	flags.SetOutput(stderr)
	repo := flags.String("repo", ".", "repository to read")
	base := flags.String("base", "", "base revision: report only what the diff since it touches")
	if err := flags.Parse(args); err != nil {
		return parseFailed(err)
	}
	repoGit := git.NewRepo()
	files := fsys.New()
	service := appcriteria.Service{
		Tracked: repoGit,
		Files:   files,
		Changes: resolvedChanges{repoGit},
		IsFile:  files.IsFile,
	}
	violations, planned, err := service.Run(*repo, *base)
	if err != nil {
		_, _ = fmt.Fprintf(stdout, "ERROR %v\n", err)
		return 2
	}
	for _, v := range violations {
		_, _ = fmt.Fprintln(stdout, v)
	}
	if planned > 0 {
		_, _ = fmt.Fprintf(stdout, "PLANNED %d\n", planned)
	}
	if len(violations) == 0 {
		_, _ = fmt.Fprintln(stdout, "PASS")
		return 0
	}
	_, _ = fmt.Fprintln(stdout, "FAIL")
	return 1
}
