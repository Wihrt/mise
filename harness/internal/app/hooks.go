// Package app holds the hook policies: one use case per hook.
package app

import (
	"slices"
	"strings"

	"github.com/Wihrt/mise/harness/internal/domain"
)

// Policy decides on one tool call.
type Policy interface {
	Evaluate(req domain.Request) domain.Decision
}

// CommandParser splits a shell line into the simple commands it runs.
type CommandParser interface {
	Parse(command string) []domain.Invocation
}

// gitFlags are the git options that take the next word as their value.
var gitFlags = []string{"-c", "-C"}

// gitSub reports whether an unwrapped invocation is git running one of subs.
func gitSub(inv domain.Invocation, subs ...string) bool {
	if inv.Name() != "git" {
		return false
	}
	ops := inv.Operands(gitFlags...)
	return len(ops) > 0 && slices.Contains(subs, ops[0])
}

// gitCalls returns, unwrapped, the git invocations of a Bash request whose
// subcommand is one of subs.
func gitCalls(parser CommandParser, req domain.Request, subs ...string) []domain.Invocation {
	if req.Tool != "Bash" {
		return nil
	}
	var calls []domain.Invocation
	for _, inv := range parser.Parse(req.Command) {
		if inv = inv.Unwrap(); gitSub(inv, subs...) {
			calls = append(calls, inv)
		}
	}
	return calls
}

// gitDir is the directory a git invocation works in: the -C options written
// before its subcommand (each relative to the previous), else the call's cwd.
// A -C after the subcommand belongs to the subcommand (`git commit -C HEAD`).
func gitDir(inv domain.Invocation, cwd string) string {
	dir := cwd
	args := inv.Args()
	for n := 0; n < len(args) && strings.HasPrefix(args[n], "-"); n++ {
		if !slices.Contains(gitFlags, args[n]) || n+1 == len(args) {
			continue
		}
		n++
		if args[n-1] != "-C" {
			continue
		}
		if strings.HasPrefix(args[n], "/") {
			dir = args[n]
		} else {
			dir += "/" + args[n]
		}
	}
	return dir
}
