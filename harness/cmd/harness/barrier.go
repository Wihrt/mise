package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/Wihrt/mise/harness/internal/adapters/git"
	"github.com/Wihrt/mise/harness/internal/adapters/policyfile"
	"github.com/Wihrt/mise/harness/internal/adapters/srt"
	"github.com/Wihrt/mise/harness/internal/app/barrier"
	"github.com/Wihrt/mise/harness/internal/domain"
)

// runBarrier runs `harness barrier policy --agent opencode [--policy <path>]`: the srt settings on stdout.
// Outside a git repository it fails with code 2 and writes nothing to stdout.
func runBarrier(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	if len(args) < 1 || args[0] != "policy" {
		_, _ = fmt.Fprintln(stderr, usage)
		return 2
	}
	home := getenv("HOME")
	flags := flag.NewFlagSet("barrier policy", flag.ContinueOnError)
	flags.SetOutput(stderr)
	agent := flags.String("agent", "", "agent the settings are for (opencode)")
	path := flags.String("policy", home+"/.config/harness/barrier.toml", "declared policy")
	if err := flags.Parse(args[1:]); err != nil || *agent != "opencode" {
		_, _ = fmt.Fprintln(stderr, usage)
		return 2
	}
	dir, err := os.Getwd()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "harness: %v\n", err)
		return 1
	}
	repo := git.NewRepo()
	if err := barrier.NewPolicy(policyReader{}, repo, srt.Encode, home).Run(dir, *path, stdout); err != nil {
		_, _ = fmt.Fprintf(stderr, "harness: %v\n", err)
		return 2
	}
	return 0
}

// policyReader adapts policyfile.Read to the barrier use case.
type policyReader struct{}

func (policyReader) Read(path string) (domain.Policy, error) { return policyfile.Read(path) }
