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

// launcher is a program that starts a command given among its words. Where that command
// starts: after the options of the launcher (valueFlags take the next word as their value, flags
// do not), its subcommands (subOperands: the words some of them keep, `yarn workspace <name>`),
// and the operands it keeps for itself.
type launcher struct {
	valueFlags  []string
	flags       []string
	subs        []string
	subOperands map[string]int
	operands    int
}

// callOptions are the options whose value is a string that the program runs through a shell.
var callOptions = map[string][]string{
	"npx": {"-c", "--call"}, "npm": {"-c", "--call"}, "pnpm": {"-c", "--shell-mode"},
	"flock": {"-c", "--command"}, "runuser": {"-c", "--command"},
}

// MaxDepth bounds how many launchers, and how many shell strings, are followed one inside another.
const MaxDepth = 6

// launchers is the table of the programs that start a command (uv run, npx, watch, tmux
// new-session...). Only the command they start is judged, again as any command (wrappers,
// launchers, shells): a shell word further right is an argument of that command
// (`npx shfmt -ln bash -s`), not a launch. A launcher missing here is a shell launch the guard
// does not see: add it to this table. An option of a launcher that is in neither valueFlags nor
// flags is unknown: the word after it may be its value or the command, so both readings are
// judged and either one launching a shell refuses. The cost is a rare false refusal, such as
// `uv run --unknown-flag tool bash -c f` (the command `tool` has `bash -c` as arguments).
// Not seen, and stated as limits in the spec: a quoted one-word command (`uv run 'bash -c x'`, `xargs 'sh -c x'`),
// an interpreter that is not a shell (`python -c`, `node -e`), `make SHELL=…`, `bash <(…)`, `entr -s`,
// `tmux run-shell`, `env -a`, `time -f`, a launcher that is not in this table.
// The value options come from the `--help` of uv, npm and npx, pnpm, yarn, bun and bunx (tmux,
// watch, strace, make, screen from their manual); GNU parallel was not installed to check.
var launchers = map[string]launcher{
	"find": {},
	"uv": {
		subs: []string{"run", "tool"},
		valueFlags: []string{
			"--with", "-w", "--with-editable", "--with-requirements", "--python", "-p", "--project", "--directory", "--env-file",
			"--extra", "--no-extra", "--group", "--no-group", "--only-group", "--package", "--index", "--default-index",
			"--index-url", "-i", "--extra-index-url", "--find-links", "-f", "--index-strategy", "--keyring-provider",
			"--upgrade-package", "-P", "--upgrade-group", "--resolution", "--prerelease", "--fork-strategy", "--exclude-newer",
			"--exclude-newer-package", "--no-sources-package", "--reinstall-package", "--link-mode", "--config-setting", "-C",
			"--config-settings-package", "--no-build-isolation-package", "--no-build-package", "--no-binary-package",
			"--no-editable-package", "--cache-dir", "--refresh-package", "--color", "--allow-insecure-host", "--config-file",
			"--python-platform", "--constraints", "-c", "--build-constraints", "-b", "--overrides", "--torch-backend", "--from",
		},
		flags: []string{
			"--isolated", "--no-sync", "--locked", "--frozen", "--no-project", "--no-dev", "--offline", "-q", "--quiet", "-v",
			"--verbose", "-n", "--no-cache", "--active", "--all-extras", "--all-groups", "--no-env-file", "--module", "-m",
			"--script", "-s", "--no-config", "--no-progress", "--refresh", "--reinstall", "-U", "--upgrade", "--no-index",
		},
	},
	"uvx": {
		valueFlags: []string{
			"--from", "--with", "-w", "--with-editable", "--with-requirements", "--python", "-p", "--env-file", "--index-url", "-i",
			"--extra-index-url", "--find-links", "-f", "--constraints", "-c", "--overrides", "--cache-dir", "--color",
			"--project", "--directory", "--config-file", "--index", "--default-index",
		},
		flags: []string{"--isolated", "--refresh", "-q", "--quiet", "-v", "--verbose", "--offline", "--no-cache", "-n", "--no-config", "--no-progress"},
	},
	"pipx":   {subs: []string{"run"}, valueFlags: []string{"--spec", "--python", "--index-url", "--pip-args"}},
	"poetry": {subs: []string{"run"}, valueFlags: []string{"--directory", "-C", "--project", "-P"}},
	"pdm":    {subs: []string{"run"}, valueFlags: []string{"-p", "--project", "-f", "--from"}},
	"npx": {
		valueFlags: []string{
			"-p", "--package", "-w", "--workspace", "--registry", "--cache", "--prefix", "--loglevel", "--userconfig", "--globalconfig",
			"--otp", "--tag", "--scope", "--before", "--omit", "--include", "--node-options", "--call", "-c",
		},
		flags: []string{"-y", "--yes", "--no", "--no-install", "-q", "--quiet", "--silent", "--offline", "--prefer-offline", "--force", "--no-fund", "--no-audit"},
	},
	"npm": {
		subs: []string{"exec", "x"},
		valueFlags: []string{
			"-p", "--package", "-w", "--workspace", "--registry", "--cache", "--prefix", "--loglevel", "--userconfig", "--globalconfig",
			"--otp", "--tag", "--scope", "--before", "--omit", "--include", "--node-options", "--call", "-c",
		},
		flags: []string{"-y", "--yes", "--no", "--no-install", "-q", "--quiet", "--silent", "--offline", "--prefer-offline", "--force", "-ws", "--workspaces", "--include-workspace-root", "--no-fund", "--no-audit"},
	},
	"pnpm": {
		subs:       []string{"exec", "dlx"},
		valueFlags: []string{"--filter", "-F", "-C", "--dir", "--workspace-dir", "--reporter", "--loglevel", "--registry", "--store-dir", "--config", "--workspace-concurrency", "--package", "-p", "--shell-mode", "-c"},
		flags:      []string{"-r", "--recursive", "--silent", "-s", "--offline", "--prefer-offline", "--if-present", "--parallel", "--stream", "--no-bail", "-w", "--workspace-root", "--aggregate-output"},
	},
	"yarn": {
		subs:        []string{"exec", "dlx", "workspace"},
		subOperands: map[string]int{"workspace": 1},
		valueFlags: []string{
			"--cwd", "--cache-folder", "--global-folder", "--link-folder", "--modules-folder", "--mutex", "--network-concurrency",
			"--network-timeout", "--proxy", "--https-proxy", "--registry", "--otp", "--preferred-cache-folder", "--use-yarnrc", "-p", "--package",
		},
		flags: []string{"--json", "--silent", "-s", "--offline", "--prefer-offline", "--verbose", "--no-progress", "--non-interactive", "-q", "--quiet"},
	},
	"bun": {
		subs:       []string{"x"},
		valueFlags: []string{"--cwd", "-c", "--config", "--env-file", "--port", "-p", "--package", "--registry", "--ca", "--cafile", "--minimum-release-age", "--filter", "-F", "--inspect"},
		flags:      []string{"--bun", "--no-install", "--silent", "--verbose", "--trust", "--ignore-scripts", "-b"},
	},
	"bunx": {
		valueFlags: []string{"-p", "--package", "--cwd", "--env-file", "--registry", "--ca", "--cafile", "--minimum-release-age"},
		flags:      []string{"--bun", "--no-install", "--silent", "--verbose", "--trust", "--ignore-scripts"},
	},
	"watch": {
		valueFlags: []string{"-n", "--interval"},
		flags:      []string{"-d", "--differences", "-b", "--beep", "-c", "--color", "-C", "--no-color", "-e", "--errexit", "-g", "--chgexit", "-p", "--precise", "-t", "--no-title", "-w", "--no-wrap", "-x", "--exec", "-r", "--no-rerun"},
	},
	"parallel": {
		valueFlags: []string{
			"-j", "--jobs", "-P", "--max-procs", "-n", "--max-args", "-N", "-L", "--max-lines", "-S", "--sshlogin", "--sshloginfile", "-a",
			"--arg-file", "--delay", "--joblog", "--results", "--halt", "--timeout", "--retries", "--nice", "--workdir", "--wd", "--env",
			"-C", "--colsep", "-d", "--delimiter", "--tmpdir", "-I", "--replace", "--header", "--tagstring",
		},
		flags: []string{"--will-cite", "-i", "-k", "--keep-order", "--pipe", "-X", "-m", "-v", "--bar", "--dry-run", "--tag", "--line-buffer", "-u", "--ungroup", "--group", "-q", "--quote", "--citation", "-0", "--null", "--eta", "--progress", "--shuf", "--fg", "--bg", "--link", "--lb", "--shellquote", "--no-notice", "--silent"},
	},
	"entr":    {flags: []string{"-r", "-c", "-d", "-n", "-p", "-s", "-z", "-a"}},
	"direnv":  {subs: []string{"exec"}, operands: 1},
	"dotenv":  {valueFlags: []string{"-f", "-e"}},
	"nsenter": {valueFlags: []string{"-t", "--target", "-S", "-G", "-W", "--wd", "-N", "--net"}, flags: []string{"-m", "-u", "-i", "-n", "-p", "-C", "-U", "-T", "-a", "--all", "-r", "-F", "--preserve-credentials"}},
	"unshare": {flags: []string{"-r", "--map-root-user", "-m", "-u", "-i", "-n", "-p", "-U", "-C", "-T", "-f", "--fork", "--kill-child"}},
	"chroot":  {valueFlags: []string{"--userspec", "--groups"}, operands: 1},
	"runuser": {valueFlags: []string{"-u", "--user", "-g", "--group", "-G", "-s", "--shell", "-w", "--whitelist-environment"}, flags: []string{"-l", "-m", "-p", "--preserve-environment", "--login", "-P", "--pty"}},
	"strace":  {valueFlags: []string{"-e", "-o", "-p", "-s", "-u", "-E", "-b", "-P", "-I", "-O", "-S", "-a", "-X"}, flags: []string{"-Z", "-U", "-f", "-ff", "-c", "-C", "-d", "-D", "-i", "-k", "-n", "-q", "-qq", "-r", "-t", "-tt", "-ttt", "-T", "-v", "-w", "-x", "-xx", "-y", "-yy", "-z"}},
	"ltrace":  {valueFlags: []string{"-e", "-o", "-p", "-s", "-u", "-n", "-a", "-A", "-F", "-l", "-L", "-w"}, flags: []string{"-f", "-c", "-C", "-d", "-i", "-r", "-S", "-t", "-tt", "-ttt", "-T", "-x"}},
	"git":     {}, // only `bisect run <cmd>` and `submodule foreach <cmd>` start a command: see gitLaunched
	"tmux": {
		subs: []string{"new-session", "new", "new-window", "neww", "split-window", "splitw", "respawn-pane", "respawn-window"},
		// -l (a size for split-window), -S (a flag of new-window, a socket path before the subcommand) and -T are in
		// neither list: the table does not know what they take, so the unknown-option rule reads both ways.
		valueFlags: []string{"-c", "-n", "-s", "-t", "-x", "-y", "-e", "-F", "-f", "-L"},
		flags:      []string{"-d", "-A", "-D", "-P", "-X", "-E", "-b", "-h", "-v", "-Z", "-k", "-a", "-2", "-u", "-C"},
	},
	// -d -D -r -R -x take an optional session name, so they consume the next word: `screen -r sh` is a session.
	"screen": {valueFlags: []string{"-S", "-dmS", "-t", "-c", "-p", "-h", "-s", "-T", "-e", "-Logfile", "-d", "-D", "-r", "-R", "-x"}, flags: []string{"-m", "-U", "-A", "-O", "-l", "-L", "-ls", "-list", "-wipe", "-dm"}},
}

