// Command qg runs the quality gate (`qg run`) and its validations: the coverage, mutation and test gates, the
// criteria registry, the diagram, the rule changes, the lints, the local-file lookups and the summary of a check.
//
// Usage:
//
//	qg run --base <rev> [--repo <dir>]
//	qg gate <mutation|verdict|tests|coverage> ...
//	qg check summary ...
//	qg criteria [--repo <dir>] [--base <rev>]
//	qg diagram [--spec <spec.md>] --base <revision> [--repo <dir>]
//	qg rules --base <rev> [--head <rev>] [--repo <dir>]
//	qg lint <claude|unicode> [--root <dir>] [paths...]
//	qg local <forge|cas-reels|stack|tooling|dirty|tools|catalog> ...
//	qg version
//
// Configuration comes from the environment: HOME, CLAUDE_LOCAL_DIR (default <HOME>/.claude/local).
package main

import (
	"fmt"
	"io"
	"os"
	"strings"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, os.Getenv))
}

var usage = strings.Join([]string{
	"usage: qg run --base <rev> [--repo <dir>]",
	"       qg gate <mutation|verdict|tests|coverage> ...",
	"       qg check summary ...",
	"       qg criteria [--repo <dir>] [--base <rev>]",
	"       qg diagram [--spec <spec.md>] --base <revision> [--repo <dir>]",
	"       qg rules --base <rev> [--head <rev>] [--repo <dir>]",
	"       qg lint <claude|unicode> [--root <dir>] [paths...]",
	"       qg local <forge|cas-reels|stack|tooling|dirty|tools|catalog> ...",
	"       qg version",
}, "\n")

// version is the release the binary was built from; the release build sets it with -ldflags.
var version = "dev"

func run(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	if len(args) > 0 {
		switch args[0] {
		case "version":
			_, _ = fmt.Fprintln(stdout, version)
			return 0
		case "run":
			return runQuality(args[1:], stdout, stderr, getenv)
		case "gate":
			return runGate(args[1:], stdout, stderr, getenv)
		case "check":
			return runCheck(args[1:], stdout, stderr, getenv)
		case "local":
			return runLocal(args[1:], stdout, stderr, getenv)
		default:
			return runOnRepository(args[0], args[1:], stdout, stderr)
		}
	}
	return runUnknown(stderr)
}

// runOnRepository runs the commands that need no environment.
func runOnRepository(command string, args []string, stdout, stderr io.Writer) int {
	switch command {
	case "diagram":
		return runDiagram(args, stdout, stderr)
	case "criteria":
		return runCriteria(args, stdout, stderr)
	case "rules":
		return runRules(args, stdout)
	case "lint":
		return runLint(args, stdout, stderr)
	}
	return runUnknown(stderr)
}

// runUnknown answers a command line that names no command.
func runUnknown(stderr io.Writer) int {
	_, _ = fmt.Fprintln(stderr, usage)
	return 2
}
