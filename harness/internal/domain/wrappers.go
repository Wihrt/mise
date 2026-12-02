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
	// A cluster of short options (`sudo -Hu postgres`) whose letters are all boolean but the last, which
	// takes a value, consumes the next word.
	boolLetters  string
	valueLetters string
}

// wrappers is the one table of the programs every guard sees through, by base name.
var wrappers = map[string]wrapper{
	"command": {},
	"builtin": {},
	"exec":    {valueFlags: []string{"-a"}},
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
	"sudo": {
		valueFlags:  []string{"-u", "-g", "-h", "-p", "-r", "-t", "-C", "-D", "-R", "-T", "-U"},
		boolLetters: "AbEHnPSsiIkKvVBl", valueLetters: "ughprtCDRTU",
	},
	"doas":    {valueFlags: []string{"-u", "-C"}},
	"timeout": {valueFlags: []string{"-s", "--signal", "-k", "--kill-after"}, operands: 1},
	"xargs":   {valueFlags: []string{"-I", "-n", "-P", "-L", "-d", "-E", "-s", "-a", "-J", "-S", "-R", "--max-args", "--max-procs", "--delimiter"}},
}

// program is a word read as the shell reads a command name: a leading backslash
// (`\git`) only turns aliases off, and a path is its base name.
func program(word string) string { return filepath.Base(strings.TrimPrefix(word, "\\")) }

// peelFed drops the leading NAME=value words and wrappers, with their options, and tells whether
// xargs was among them (it feeds its input to the command), and which wrapper made up the shell
// the words now start with (`sudo -s`, `flock -c`) or fed it (`xargs`).
func peelFed(words []string) (peeled []string, fed bool, via string) {
	wrapped := false // a wrapper was peeled: a `--` that follows ends its options
	for len(words) > 0 {
		if wrapped && words[0] == "--" {
			words = words[1:]
			continue
		}
		if assignment.MatchString(words[0]) {
			words = words[1:]
			continue
		}
		if split, ok := splitString(words); ok {
			words, wrapped = split, true
			continue
		}
		if shell, by, ok := shellOf(words); ok {
			words, wrapped, via = shell, true, by
			continue
		}
		if rest, ok := peelMiseExec(words); ok {
			words, wrapped = rest, true
			continue
		}
		w, ok := wrappers[program(words[0])]
		if !ok {
			return append([]string{strings.TrimPrefix(words[0], "\\")}, words[1:]...), fed, via
		}
		wrapped = true
		if program(words[0]) == "xargs" {
			fed, via = true, "xargs"
		}
		words = skipOptions(words[1:], w)
		if len(words) > 0 && slices.Contains(w.passes, words[0]) {
			words = words[1:]
		}
	}
	return words, fed, via
}

// shellOf reads the wrappers that run a shell: `flock -c "x" file` is `sh -c x`, and so is `sudo -s x` or
// `sudo -i x`; a bare `sudo -s` or `sudo -i` is a shell that reads its input, `sh -s`.
func shellOf(words []string) (shell []string, by string, ok bool) {
	switch program(words[0]) {
	case "flock":
		shell, ok = flockCommand(words)
	case "sudo":
		shell, ok = sudoShell(words)
	}
	return shell, program(words[0]), ok
}

// flockCommand reads flock's own -c/--command, which passes a single command to a shell: it can stand
// before or after the lock file, and no further: what follows the command word belongs to the command
// (`flock /l pytest -c pytest.ini`).
func flockCommand(words []string) ([]string, bool) {
	fileSeen := false
	for i := 1; i < len(words); i++ {
		w := words[i]
		if v, ok := strings.CutPrefix(w, "--command="); ok {
			return []string{"sh", "-c", v}, true
		}
		if w == "-c" || w == "--command" {
			if i+1 == len(words) {
				return nil, false
			}
			return []string{"sh", "-c", words[i+1]}, true
		}
		if strings.HasPrefix(w, "-") && w != "-" && w != "--" {
			if slices.Contains(wrappers["flock"].valueFlags, w) {
				i++
			}
			continue
		}
		if fileSeen || w == "--" {
			return nil, false // the command: its options are its own
		}
		fileSeen = true
	}
	return nil, false
}