// ShellKind says which form of shell launch was found, so that the refusal can say what to do instead.
type ShellKind string

// The forms of shell launch the guard refuses.
const (
	KindString    ShellKind = "string"     // bash -c x, npx -c x, a shell run with -c or -s
	KindEval      ShellKind = "eval"       // eval "..."
	KindUser      ShellKind = "user"       // su -c, script -c, runuser -c
	KindSudoShell ShellKind = "sudo-shell" // sudo -s, sudo -i
	KindFlock     ShellKind = "flock"      // flock -c
	KindLoop      ShellKind = "loop"       // xargs sh -c, find -exec sh -c
	KindBare      ShellKind = "bare"       // a bare shell handed by a launcher (uv run bash)
	KindPipe      ShellKind = "pipe"       // curl ... | sh, bash < file, a here-document
)

// RunsShellString reports an invocation that makes a shell execute a string or a
// script it reads on its input: `eval`, a shell with -c or -s, a shell that a
// pipe, a redirection or a here-document feeds and that runs no script file, `su -c`,
// `npx -c`. It looks at the program of the invocation (after the wrappers) and, for a
// launcher of the table, at the command it starts, judged the same way (so
// `uv run -- uv run -- bash -c x` and `echo x | find . -exec bash ;` are found).
// What runs in another environment (`docker exec`, `kubectl exec`, `ssh`) and the words of
// any other program (`echo bash -c x`) are not.
func RunsShellString(inv Invocation) bool {
	_, found := ShellRefusal(inv)
	return found
}

