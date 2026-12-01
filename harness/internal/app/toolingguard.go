package app

import (
	"path"
	"strconv"
	"strings"

	"github.com/Wihrt/mise/harness/internal/domain"
)

// Auditor judges the tooling of a repository.
type Auditor interface {
	// Audit says whether the repository passes, and the MISSING lines when it does not.
	Audit(repo string) (pass bool, missing []string, err error)
}

// Toplevel finds the repository a directory belongs to.
type Toplevel interface {
	Toplevel(dir string) (string, bool)
}

// citedLines is how many MISSING lines a refusal quotes.
const citedLines = 3

// ToolingGuard refuses the commits of a repository that is not tooled, except
// the ones that equip or document it.
type ToolingGuard struct {
	parser  CommandParser
	repos   Toplevel
	auditor Auditor
}

// NewToolingGuard builds the policy.
func NewToolingGuard(parser CommandParser, repos Toplevel, auditor Auditor) *ToolingGuard {
	return &ToolingGuard{parser: parser, repos: repos, auditor: auditor}
}

// Evaluate implements Policy: every `git commit` of the call is judged on the
// repository it commits to, the directory a preceding `cd` leads to included;
// outside a git repository it passes. A repository is audited once per call.
func (g *ToolingGuard) Evaluate(req domain.Request) domain.Decision {
	audits := map[string]audit{}
	for _, c := range g.commits(req) {
		root, ok := g.repos.Toplevel(c.dir)
		if !ok {
			continue
		}
		result, seen := audits[root]
		if !seen {
			result = g.audit(root)
			audits[root] = result
		}
		if d := judge(root, result, c.inv); d.Verdict != domain.Allow {
			return d
		}
	}
	return domain.Allowed()
}

// commit is a `git commit` of the call and the directory it works in.
type commit struct {
	inv domain.Invocation
	dir string
}

// commits are the `git commit` of a Bash call, in order, each with the
// directory it works in: the -C written before commit, from the directory the
// `cd` that precede it lead to. A `cd` to what a shell computes (a variable, a
// substitution) is not followed: the call's directory is judged.
func (g *ToolingGuard) commits(req domain.Request) []commit {
	if req.Tool != "Bash" {
		return nil
	}
	dir := req.Cwd
	var found []commit
	for _, inv := range g.parser.Parse(req.Command) {
		inv = inv.Unwrap()
		if inv.Name() == "cd" {
			dir = cdTarget(dir, req.Cwd, inv.Operands())
		}
		if gitSub(inv, "commit") {
			found = append(found, commit{inv: inv, dir: gitDir(inv, dir)})
		}
	}
	return found
}

// cdTarget is the directory after `cd operands` from dir; a target a shell has
// to compute, or no target, leaves the call's directory.
func cdTarget(dir, callDir string, operands []string) string {
	if len(operands) != 1 || strings.ContainsAny(operands[0], "$`~*?") {
		return callDir
	}
	if strings.HasPrefix(operands[0], "/") {
		return path.Clean(operands[0])
	}
	return path.Join(dir, operands[0])
}

// audit is the answer of the auditor for one repository: an audit that could
// not run counts as failing, with its error as the only missing line.
type audit struct {
	pass    bool
	missing []string
}

func (g *ToolingGuard) audit(root string) audit {
	pass, missing, err := g.auditor.Audit(root)
	if err != nil {
		return audit{missing: []string{"ERROR: " + err.Error()}}
	}
	return audit{pass: pass, missing: missing}
}

// judge decides one `git commit` of the repository at root from its audit.
func judge(root string, a audit, inv domain.Invocation) domain.Decision {
	if a.pass {
		return domain.Allowed()
	}
	state := "The repository " + root + " is not tooled; " + cite(a.missing) + ". "
	message, ok := domain.CommitMessage(inv)
	if !ok {
		return domain.Denied(state + "This commit gives no message the hook can read: pass plain text with -m " +
			"(no variable, backtick or command substitution; chore(tooling): … or docs: … while the repository is not tooled).")
	}
	if !domain.ToolingOrDocs(message) {
		return domain.Denied(state + "Only chore(tooling) and docs commits pass until `harness local tooling --repo " +
			root + "` is PASS.")
	}
	return domain.Allowed()
}

// cite quotes the first MISSING lines.
func cite(missing []string) string {
	shown := missing[:min(len(missing), citedLines)]
	text := strings.Join(shown, "; ")
	if rest := len(missing) - len(shown); rest > 0 {
		text += "; and " + strconv.Itoa(rest) + " more"
	}
	return text
}
