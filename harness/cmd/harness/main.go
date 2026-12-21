// Command harness runs the Claude Code hooks, the coverage gate and the local-file
// lookups of the harness, and merges stacks of merge requests.
//
// Usage:
//
//	harness hook <name> [argument]                             hook input on stdin
//	harness gate coverage ...
//	harness check <run|verify|summary> ...
//	harness lint <claude|unicode|barrier> [--root <dir>] [--policy <path>] [paths...]
//	harness local <forge|cas-reels|stack|tooling> ...
//	harness merge-stack [--dry-run] [--validate <command>] <top merge request>
//	harness guard --agent opencode
//	harness barrier policy --agent opencode [--policy <path>]
//	harness barrier run --agent opencode [--policy <path>] -- <command> [arguments...]
//	harness cleanup
//	harness version
//
// Configuration comes from the environment: HOME, KUBECONFIG,
// CLAUDE_CODE_SUBAGENT_MODEL, CLAUDE_AGENTS_DIR (default <HOME>/.claude/agents),
// CLAUDE_LOCAL_DIR (default <HOME>/.claude/local), and for merge-stack
// HARNESS_POLL_INTERVAL (15s), HARNESS_CHECKS_GRACE (60s) and
// HARNESS_CHECKS_TIMEOUT (30m), written as Go durations.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/Wihrt/mise/harness/internal/adapters/agentfile"
	"github.com/Wihrt/mise/harness/internal/adapters/claudecode"
	"github.com/Wihrt/mise/harness/internal/adapters/fsys"
	"github.com/Wihrt/mise/harness/internal/adapters/git"
	"github.com/Wihrt/mise/harness/internal/adapters/github"
	"github.com/Wihrt/mise/harness/internal/adapters/gitlab"
	"github.com/Wihrt/mise/harness/internal/adapters/kubeconfig"
	"github.com/Wihrt/mise/harness/internal/adapters/shell"
	"github.com/Wihrt/mise/harness/internal/app"
	"github.com/Wihrt/mise/harness/internal/app/local"
	"github.com/Wihrt/mise/harness/internal/domain"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, os.Getenv))
}

// policy builds the named hook; the composition root of the program.
func policy(name, arg string, getenv func(string) string) app.Policy {
	home := getenv("HOME")
	agents := getenv("CLAUDE_AGENTS_DIR")
	if agents == "" {
		agents = home + "/.claude/agents"
	}
	parser, repo := shell.NewParser(), git.NewRepo()
	switch name {
	case "require-worktree":
		return app.NewRequireWorktree(parser, repo, repo)
	case "never-merge":
		return app.NewNeverMerge(parser, repo)
	case "git-bypass-guard":
		return app.NewGitBypassGuard(parser)
	case "guard-subagent-model":
		return app.NewSubagentModel(agentfile.NewDir(agents), getenv("CLAUDE_CODE_SUBAGENT_MODEL"))
	case "search-hint":
		return app.NewSearchHint(parser, shell.NewPrograms())
	case "agent-guard":
		return app.NewAgentGuard(parser, arg)
	case "tooling-guard":
		return app.NewToolingGuard(parser, repo, git.NewIndexSnapshot(), snapshotAuditor{})
	case "shell-guard":
		return app.NewShellGuard(parser)
	case "config-guard":
		return app.NewConfigGuard()
	case "cluster-guard":
		return app.NewClusterGuard(parser, kubeconfig.NewFile(getenv("KUBECONFIG"), home))
	}
	return nil
}

// hookNames lists the hooks `harness hook` runs: those policy builds, and tooling-status.
var hookNames = []string{
	"require-worktree", "never-merge", "git-bypass-guard", "guard-subagent-model", "search-hint",
	"agent-guard", "tooling-guard", "shell-guard", "config-guard", "cluster-guard", "tooling-status",
}

var usage = strings.Join([]string{
	"usage: harness hook <name> [argument]",
	"       harness gate coverage ...",
	"       harness local <forge|cas-reels|stack|tooling> ...",
	"       harness check <run|verify|summary> ...",
	"       harness lint <claude|unicode|barrier> [--root <dir>] [--policy <path>] [paths...]",
	"       harness merge-stack [--dry-run] [--validate <command>] <top merge request>",
	"       harness diagram [--spec <spec.md>] --base <revision> [--repo <dir>]",
	"       harness criteria [--repo <dir>] [--base <rev>]",
	"       harness k8s pss [--level <level>] [<manifests>]",
	"       harness guard --agent opencode",
	"       harness barrier policy --agent opencode [--policy <path>]",
	"       harness barrier run --agent opencode [--policy <path>] -- <command> [arguments...]",
	"       harness cleanup",
	"       harness version",
}, "\n")

// version is the release the binary was built from; the release build sets it with -ldflags.
var version = "dev"

// duration reads a Go duration from the environment, or returns the default.
func duration(getenv func(string) string, name string, def time.Duration) time.Duration {
	if d, err := time.ParseDuration(getenv(name)); err == nil {
		return d
	}
	return def
}

