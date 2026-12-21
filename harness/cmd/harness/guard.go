package main

import (
	"flag"
	"fmt"
	"io"

	"github.com/Wihrt/mise/harness/internal/adapters/opencode"
	"github.com/Wihrt/mise/harness/internal/app"
	"github.com/Wihrt/mise/harness/internal/domain"
)

// guardNames are the guards `harness guard` runs on every call, in this order.
var guardNames = []string{"require-worktree", "config-guard", "never-merge", "cluster-guard", "shell-guard", "git-bypass-guard", "tooling-guard"}

// runGuard judges one OpenCode tool call with the harness guards.
func runGuard(args []string, stdin io.Reader, stdout, stderr io.Writer, getenv func(string) string) int {
	flags := flag.NewFlagSet("guard", flag.ContinueOnError)
	flags.SetOutput(stderr)
	agent := flags.String("agent", "", "agent whose tool call is judged (opencode)")
	if err := flags.Parse(args); err != nil || *agent != "opencode" || flags.NArg() > 0 {
		_, _ = fmt.Fprintln(stderr, usage)
		return 2
	}
	policies := make([]app.Policy, len(guardNames))
	for i, name := range guardNames {
		policies[i] = policy(name, "", getenv)
	}
	decision := domain.Denied("harness guard: unreadable tool call")
	if reqs, err := opencode.Read(stdin); err == nil {
		decision = app.NewGuard(policies...).Evaluate(reqs)
	}
	if err := opencode.Write(stdout, decision); err != nil {
		_, _ = fmt.Fprintf(stderr, "harness: %v\n", err)
		return 1
	}
	return 0
}
