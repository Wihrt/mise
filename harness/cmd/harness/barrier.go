package main

import (
	"flag"
	"fmt"
	"io"

	"github.com/Wihrt/mise/harness/internal/adapters/git"
	"github.com/Wihrt/mise/harness/internal/adapters/policyfile"
	"github.com/Wihrt/mise/harness/internal/adapters/srt"
	"github.com/Wihrt/mise/harness/internal/app/barrier"
	"github.com/Wihrt/mise/harness/internal/domain"
)

// runBarrier runs `harness barrier policy --agent opencode [--policy <path>]`: the srt settings on stdout.
// Outside a git repository it fails with code 2 and writes nothing to stdout.
func runBarrier(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	var sub string
	var rest []string
	if len(args) > 0 {
		sub, rest = args[0], args[1:]
	}
	if sub != "policy" {
		_, _ = fmt.Fprintln(stderr, usage)
		return 2
	}
	home := getenv("HOME")
	flags := flag.NewFlagSet("barrier policy", flag.ContinueOnError)
	flags.SetOutput(stderr)
	agent := flags.String("agent", "", "agent the settings are for (opencode)")
	path := flags.String("policy", home+"/.config/harness/barrier.toml", "declared policy")
	if err := flags.Parse(rest); err != nil || *agent != "opencode" {
		_, _ = fmt.Fprintln(stderr, usage)
		return 2
	}
	repo := git.NewRepo()
	if err := barrier.NewPolicy(policyReader{}, repo, srt.Encode, home).Run(".", *path, stdout); err != nil {
		_, _ = fmt.Fprintf(stderr, "harness: %v\n", err)
		return 2
	}
	return 0
}

// policyReader adapts policyfile.Read to the barrier use case.
type policyReader struct{}

func (policyReader) Read(path string) (domain.Policy, error) { return policyfile.Read(path) }
