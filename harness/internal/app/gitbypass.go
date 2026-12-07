package app

import (
	"regexp"
	"slices"
	"strings"

	"github.com/Wihrt/mise/harness/internal/domain"
)

// GitBypassGuard refuses the ways to skip git hooks: --no-verify, a hooks path
// or an include set by configuration, an environment variable that disables
// the hooks, an alias that hides one of them, and `prek uninstall`.
type GitBypassGuard struct {
	parser CommandParser
}

// NewGitBypassGuard builds the policy.
func NewGitBypassGuard(parser CommandParser) *GitBypassGuard {
	return &GitBypassGuard{parser: parser}
}

var (
	// hookSubs are the subcommands that run hooks and accept --no-verify.
	hookSubs = []string{"commit", "push", "merge", "am", "rebase"}
	// bypassEnv are the variables that disable or redirect the hooks.
	bypassEnv = []string{"GIT_CONFIG_COUNT", "GIT_CONFIG_PARAMETERS", "SKIP", "HUSKY", "PRE_COMMIT_ALLOW_NO_CONFIG"}
	// configReads are the options of `git config` that only read.
	configReads = []string{"--get", "--get-all", "-l", "--list"}

	shortGroup = regexp.MustCompile(`^-[A-Za-z]+$`)
)

// Evaluate implements Policy.
func (g *GitBypassGuard) Evaluate(req domain.Request) domain.Decision {
	if req.Tool != "Bash" {
		return domain.Allowed()
	}
	for _, raw := range g.parser.Parse(req.Command) {
		if form := bypass(raw); form != "" {
			return domain.Denied("Bypassing git hooks is refused (" + form + "): fix what the hook reports, or ask the user to run the command.")
		}
	}
	return domain.Allowed()
}

// bypass names the bypass form an invocation uses, or "" when it uses none.
func bypass(raw domain.Invocation) string {
	inv := raw.Unwrap()
	switch inv.Name() {
	case "prek":
		if ops := inv.Operands(); len(ops) > 0 && ops[0] == "uninstall" {
			return "prek uninstall"
		}
	case "git":
		for _, a := range raw.Assignments() {
			name, _, _ := strings.Cut(a, "=")
			if slices.Contains(bypassEnv, name) {
				return name
			}
		}
		for _, c := range inv.FlagValues("-c") {
			key, value, _ := strings.Cut(c, "=")
			if form := configBypass(key, value); form != "" {
				return form
			}
		}
		sub, rest := gitSubAndRest(inv)
		switch {
		case sub == "config" && !slices.ContainsFunc(rest, func(a string) bool { return slices.Contains(configReads, a) }):
			ops := domain.Invocation{Words: append([]string{"git"}, rest...)}.Operands()
			if len(ops) > 0 {
				return configBypass(ops[0], strings.Join(ops[1:], " "))
			}
		case slices.Contains(hookSubs, sub) && slices.Contains(rest, "--no-verify"):
			return "--no-verify"
		case sub == "commit" && shortNoVerify(rest):
			return "-n"
		}
	}
	return ""
}

// gitSubAndRest splits the arguments of git at its subcommand, past the global options.
func gitSubAndRest(inv domain.Invocation) (string, []string) {
	args := inv.Args()
	for n := 0; n < len(args); n++ {
		switch a := args[n]; {
		case slices.Contains(gitFlags, a):
			n++
		case !strings.HasPrefix(a, "-"):
			return a, args[n+1:]
		}
	}
	return "", nil
}

// configBypass names the form of a configuration entry that disables hooks.
func configBypass(key, value string) string {
	lower := strings.ToLower(key)
	switch {
	case lower == "core.hookspath":
		return "core.hooksPath"
	case lower == "include.path":
		return "include.path"
	case strings.HasPrefix(lower, "includeif.") && strings.HasSuffix(lower, ".path"):
		return "includeIf"
	case strings.HasPrefix(lower, "alias.") && (strings.Contains(value, "--no-verify") || strings.HasPrefix(value, "commit") && strings.Contains(value, " -n")):
		return "alias"
	}
	return ""
}

// shortNoVerify reports a -n among the short flags of git commit, grouped or
// not, skipping the value of the options that take one (`-m -n`).
func shortNoVerify(args []string) bool {
	for n := 0; n < len(args); n++ {
		if !shortGroup.MatchString(args[n]) {
			continue
		}
		letters := args[n][1:]
		for j, r := range letters {
			if r == 'n' {
				return true
			}
			if strings.ContainsRune("mFcCt", r) {
				if j == len(letters)-1 {
					n++
				}
				break
			}
		}
	}
	return false
}
