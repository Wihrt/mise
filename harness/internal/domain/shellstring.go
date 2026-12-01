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

	// launchers are the programs that start the command among their words (find -exec, uv run,
	// npx...). A shell word is a launch only in command position or behind one of these: for any
	// other program (echo, shfmt -ln bash, grep) it is an option value or a word to print.
	// A launcher missing from this list is a shell launch the guard does not see: add it here.
	launchers = []string{
		"find", "uv", "uvx", "pipx", "poetry", "pdm", "npx", "npm", "pnpm", "yarn", "bun", "bunx",
		"watch", "parallel", "entr", "direnv", "dotenv", "nsenter", "unshare", "chroot", "runuser",
		"strace", "ltrace", "git", "make", "gmake", "tmux", "screen",
	}

)

// RunsShellString reports an invocation that makes a shell execute a string or a
// script it reads on its input: `eval`, a shell with -c or -s, a shell that a
// pipe, a redirection or a here-document feeds and that runs no script file. It
// looks at the program of the invocation (after the wrappers) and at the shells
// among its words (`uv run bash -c`, `find -exec sh -c`), so a shell launched by
// a local program is found too. What runs in another environment (`docker exec`,
// `kubectl exec`, `ssh`) and the words of a program that only prints them
// (`echo bash -c x`) are not.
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
	if !slices.Contains(launchers, name) {
		return false
	}
	for n := 1; n < len(inv.Words); n++ {
		if isShell(program(inv.Words[n])) && inCommandPosition(name, inv.Words[n-1]) && readsAString(inv.Words[n+1:], false) {
			return true
		}
	}
	return false
}

// inCommandPosition tells whether a shell word that follows prev, behind the launcher, is the
// command the launcher starts: after find's -exec, or after anything that is not an option (an
// option's value is not a command: `shfmt -ln bash -s`, `npx shfmt -ln bash`).
func inCommandPosition(launcher, prev string) bool {
	if launcher == "find" {
		return slices.Contains([]string{"-exec", "-execdir", "-ok", "-okdir"}, prev)
	}
	return !strings.HasPrefix(prev, "-")
}

// isShell reports a shell by its name, or the variable that holds the user's shell.
func isShell(name string) bool {
	return slices.Contains(shells, name) || name == "$SHELL" || name == "${SHELL}"
}

// takesValue reports a short-option cluster (-o, +o, -euo, -O) whose last letter is o or O: it names
// a shell option (`-o pipefail`) or a shopt (`-O extglob`) in the next word.
func takesValue(arg string) bool {
	if strings.HasPrefix(arg, "--") || len(arg) < 2 {
		return false
	}
	return strings.HasSuffix(arg, "o") || strings.HasSuffix(arg, "O")
}

// readsAString reads the options of a shell up to its script: -c or -s, alone or
// in a cluster of short options, mean a string or a script read from the input;
// no script and an input fed by a pipe or a redirection mean the same.
func readsAString(args []string, fed bool) bool {
	for n := 0; n < len(args); n++ {
		arg := args[n]
		if arg == "--" || !strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "+") {
			return false // the script, or the end of the options
		}
		if arg == "--version" || arg == "--help" {
			return false // it prints and exits
		}
		if arg == "--rcfile" || arg == "--init-file" {
			n++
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
		if takesValue(arg) {
			n++ // a cluster ending in o or O (-euo pipefail) takes the next word as its option name
		}
	}
	return fed
}