// ShellRefusal is RunsShellString with the form of the launch it found.
// A string the parser read (StringRead) is not a refusal: its commands follow as invocations of their own.
func ShellRefusal(inv Invocation) (ShellKind, bool) {
	kind, found := refusal(inv, 0)
	if found && kind == KindString && inv.StringRead {
		return "", false
	}
	return kind, found
}

// ShellString is the index, in inv.Words, of the string that `-c` makes a shell run, when the
// invocation is a shell called directly with `-c` (glued options and `--` included); otherwise ok is false.
func ShellString(inv Invocation) (index int, ok bool) {
	if !isShell(inv.Name()) {
		return 0, false
	}
	skip := 0 // the words that name the options of the previous cluster
	for n := 1; n < len(inv.Words); n++ {
		arg := inv.Words[n]
		if skip > 0 {
			skip--
			continue
		}
		if arg == "--" || !strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "+") {
			return 0, false
		}
		if strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--") && strings.Contains(arg, "c") {
			n++
			if n < len(inv.Words) && inv.Words[n] == "--" {
				n++
			}
			return n, n < len(inv.Words)
		}
		skip = optionNames(arg)
	}
	return 0, false
}

func refusal(inv Invocation, depth int) (ShellKind, bool) {
	inv = inv.Unwrap()
	name := inv.Name()
	if name == "eval" {
		return KindEval, true
	}
	if slices.Contains(otherEnvironment, name) {
		return "", false
	}
	if isShell(name) {
		return shellKind(inv, depth)
	}
	if slices.Contains(stringRunners, name) && hasCommandOption(inv.Args()) {
		return KindUser, true
	}
	l, ok := launchers[name]
	if !ok {
		return "", false
	}
	if hasCallOption(name, l, inv.Words) {
		if name == "runuser" {
			return KindUser, true
		}
		return KindString, true
	}
	if depth == MaxDepth {
		return KindString, true // launchers nested too deep to follow: refuse rather than guess
	}
	for _, command := range launched(name, l, inv.Words) {
		// What a launcher starts reads what is fed to it, and a bare shell given by a launcher is a shell
		// that runs what it reads.
		if kind, found := refusal(Invocation{Words: command, Stdin: true}, depth+1); found {
			if name == "find" && (kind == KindString || kind == KindBare) {
				kind = KindLoop
			}
			return kind, true
		}
	}
	return "", false
}

