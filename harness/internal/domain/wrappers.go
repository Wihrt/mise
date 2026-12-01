package domain

import (
	"path/filepath"
	"slices"
	"strings"
)

// wrapper is a program that runs the command that follows its own options.
type wrapper struct {
	valueFlags []string // options that take the next word as their value
	operands   int      // words that precede the command (timeout's duration)
	unless     []string // options after which operands is zero (taskset -c list)
	passes     []string // subcommands that pass the rest through (rtk bypass, rtk proxy)
}

// wrappers is the one table of the programs every guard sees through, by base name.
var wrappers = map[string]wrapper{
	"command": {},
	"builtin": {},
	"exec":    {},
	"time":    {},
	"nohup":   {},
	"setsid":  {},
	"rtk":     {passes: []string{"bypass", "proxy"}},
	"nice":    {valueFlags: []string{"-n", "--adjustment"}},
	"ionice":  {valueFlags: []string{"-c", "-n", "-p", "--class", "--classdata", "--pid"}},
	"stdbuf":  {valueFlags: []string{"-i", "-o", "-e", "--input", "--output", "--error"}},
	"taskset": {valueFlags: []string{"-c", "--cpu-list"}, operands: 1, unless: []string{"-c", "--cpu-list"}},
	"chrt":    {operands: 1},
	"flock":   {valueFlags: []string{"-w", "--timeout", "-E", "--conflict-exit-code"}, operands: 1},
	"env":     {valueFlags: []string{"-u", "--unset", "-C", "--chdir"}},
	"sudo":    {valueFlags: []string{"-u", "-g", "-h", "-p", "-r", "-t", "-C", "-D", "-R", "-T", "-U"}},
	"doas":    {valueFlags: []string{"-u", "-C"}},
	"timeout": {valueFlags: []string{"-s", "--signal", "-k", "--kill-after"}, operands: 1},
	"xargs":   {valueFlags: []string{"-I", "-n", "-P", "-L", "-d", "-E", "-s", "-a", "--max-args", "--max-procs", "--delimiter"}},
}

// program is a word read as the shell reads a command name: a leading backslash
// (`\git`) only turns aliases off, and a path is its base name.
func program(word string) string { return filepath.Base(strings.TrimPrefix(word, "\\")) }

// peel drops the leading NAME=value words and wrappers, with their options.
func peel(words []string) []string {
	for len(words) > 0 {
		if assignment.MatchString(words[0]) {
			words = words[1:]
			continue
		}
		if rest, ok := peelMiseExec(words); ok {
			words = rest
			continue
		}
		w, ok := wrappers[program(words[0])]
		if !ok {
			return append([]string{strings.TrimPrefix(words[0], "\\")}, words[1:]...)
		}
		words = skipOptions(words[1:], w)
		if len(words) > 0 && slices.Contains(w.passes, words[0]) {
			words = words[1:]
		}
	}
	return words
}

// peelMiseExec drops `mise exec ... --` and `mise x ... --`, the command that follows the `--` being the one run;
// without `--`, the tool specs (`node@20`) and options are dropped and the next word is the command.
func peelMiseExec(words []string) ([]string, bool) {
	if program(words[0]) != "mise" || len(words) == 1 || (words[1] != "exec" && words[1] != "x") {
		return nil, false
	}
	if at := slices.Index(words, "--"); at != -1 {
		return words[at+1:], true
	}
	rest := skipOptions(words[2:], wrapper{valueFlags: []string{"-C", "--cd", "-E", "--env", "-j", "--jobs"}})
	for len(rest) > 0 && strings.Contains(rest[0], "@") {
		rest = rest[1:]
	}
	if len(rest) == 0 {
		return nil, false
	}
	return rest, true
}

// skipOptions drops the options of a wrapper, and the operands it takes before its command.
func skipOptions(words []string, w wrapper) []string {
	operands := w.operands
	for len(words) > 0 && strings.HasPrefix(words[0], "-") && words[0] != "-" {
		if words[0] == "--" {
			return words[1:]
		}
		skip := 1
		if slices.Contains(w.valueFlags, words[0]) {
			skip = 2
		}
		if slices.Contains(w.unless, words[0]) {
			operands = 0
		}
		words = words[min(skip, len(words)):]
	}
	words = words[min(operands, len(words)):]
	if len(words) > 0 && words[0] == "--" {
		return words[1:]
	}
	return words
}
