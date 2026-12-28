package domain

import (
	"regexp"
	"slices"
	"strings"
)

// Invocation is one simple command of a shell line: a program and its words.
type Invocation struct {
	Words []string
	// Scope names the subshell or command substitution the command runs in
	// ("" at the top level, "1" in the first one, "1.2" in the second one nested in it).
	Scope string
	// Stdin is true when the command reads what a pipe, a redirection or a
	// here-document gives it.
	Stdin bool
	// Writes are the targets of the output redirections of the command (`> file`, `>> file`).
	Writes []string
	// Via names the wrapper that made up the shell the words start with (`sudo -s`, `flock -c`) or that
	// feeds them (`xargs`), after Unwrap; the reason of a refusal depends on it.
	Via string
	// Env are the NAME=value words that precede the program in the shell line itself
	// (`SKIP=x git commit`); the parser reads them apart from Words.
	Env []string
	// StringRead is true when the string this shell runs was read: its commands follow as invocations.
	StringRead bool
}

var assignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

// Unwrap drops the leading NAME=value words and wrappers (env, sudo, time,
// nohup, timeout, rtk, mise exec --, xargs...), so that the program really run
// comes first. Every guard reads commands through it.
func (i Invocation) Unwrap() Invocation {
	words, fed, via := peelFed(i.Words)
	return Invocation{Words: words, Scope: i.Scope, Stdin: i.Stdin || fed, Via: via}
}

// Assignments are the NAME=value words that precede the program, those given to
// `env` included, in order.
func (i Invocation) Assignments() []string {
	unwrapped := i.Unwrap().Words
	found := slices.Clone(i.Env)
	for _, w := range i.Words[:max(0, len(i.Words)-len(unwrapped))] {
		if assignment.MatchString(w) {
			found = append(found, w)
		}
	}
	return found
}

// Name is the base name of the program (`/usr/bin/git` is `git`), or "" for an empty invocation.
func (i Invocation) Name() string {
	if len(i.Words) == 0 {
		return ""
	}
	return program(i.Words[0])
}

// Args are the words after the program.
func (i Invocation) Args() []string {
	if len(i.Words) == 0 {
		return nil
	}
	return i.Words[1:]
}

// HasArg reports whether one of the words is among the arguments.
func (i Invocation) HasArg(words ...string) bool {
	return slices.ContainsFunc(i.Args(), func(a string) bool { return slices.Contains(words, a) })
}

// WantsHelp reports whether the invocation only asks for help.
func (i Invocation) WantsHelp() bool { return i.HasArg("--help", "-h") }

// Operands are the arguments that are not flags. A flag listed in valueFlags
// takes the next word as its value; "-x=value" carries its own.
func (i Invocation) Operands(valueFlags ...string) []string {
	var ops []string
	args := i.Args()
	for n := 0; n < len(args); n++ {
		a := args[n]
		switch {
		case !strings.HasPrefix(a, "-"):
			ops = append(ops, a)
		case !strings.Contains(a, "=") && slices.Contains(valueFlags, a):
			n++
		}
	}
	return ops
}

// FlagValue is the value of the first of the named flags, written "--flag value"
// or "--flag=value", or "" when none is set.
func (i Invocation) FlagValue(names ...string) string {
	args := i.Args()
	for n, a := range args {
		for _, name := range names {
			if a == name && n+1 < len(args) {
				return args[n+1]
			}
			if v, ok := strings.CutPrefix(a, name+"="); ok {
				return v
			}
		}
	}
	return ""
}

// FlagValues is every value, in order, of the named flags, written "--flag value",
// "--flag=value" or, for a one-letter name such as "-X", "-Xvalue".
func (i Invocation) FlagValues(names ...string) []string {
	var vals []string
	args := i.Args()
	skip := false
	for n, a := range args {
		if skip {
			skip = false
			continue
		}
		for _, name := range names {
			if a == name && n+1 < len(args) {
				vals = append(vals, args[n+1])
				skip = true
				break
			}
			if v, ok := strings.CutPrefix(a, name+"="); ok {
				vals = append(vals, v)
				break
			}
			if v, ok := strings.CutPrefix(a, name); ok && len(name) == 2 && v != "" {
				vals = append(vals, v)
				break
			}
		}
	}
	return vals
}
