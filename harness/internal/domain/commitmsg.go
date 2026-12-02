package domain

import (
	"regexp"
	"slices"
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
// command gives none (-F, an editor, --amend alone), or when git records another one (--fixup, --squash): the hook cannot read it.
func CommitMessage(inv Invocation) (string, bool) {
	args := inv.Args()
	for _, arg := range args {
		if name, _, _, ok := longOption(arg); ok && (name == "fixup" || name == "squash") {
			return "", false // git records `fixup! <subject>`, not the message given
		}
	}
	for n, arg := range args {
		if name, value, hasValue, ok := longOption(arg); ok && name == "message" {
			if hasValue {
				return resolve(value, true)
			}
			return resolve(valueAfter(args, n))
		}
		if strings.HasPrefix(arg, "--") || !strings.HasPrefix(arg, "-") {
			continue
		}
		if msg, found, takesNext := shortMessage(arg[1:]); found {
			if takesNext {
				return resolve(valueAfter(args, n))
			}
			return resolve(msg, true)
		}
	}
	return "", false
}

// commitLongOptions are the long options of `git commit` (git 2.43, `git commit --git-completion-helper`
// and the hidden ones), each also with its `no-` form.
var commitLongOptions = func() []string {
	names := []string{
		"quiet", "verbose", "file", "author", "date", "message", "reedit-message", "reuse-message", "fixup", "squash",
		"reset-author", "trailer", "signoff", "template", "edit", "cleanup", "status", "gpg-sign", "all", "include",
		"interactive", "patch", "only", "verify", "dry-run", "short", "branch", "ahead-behind", "porcelain", "long",
		"null", "amend", "post-rewrite", "untracked-files", "pathspec-from-file", "pathspec-file-nul",
		"allow-empty", "allow-empty-message", "no-verify",
	}
	for _, n := range slices.Clone(names) {
		if !strings.HasPrefix(n, "no-") {
			names = append(names, "no-"+n)
		}
	}
	return names
}()

// longOption reads a long option of `git commit` as git does (parse-options): the name is
// exact, or the only option that starts with the words given (`--fixu`, `--fix=HEAD`, `--sq`,
// `--mes x` are `--fixup`, `--fixup`, `--squash`, `--message`); an ambiguous prefix (`--fi` is
// `--file` or `--fixup`, `--s`) is an error for git and not an option here. The value is the
// text after `=`, when there is one.
func longOption(arg string) (name, value string, hasValue, ok bool) {
	body, found := strings.CutPrefix(arg, "--")
	if !found || body == "" {
		return "", "", false, false
	}
	prefix, value, hasValue := strings.Cut(body, "=")
	if slices.Contains(commitLongOptions, prefix) {
		return prefix, value, hasValue, true
	}
	var matches []string
	for _, option := range commitLongOptions {
		if strings.HasPrefix(option, prefix) {
			matches = append(matches, option)
		}
	}
	if len(matches) != 1 {
		return "", "", false, false
	}
	return matches[0], value, hasValue, true
}

// heredocMessage is the usual way an agent passes a long message: a command
// substitution that prints a here-document, `$(cat <<'EOF' ... EOF)`. The
// printed shell text puts a line continuation between cat and <<.
var heredocHead = regexp.MustCompile(`(?s)^\$\(\s*cat(?:\s|\\\n)*<<(-?)[ \t]*(["']?)([A-Za-z_][A-Za-z0-9_]*)(["']?)[ \t]*\n(.*)$`)

// resolve turns the text given to -m into the message git records. Text that
// only a shell can compute (a variable, a backtick or command substitution) is
// unreadable, except the here-document idiom, whose body is the message.
func resolve(msg string, ok bool) (string, bool) {
	if !ok || !strings.HasPrefix(msg, "$") && !strings.HasPrefix(msg, "`") {
		return msg, ok
	}
	return heredocBody(msg)
}

// heredocBody is the body of `$(cat <<TAG ... TAG)`, false for anything else.
func heredocBody(msg string) (string, bool) {
	m := heredocHead.FindStringSubmatch(msg)
	if m == nil || m[2] != m[4] {
		return "", false
	}
	dash, tag := m[1] == "-", m[3]
	var body []string
	lines := strings.Split(m[5], "\n")
	for i, line := range lines {
		closing := strings.TrimLeft(line, " \t")
		if closing != tag && closing != tag+")" {
			body = append(body, line)
			continue
		}
		// What follows the closing tag must be the end of the substitution, nothing else.
		tail := strings.TrimSpace(strings.Join(lines[i+1:], "\n"))
		closed := closing == tag+")" && tail == "" || closing == tag && tail == ")"
		if !closed {
			return "", false
		}
		text := strings.Join(body, "\n")
		if dash {
			text = strings.TrimLeft(text, "\t")
		}
		return text, true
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
