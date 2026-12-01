package domain

import (
	"regexp"
	"strings"
)

// toolingOrDocs is the header of a commit that only equips or documents the
// repository: type chore with the scope tooling, or type docs, with or without
// a scope; a breaking-change mark is allowed.
var toolingOrDocs = regexp.MustCompile(`^(?:chore\(tooling\)|docs(?:\([^()\s]+\))?)!?: \S`)

// ToolingOrDocs reports whether the header (the first line) of a commit message
// is a tooling or a documentation commit. It reads the whole type and scope:
// `documentation: x` is not `docs`, `chore(tooling-extra): x` is not `chore(tooling)`.
func ToolingOrDocs(message string) bool {
	header, _, _ := strings.Cut(message, "\n")
	return toolingOrDocs.MatchString(header)
}

// shortValueFlags are the short options of `git commit` that take a value, which
// follows in the same word or in the next one.
const shortValueFlags = "FCcStu"

// CommitMessage is the message given to a `git commit` by its first -m, written
// `-m x`, `-mx`, `-am x`, `--message x` or `--message=x`. It is false when the
// command gives none (-F, an editor, --amend alone): the hook cannot read it.
func CommitMessage(inv Invocation) (string, bool) {
	args := inv.Args()
	for n := 0; n < len(args); n++ {
		arg := args[n]
		switch {
		case arg == "--message":
			return valueAfter(args, n)
		case strings.HasPrefix(arg, "--message="):
			return strings.TrimPrefix(arg, "--message="), true
		case strings.HasPrefix(arg, "--") || !strings.HasPrefix(arg, "-"):
			continue
		}
		if msg, found, takesNext := shortMessage(arg[1:]); found {
			if takesNext {
				return valueAfter(args, n)
			}
			return msg, true
		}
	}
	return "", false
}

// valueAfter is the word after position n.
func valueAfter(args []string, n int) (string, bool) {
	if n+1 < len(args) {
		return args[n+1], true
	}
	return "", false
}

// shortMessage reads a cluster of short options (`am`, `mx`, `vm`): found when
// it holds -m, with the message when it is attached, or takesNext when the
// message is the next word. A cluster stops at the first option that takes a value.
func shortMessage(cluster string) (msg string, found, takesNext bool) {
	for i, c := range cluster {
		if c == 'm' {
			if rest := cluster[i+1:]; rest != "" {
				return rest, true, false
			}
			return "", true, true
		}
		if strings.ContainsRune(shortValueFlags, c) {
			return "", false, false
		}
	}
	return "", false, false
}
