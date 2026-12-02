package domain

import (
	"slices"
	"strings"
)

var (
	shells = []string{"bash", "sh", "zsh", "dash", "ksh", "fish"}

	// otherEnvironment are the programs that run what follows in another environment (a
	// container, a pod, a remote host): a shell there is not a shell of this machine.
	otherEnvironment = []string{
		"docker", "docker-compose", "podman", "podman-compose", "nerdctl", "kubectl", "oc", "ssh",
		"lxc", "limactl", "minikube", "colima", "devcontainer",
	}

	// findExec are the actions of find that run a command: the command starts right after.
	findExec = []string{"-exec", "-execdir", "-ok", "-okdir"}

	// stringRunners are the programs whose -c option runs a string through a shell.
	stringRunners = []string{"su", "script"}
)

// launcher is a program that starts a command given among its words: where that command
// starts is after the options of the launcher (with those that take a value), its
// subcommands, and the operands it keeps for itself.
type launcher struct {
	valueFlags []string
	subs       []string
	operands   int
}

// launchers is the table of the programs that start a command (uv run, npx, watch, tmux
// new-session...). Only the command they start is judged: a shell word further right is
// an argument of that command (`npx shfmt -ln bash -s`), not a launch. A launcher missing here
// is a shell launch the guard does not see: add it to this table. A launcher with an option
// that takes a value missing from its valueFlags reads that value as the command: it is
// then judged as that command, which is not a shell, and the launch is missed.
var launchers = map[string]launcher{
	"find":     {},
	"uv":       {subs: []string{"run", "tool"}, valueFlags: []string{"--with", "--python", "-p", "--project", "--directory", "--env-file", "--extra", "--group", "--package", "--index", "--with-requirements"}},
	"uvx":      {valueFlags: []string{"--from", "--with", "--python", "-p"}},
	"pipx":     {subs: []string{"run"}, valueFlags: []string{"--spec", "--python"}},
	"poetry":   {subs: []string{"run"}},
	"pdm":      {subs: []string{"run"}},
	"npx":      {valueFlags: []string{"-p", "--package"}},
	"npm":      {subs: []string{"exec", "x"}, valueFlags: []string{"-w", "--workspace", "-p", "--package"}},
	"pnpm":     {subs: []string{"exec", "dlx"}},
	"yarn":     {subs: []string{"exec", "dlx"}},
	"bun":      {subs: []string{"x"}},
	"bunx":     {},
	"watch":    {valueFlags: []string{"-n", "--interval"}},
	"parallel": {valueFlags: []string{"-j", "--jobs", "-n", "-N", "-S", "-a", "--arg-file", "--sshlogin", "--colsep"}},
	"entr":     {},
	"direnv":   {subs: []string{"exec"}, operands: 1},
	"dotenv":   {valueFlags: []string{"-f", "-e"}},
	"nsenter":  {valueFlags: []string{"-t", "--target", "-S", "-G", "-W", "--wd"}},
	"unshare":  {},
	"chroot":   {valueFlags: []string{"--userspec", "--groups"}, operands: 1},
	"runuser":  {valueFlags: []string{"-u", "--user", "-g", "--group", "-G"}},
	"strace":   {valueFlags: []string{"-e", "-o", "-p", "-s", "-u", "-E", "-b", "-P", "-I", "-O", "-S", "-a", "-X"}},
	"ltrace":   {valueFlags: []string{"-e", "-o", "-p", "-s", "-u", "-n"}},
	"git":      {subs: []string{"bisect", "run"}},
	"make":     {valueFlags: []string{"-C", "-f", "-j", "-I", "-o", "-W", "-l"}},
	"gmake":    {valueFlags: []string{"-C", "-f", "-j", "-I", "-o", "-W", "-l"}},
	"tmux": {
		subs:       []string{"new-session", "new", "new-window", "neww", "split-window", "splitw", "respawn-pane", "respawn-window"},
		valueFlags: []string{"-c", "-n", "-s", "-t", "-x", "-y", "-e", "-F", "-f"},
	},
	"screen": {valueFlags: []string{"-S", "-t", "-c", "-p", "-h", "-s"}},
}