// sudoShell reads sudo's -s/--shell and -i/--login, which run the user's shell with the rest as its command.
func sudoShell(words []string) ([]string, bool) {
	for i := 1; i < len(words); i++ {
		w := words[i]
		if !strings.HasPrefix(w, "-") || w == "--" {
			return nil, false
		}
		sudo := wrappers["sudo"]
		takes := slices.Contains(sudo.valueFlags, w) || sudo.clusterTakesValue(w)
		if w == "--shell" || w == "--login" || sudoShellCluster(w) {
			rest := words[min(i+1+boolToInt(takes), len(words)):]
			if len(rest) > 0 {
				return []string{"sh", "-c", strings.Join(rest, " ")}, true
			}
			return []string{"sh", "-s"}, true
		}
		if takes {
			i++
		}
	}
	return nil, false
}

// sudoShellCluster reports sudo's -s or -i, alone or in a cluster of its short options (`-i`, `-iu`, `-Hs`).
func sudoShellCluster(w string) bool {
	sudo := wrappers["sudo"]
	if len(w) < 2 || strings.HasPrefix(w, "--") || !strings.HasPrefix(w, "-") {
		return false
	}
	letters := w[1:]
	valid := strings.Trim(letters, sudo.boolLetters) == "" || sudo.clusterTakesValue(w)
	return valid && strings.ContainsAny(letters, "si")
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// splitString reads `env -S "bash -c x"` (also --split-string, -Sbash): env splits the string into
// the command it runs, so the words are those of the string followed by the rest.
func splitString(words []string) ([]string, bool) {
	if program(words[0]) != "env" {
		return nil, false
	}
	for i := 1; i < len(words); i++ {
		w := words[i]
		if w == "-S" || w == "--split-string" {
			if i+1 == len(words) {
				return nil, false
			}
			return append(strings.Fields(words[i+1]), words[i+2:]...), true
		}
		if v, ok := strings.CutPrefix(w, "--split-string="); ok {
			return append(strings.Fields(v), words[i+1:]...), true
		}
		if v, ok := strings.CutPrefix(w, "-S"); ok {
			return append(strings.Fields(v), words[i+1:]...), true
		}
		if !strings.HasPrefix(w, "-") && !assignment.MatchString(w) {
			return nil, false // the command: no -S before it
		}
		if slices.Contains(wrappers["env"].valueFlags, w) {
			i++
		}
	}
	return nil, false
}

// peelMiseExec drops `mise exec ... --` and `mise x ... --`, the command that follows the `--` being the one run;
// without `--`, the tool specs (`node@20`) and options are dropped and the next word is the command.
func peelMiseExec(words []string) ([]string, bool) {
	if program(words[0]) != "mise" || len(words) == 1 || (words[1] != "exec" && words[1] != "x") {
		return nil, false
	}
	for i, w := range words {
		if w == "--" {
			return words[i+1:], true
		}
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

// clusterTakesValue reports a cluster of short options (`-Hu`, `-nu`) that ends with an option taking a value.
func (w wrapper) clusterTakesValue(arg string) bool {
	if len(arg) < 3 || strings.HasPrefix(arg, "--") || w.valueLetters == "" {
		return false
	}
	letters := arg[1:]
	last := letters[len(letters)-1:]
	return strings.Contains(w.valueLetters, last) && strings.Trim(letters[:len(letters)-1], w.boolLetters) == ""
}

// skipOptions drops the options of a wrapper, and the operands it takes before its command.
func skipOptions(words []string, w wrapper) []string {
	operands := w.operands
	for len(words) > 0 && strings.HasPrefix(words[0], "-") && words[0] != "-" {
		if words[0] == "--" {
			words = words[1:]
			break
		}
		skip := 1
		if slices.Contains(w.valueFlags, words[0]) || w.clusterTakesValue(words[0]) {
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
