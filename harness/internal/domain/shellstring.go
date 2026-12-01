package domain

import (
	"path/filepath"
	"slices"
	"strings"
)

var (
	shells = []string{"bash", "sh", "zsh", "dash", "ksh", "fish"}

	// shellWrappers are the programs that run the command that follows, with the
	// options of theirs that take a value as the next word.
	shellWrappers = map[string][]string{
		"command": nil,
		"exec":    nil,
		"time":    nil,
		"nohup":   nil,
		"env":     {"-u", "--unset", "-C", "--chdir"},
		"sudo":    {"-u", "-g", "-h", "-p", "-r", "-t", "-C", "-D", "-R", "-T", "-U"},
		"nice":    {"-n"},
	}

	// shellValueFlags are the options of a shell that take a value as the next word.
	shellValueFlags = []string{"-o", "+o", "-O", "+O", "--rcfile", "--init-file"}
)

// RunsShellString reports an invocation that launches a shell to execute a
// string: `eval`, or a shell with -c, alone or in a cluster of short options
// (`bash -lc`), after the wrappers (`env`, `sudo -u x`, `time`, `command`...).
// A shell that runs a script, asks for its version or reads no argument is not
// one, nor is a shell that another program (`docker exec`, `ssh`, `xargs`)
// launches: this looks at the command of the invocation only.
func RunsShellString(inv Invocation) bool {
	words := peelWrappers(inv.Words)
	if len(words) == 0 {
		return false
	}
	name := filepath.Base(words[0])
	if name == "eval" {
		return true
	}
	return slices.Contains(shells, name) && hasCommandString(words[1:])
}

// peelWrappers drops the leading NAME=value words and wrappers, with their options.
func peelWrappers(words []string) []string {
	for len(words) > 0 {
		if assignment.MatchString(words[0]) {
			words = words[1:]
			continue
		}
		valueFlags, wrapper := shellWrappers[filepath.Base(words[0])]
		if !wrapper {
			return words
		}
		words = words[1:]
		for len(words) > 0 && strings.HasPrefix(words[0], "-") && words[0] != "-" {
			skip := 1
			if slices.Contains(valueFlags, words[0]) {
				skip = 2
			}
			words = words[min(skip, len(words)):]
		}
	}
	return words
}

// hasCommandString reads the options of a shell up to its script: -c alone or
// in a cluster of short options means a string to run.
func hasCommandString(args []string) bool {
	for n := 0; n < len(args); n++ {
		arg := args[n]
		if arg == "--" || !strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "+") {
			return false // the script, or the end of the options
		}
		if slices.Contains(shellValueFlags, arg) {
			n++
			continue
		}
		if strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--") && strings.Contains(arg, "c") {
			return true
		}
	}
	return false
}
