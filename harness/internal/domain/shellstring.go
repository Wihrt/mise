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
		"watch", "parallel", "entr", "direnv", "dotenv", "nsenter", "unshare", "chroot", "runuser", "su",
		"script", "strace", "ltrace", "git", "make", "gmake", "tmux", "screen",
	}

	// shellValueFlags are the options of a shell that take a value as the next word.
	shellValueFlags = []string{"-o", "+o", "-O", "+O", "--rcfile", "--init-file"}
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
		if isShell(program(inv.Words[n])) && readsAString(inv.Words[n+1:], false) {
			return true
		}
	}
	return false
}

// isShell reports a shell by its name, or the variable that holds the user's shell.
func isShell(name string) bool {
	return slices.Contains(shells, name) || name == "$SHELL" || name == "${SHELL}"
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
		if slices.Contains(shellValueFlags, arg) {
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
	}
	return fed
}