// shellKind judges a shell: with -c or -s it runs a string; fed without a script it runs what it reads.
func shellKind(inv Invocation, depth int) (ShellKind, bool) {
	if readsAString(inv.Args(), false) {
		switch inv.Via {
		case "sudo":
			return KindSudoShell, true
		case "flock":
			return KindFlock, true
		case "xargs":
			return KindLoop, true
		}
		return KindString, true
	}
	if !readsAString(inv.Args(), inv.Stdin) {
		return "", false
	}
	if inv.Via == "xargs" {
		return KindLoop, true
	}
	if depth > 0 {
		return KindBare, true
	}
	return KindPipe, true
}

// hasCallOption reports an option of the launcher, before the command it starts, whose value is run
// through a shell (`npx -c "x"`, `npm exec --call=x`); the same option after the command belongs to the
// command. runuser takes its options after the user too (`runuser gate -s /bin/bash -c x`).
func hasCallOption(name string, l launcher, words []string) bool {
	calls := callOptions[name]
	rest := words[1:]
	for len(rest) > 0 {
		w := rest[0]
		if w == "--" {
			return false
		}
		if slices.Contains(calls, w) && len(rest) > 1 {
			return true // the string to run follows
		}
		for _, option := range calls {
			if strings.HasPrefix(option, "--") && strings.HasPrefix(w, option+"=") {
				return true
			}
		}
		next, command := l.step(rest)
		if command {
			if name != "runuser" {
				return false
			}
			next = rest[1:] // runuser: the user, then more options
		}
		rest = next
	}
	return false
}

