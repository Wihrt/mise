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
}

// wrappers is the one table of the programs every guard sees through, by base name.
var wrappers = map[string]wrapper{
	"command": {},
	"exec":    {},
	"time":    {},
	"nohup":   {},
	"rtk":     {},
	"nice":    {valueFlags: []string{"-n", "--adjustment"}},
	"env":     {valueFlags: []string{"-u", "--unset", "-C", "--chdir"}},
	"sudo":    {valueFlags: []string{"-u", "-g", "-h", "-p", "-r", "-t", "-C", "-D", "-R", "-T", "-U"}},
	"doas":    {valueFlags: []string{"-u", "-C"}},
	"timeout": {valueFlags: []string{"-s", "--signal", "-k", "--kill-after"}, operands: 1},
	"xargs":   {valueFlags: []string{"-I", "-n", "-P", "-L", "-d", "-E", "-s", "-a", "--max-args", "--max-procs", "--delimiter"}},
}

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
		w, ok := wrappers[filepath.Base(words[0])]
		if !ok {
			return words
		}
		words = skipOptions(words[1:], w)
	}
	return words
}

// peelMiseExec drops `mise exec ... --` and `mise x ... --`, the command that follows the `--` being the one run.
func peelMiseExec(words []string) ([]string, bool) {
	if filepath.Base(words[0]) != "mise" || len(words) == 1 || (words[1] != "exec" && words[1] != "x") {
		return nil, false
	}
	if at := slices.Index(words, "--"); at != -1 {
		return words[at+1:], true
	}
	return nil, false
}

// skipOptions drops the options of a wrapper, and the operands it takes before its command.
func skipOptions(words []string, w wrapper) []string {
	for len(words) > 0 && strings.HasPrefix(words[0], "-") && words[0] != "-" {
		if words[0] == "--" {
			return words[1:]
		}
		skip := 1
		if slices.Contains(w.valueFlags, words[0]) {
			skip = 2
		}
		words = words[min(skip, len(words)):]
	}
	return words[min(w.operands, len(words)):]
}
