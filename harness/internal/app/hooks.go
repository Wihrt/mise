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
	pending := "" // the option that waits for its value
	for _, arg := range inv.Args() {
		if pending != "" {
			if pending == "-C" {
				dir = joinDir(dir, arg)
			}
			pending = ""
			continue
		}
		if !strings.HasPrefix(arg, "-") {
			break // the subcommand
		}
		if slices.Contains(gitFlags, arg) {
			pending = arg
		}
	}
	return dir
}

// joinDir is the directory a -C leads to from dir.
func joinDir(dir, c string) string {
	if strings.HasPrefix(c, "/") {
		return c
	}
	return dir + "/" + c
}