// repoForge is the forge as the merge and the cleanup use it.
type repoForge interface {
	app.Forge
	app.CleanupForge
}

// newForge builds the adapter of the forge tool that serves the clone; a local-path origin has no
// forge host, so no tool: gh.
func newForge(tool, dir string, t domain.Timing) repoForge {
	if tool == "glab" {
		return gitlab.NewForge(dir, t)
	}
	return github.NewForge(dir, t)
}

// mergeStack runs the merge-stack command in the current directory.
func mergeStack(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	flags := flag.NewFlagSet("merge-stack", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dryRun := flags.Bool("dry-run", false, "check that the stack can be merged, merge nothing")
	validate := flags.String("validate", "", "command run on the merged default branch when it has no pipeline")
	if err := flags.Parse(args); err != nil || flags.NArg() != 1 {
		_, _ = fmt.Fprintln(stderr, usage)
		return 2
	}
	dir, err := os.Getwd()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "harness: %v\n", err)
		return 1
	}
	clone := git.NewClone(dir)
	tool, _, err := local.New(localDir(getenv), git.NewRunner(), fsys.New(), stdout).Tool(dir)
	if err != nil {
		_, _ = fmt.Fprintf(stdout, "FAIL %v\n", err)
		return 1
	}
	timing := domain.Timing{
		Interval: duration(getenv, "HARNESS_POLL_INTERVAL", 15*time.Second),
		Grace:    duration(getenv, "HARNESS_CHECKS_GRACE", time.Minute),
		Timeout:  duration(getenv, "HARNESS_CHECKS_TIMEOUT", 30*time.Minute),
	}
	forge := newForge(tool, dir, timing)
	opt := app.MergeOptions{Top: flags.Arg(0), DryRun: *dryRun, Validate: *validate}
	cleaner := app.NewCleanup(forge, git.NewWorkspace(dir), dir, stdout).WithoutVerdict()
	if app.NewMergeStack(forge, clone, clone, cleaner, stdout).Run(opt) {
		return 0
	}
	return 1
}

// cleanup runs the cleanup command in the current directory.
func cleanup(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	dir, err := os.Getwd()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "harness: %v\n", err)
		return 1
	}
	tool, _, err := local.New(localDir(getenv), git.NewRunner(), fsys.New(), stdout).Tool(dir)
	if err != nil {
		_, _ = fmt.Fprintf(stdout, "FAIL %v\n", err)
		return 1
	}
	timing := domain.Timing{Timeout: time.Minute}
	if app.NewCleanup(newForge(tool, dir, timing), git.NewWorkspace(dir), dir, stdout).Run(args) {
		return 0
	}
	return 1
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer, getenv func(string) string) int {
	if len(args) > 0 && args[0] == "version" {
		_, _ = fmt.Fprintln(stdout, version)
		return 0
	}
	if len(args) > 0 && args[0] == "gate" {
		return runGate(args[1:], stdout, stderr, getenv)
	}
	if len(args) > 0 && args[0] == "check" {
		return runCheck(args[1:], stdout, stderr, getenv)
	}
	if len(args) > 0 && args[0] == "diagram" {
		return runDiagram(args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "criteria" {
		return runCriteria(args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "k8s" {
		return runK8s(args[1:], stdin, stdout, stderr)
	}
	if len(args) > 0 && args[0] == "guard" {
		return runGuard(args[1:], stdin, stdout, stderr, getenv)
	}
	if len(args) > 0 && args[0] == "barrier" {
		return runBarrier(args[1:], stdout, stderr, getenv)
	}
	if len(args) > 0 && args[0] == "lint" {
		return runLint(args[1:], stdout, stderr, getenv)
	}
	if len(args) > 0 && args[0] == "local" {
		return runLocal(args[1:], stdout, stderr, getenv)
	}
	if len(args) > 0 && args[0] == "merge-stack" {
		return mergeStack(args[1:], stdout, stderr, getenv)
	}
	if len(args) > 0 && args[0] == "cleanup" {
		return cleanup(args[1:], stdout, stderr, getenv)
	}
	if len(args) < 2 || args[0] != "hook" {
		_, _ = fmt.Fprintln(stderr, usage)
		return 2
	}
	if args[1] == "tooling-status" {
		return toolingStatus(stdin, stdout, stderr)
	}
	arg := ""
	if len(args) > 2 {
		arg = args[2]
	}
	p := policy(args[1], arg, getenv)
	if p == nil {
		_, _ = fmt.Fprintf(stderr, "harness: unknown hook %q\n", args[1])
		return 2
	}
	req, err := claudecode.Read(stdin)
	if err != nil {
		// An input the hook cannot read is not a tool call to judge: let Claude Code decide.
		_, _ = fmt.Fprintf(stderr, "harness: %v\n", err)
		return 0
	}
	if err := claudecode.Write(stdout, p.Evaluate(req)); err != nil {
		_, _ = fmt.Fprintf(stderr, "harness: %v\n", err)
		return 1
	}
	return 0
}
