// Package app holds the hook policies: one use case per hook.
package app

import (
	"path"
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

// commit is a `git commit` of the call and the directory it works in.
type commit struct {
	inv domain.Invocation
	dir string
}

// commitsOf are the `git commit` of a Bash call, in order, each with the
// directory it works in: the -C written before commit, from the directory the
// `cd` that precede it lead to. A `cd` to what a shell computes (a variable, a
// substitution) is not followed: the call's directory is judged.
func commitsOf(parser CommandParser, req domain.Request) []commit {
	if req.Tool != "Bash" {
		return nil
	}
	dirs := map[string]string{"": req.Cwd} // the directory after the last cd of each scope
	var found []commit
	for _, inv := range parser.Parse(req.Command) {
		inv = inv.Unwrap()
		dir := currentDir(dirs, inv.Scope)
		if inv.Name() == "cd" || inv.Name() == "pushd" {
			dirs[inv.Scope] = cdTarget(dir, req.Cwd, inv.Operands())
		}
		if gitSub(inv, "commit") {
			found = append(found, commit{inv: inv, dir: gitDir(inv, dir)})
		}
	}
	return found
}

// currentDir is the directory of the innermost scope enclosing scope that has changed it:
// a `cd` in a subshell is over when the subshell ends.
func currentDir(dirs map[string]string, scope string) string {
	for {
		if dir, ok := dirs[scope]; ok {
			return dir
		}
		cut := strings.LastIndex(scope, ".")
		if cut == -1 {
			return dirs[""]
		}
		scope = scope[:cut]
	}
}

// cdTarget is the directory after `cd operands` from dir; a target a shell has
// to compute, or no target, leaves the call's directory.
func cdTarget(dir, callDir string, operands []string) string {
	if len(operands) != 1 || strings.ContainsAny(operands[0], "$`~*?") {
		return callDir
	}
	if strings.HasPrefix(operands[0], "/") {
		return path.Clean(operands[0])
	}
	return path.Join(dir, operands[0])
}
