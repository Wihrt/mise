package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Wihrt/mise/harness/internal/adapters/git"
	appcriteria "github.com/Wihrt/mise/harness/internal/app/criteria"
)

// runCriteria implements `harness criteria`: the violations, then PASS exit 0 or FAIL exit 1; ERROR exit 2.
func runCriteria(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("criteria", flag.ContinueOnError)
	flags.SetOutput(stderr)
	repo := flags.String("repo", ".", "repository to read")
	base := flags.String("base", "", "base revision: report only what the diff since it touches")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	repoGit := git.NewRepo()
	service := appcriteria.Service{
		Tracked: repoGit,
		Files:   boundedReader{},
		Changes: repoGit,
		IsFile: func(p string) bool {
			info, err := os.Stat(p)
			return err == nil && info.Mode().IsRegular()
		},
	}
	violations, err := service.Run(*repo, *base)
	if err != nil {
		_, _ = fmt.Fprintf(stdout, "ERROR %v\n", err)
		return 2
	}
	for _, v := range violations {
		_, _ = fmt.Fprintln(stdout, v)
	}
	if len(violations) == 0 {
		_, _ = fmt.Fprintln(stdout, "PASS")
		return 0
	}
	_, _ = fmt.Fprintln(stdout, "FAIL")
	return 1
}

// boundedReader reads a file as it is, at most one byte over the size the service reads.
type boundedReader struct{}

func (boundedReader) Read(path string) (text string, err error) {
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	data, err := io.ReadAll(io.LimitReader(f, appcriteria.MaxFileSize+1))
	return string(data), err
}