// RunsShellString reports an invocation that makes a shell execute a string or a
// script it reads on its input: `eval`, a shell with -c or -s, a shell that a
// pipe, a redirection or a here-document feeds and that runs no script file, `su -c`.
// It looks at the program of the invocation (after the wrappers) and, for a launcher
// of the table, at the command it starts (`uv run bash -c`, `find -exec env sh -c`),
// itself seen through the wrappers. What runs in another environment (`docker exec`,
// `kubectl exec`, `ssh`) and the words of any other program (`echo bash -c x`) are not.
func RunsShellString(inv Invocation) bool {
	inv = inv.Unwrap()
	name := inv.Name()
	if name == "eval" {
		return true
	}
	if slices.Contains(otherEnvironment, name) {
		return false
	}
	if isShell(name) {
		return readsAString(inv.Args(), inv.Stdin)
	}
	if slices.Contains(stringRunners, name) {
		return hasCommandOption(inv.Args())
	}
	l, ok := launchers[name]
	if !ok {
		return false
	}
	for _, command := range launched(name, l, inv.Words) {
		if runsShellString(Invocation{Words: command}.Unwrap()) {
			return true
		}
	}
	return false
}

// runsShellString judges the command a launcher started, which is not itself a launcher run again.
func runsShellString(inv Invocation) bool {
	if len(inv.Words) == 0 {
		return false
	}
	name := inv.Name()
	if name == "eval" {
		return true
	}
	if isShell(name) {
		return readsAString(inv.Args(), false)
	}
	return slices.Contains(stringRunners, name) && hasCommandOption(inv.Args())
}

// launched are the commands a launcher starts: after each -exec of find, else after
// the options, subcommands and operands of the launcher.
func launched(name string, l launcher, words []string) [][]string {
	if name == "find" {
		var commands [][]string
		for i, w := range words {
			if slices.Contains(findExec, w) {
				commands = append(commands, words[i+1:])
			}
		}
		return commands
	}
	rest := words[1:]
	for {
		rest = skipOptions(rest, wrapper{valueFlags: l.valueFlags})
		if len(rest) == 0 || !slices.Contains(l.subs, rest[0]) {
			break
		}
		rest = rest[1:]
	}
	return [][]string{rest[min(l.operands, len(rest)):]}
}

// hasCommandOption reports a -c (or --command) of su, script: the string it runs through a shell.
func hasCommandOption(args []string) bool {
	for _, arg := range args {
		if arg == "--command" || strings.HasPrefix(arg, "--command=") {
			return true
		}
		if strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--") && strings.Contains(arg, "c") {
			return true
		}
	}
	return false
}

// isShell reports a shell by its name, or the variable that holds the user's shell.
func isShell(name string) bool {
	return slices.Contains(shells, name) || name == "$SHELL" || name == "${SHELL}"
}

// optionNames is how many words a short-option cluster takes as names: bash reads one for each o
// (`-o pipefail`, `-ou pipefail`, `-oo pipefail errexit`) and one for each O (`-O extglob`, a shopt).
func optionNames(arg string) int {
	if strings.HasPrefix(arg, "--") || len(arg) < 2 {
		return 0
	}
	return strings.Count(arg, "o") + strings.Count(arg, "O")
}

// readsAString reads the options of a shell up to its script: -c or -s, alone or
// in a cluster of short options, mean a string or a script read from the input;
// no script and an input fed by a pipe or a redirection mean the same.
func readsAString(args []string, fed bool) bool {
	skip := 0 // the words that name the options of the previous cluster
	for _, arg := range args {
		if skip > 0 {
			skip--
			continue
		}
		if arg == "--" || !strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "+") {
			return false // the script, or the end of the options
		}
		if arg == "--version" || arg == "--help" {
			return false // it prints and exits
		}
		if arg == "--rcfile" || arg == "--init-file" {
			skip = 1
			continue
		}
		if strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--") {
			if strings.Contains(arg, "n") {
				return false // -n only checks the syntax: nothing runs
			}
			if strings.ContainsAny(arg, "cs") {
				return true
			}
		}
		skip = optionNames(arg)
	}
	return fed
}