// launched are the commands a launcher may start: after each -exec of find, after `bisect run` or
// `submodule foreach` of git, else wherever its options, subcommands and operands may end (see starts).
func launched(name string, l launcher, words []string) [][]string {
	if name == "find" {
		var commands [][]string
		for i, w := range words {
			if slices.Contains(findExec, w) {
				commands = append(commands, untilTerminator(words[i+1:]))
			}
		}
		return commands
	}
	if name == "git" {
		return gitLaunched(words[1:])
	}
	var commands [][]string
	for _, rest := range l.starts(words[1:]) {
		rest = rest[min(l.operands, len(rest)):]
		if name == "parallel" && (len(rest) == 0 || strings.HasPrefix(rest[0], ":::")) {
			if !informational(words) {
				commands = append(commands, []string{"sh"}) // GNU parallel without a command runs the lines it reads as commands
			}
			continue
		}
		commands = append(commands, rest)
	}
	return commands
}

// informational reports --version, --help, -h and --citation of parallel: they print and exit.
func informational(words []string) bool {
	return slices.ContainsFunc(words, func(w string) bool {
		return w == "--version" || w == "--help" || w == "-h" || w == "--citation"
	})
}

// gitLaunched is the command of `git bisect run <cmd>` and `git submodule foreach <cmd>`, after git's own
// options (`-C dir`, `-c k=v`); any other git command starts no command (`git log sh` is a ref).
func gitLaunched(rest []string) [][]string {
	rest = skipOptions(rest, wrapper{valueFlags: []string{"-C", "-c", "--git-dir", "--work-tree", "--namespace"}})
	switch word(rest, 0) {
	case "submodule":
		rest = skipOptions(rest[1:], wrapper{})
		if word(rest, 0) == "foreach" {
			return [][]string{skipOptions(rest[1:], wrapper{})}
		}
	case "bisect":
		if word(rest, 1) == "run" {
			return [][]string{rest[2:]}
		}
	}
	return nil
}

// starts are the places where the command of the launcher may start in rest. An option the table
// knows neither as a value option nor as a flag is read both ways, as a flag and as an option that
// takes the next word, so each unknown option doubles the readings.
func (l launcher) starts(rest []string) [][]string {
	for len(rest) > 0 {
		if rest[0] == "--" {
			return [][]string{rest[1:]}
		}
		next, command := l.step(rest)
		if command {
			return [][]string{rest}
		}
		if !l.known(rest[0]) {
			return append(l.starts(next), l.starts(rest[min(2, len(rest)):])...)
		}
		rest = next
	}
	return [][]string{rest}
}

// known reports an option of the table (a value option, a flag, a glued value), or a subcommand.
func (l launcher) known(w string) bool {
	return slices.Contains(l.subs, w) || slices.Contains(l.valueFlags, w) || slices.Contains(l.flags, w) ||
		strings.Contains(w, "=") || l.gluedValue(w)
}

// step goes over the word at the head of rest: a subcommand (with the words it keeps), an option (and its
// value), or tells that the word is the command.
func (l launcher) step(rest []string) (next []string, command bool) {
	w := rest[0]
	if slices.Contains(l.subs, w) {
		return rest[min(1+l.subOperands[w], len(rest)):], false
	}
	if !strings.HasPrefix(w, "-") || w == "-" || w == "--" {
		return rest, true
	}
	if slices.Contains(l.valueFlags, w) {
		return rest[min(2, len(rest)):], false
	}
	return rest[1:], false
}

// untilTerminator is the command of a find -exec without its terminator (`;`, `\;` or `+`).
func untilTerminator(words []string) []string {
	for i, w := range words {
		if w == ";" || w == "\\;" || w == "+" {
			return words[:i]
		}
	}
	return words
}

// gluedValue reports a short option written with its value (`-j4`, `-n1`).
func (l launcher) gluedValue(w string) bool {
	return !strings.HasPrefix(w, "--") && slices.Contains(l.valueFlags, w[:min(2, len(w))])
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

// word is words[i], or the empty string past the end: git's sub-command lines are short and often incomplete.
func word(words []string, i int) string {
	if i < len(words) {
		return words[i]
	}
	return ""
}
