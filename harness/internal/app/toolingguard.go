package app

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Wihrt/mise/harness/internal/domain"
)

// Auditor judges the tooling of the snapshot of a repository.
type Auditor interface {
	// Audit says whether the snapshot of the repository root, held in dir, passes, and the MISSING lines
	// when it does not. The snapshot is trusted by mise if and only if root is.
	Audit(root, dir string) (pass bool, missing []string, err error)
}

// Toplevel finds the repository a directory belongs to.
type Toplevel interface {
	Toplevel(dir string) (string, bool)
}

// IndexSnapshot exports what the git index of a repository holds to a directory
// the auditor can read; release removes it.
type IndexSnapshot interface {
	Snapshot(repo string) (dir string, release func(), err error)
}

// citedLines is how many MISSING lines a refusal quotes.
const citedLines = 3

// ToolingGuard refuses the commits of a repository that is not tooled, except
// the ones that equip or document it.
type ToolingGuard struct {
	parser  CommandParser
	repos   Toplevel
	index   IndexSnapshot
	files   Existence
	auditor Auditor
}

// NewToolingGuard builds the policy.
func NewToolingGuard(parser CommandParser, repos Toplevel, index IndexSnapshot, files Existence, auditor Auditor) *ToolingGuard {
	return &ToolingGuard{parser: parser, repos: repos, index: index, files: files, auditor: auditor}
}

// Evaluate implements Policy: every `git commit` of the call is judged on the
// repository it commits to, the directory a preceding `cd` leads to included;
// outside a git repository it passes; a repository without stack.toml is not
// declared: its commits pass with a hint, unless another one of the call is denied. A repository is audited once per call.
func (g *ToolingGuard) Evaluate(req domain.Request) domain.Decision {
	audits := map[string]audit{}
	var hint domain.Decision
	for _, c := range commitsOf(g.parser, req) {
		// A tooling or documentation commit passes whatever the audit says: do not audit for it.
		if msg, readable := domain.CommitMessage(c.inv); readable && domain.ToolingOrDocs(msg) {
			continue
		}
		root, ok := g.repos.Toplevel(c.dir)
		if !ok {
			continue
		}
		result, seen := audits[root]
		if !seen {
			result = g.audit(root)
			audits[root] = result
		}
		if !result.declared {
			hint = domain.Hinted("The repository " + root + " has no stack.toml: the tooling rule does not apply. To adopt it, use the repo-init skill.")
			continue
		}
		if d := judge(root, result, c.inv); d.Verdict != domain.Allow {
			return d
		}
	}
	if hint.Verdict == domain.Hint {
		return hint
	}
	return domain.Allowed()
}

// audit is the answer of the auditor for one repository: an audit that could
// not run counts as failing, with its error as the only missing line.
type audit struct {
	declared bool
	pass     bool
	missing  []string
}

// It judges the index (what the commit would hold), not the worktree; an error
// names the repository, never the directory of the snapshot.
func (g *ToolingGuard) audit(root string) audit {
	dir, release, err := g.index.Snapshot(root)
	if err != nil {
		return audit{declared: true, missing: []string{"ERROR: " + err.Error()}}
	}
	defer release()
	if !g.files.Exists(filepath.Join(dir, "stack.toml")) {
		return audit{}
	}
	pass, missing, err := g.auditor.Audit(root, dir)
	if err != nil {
		return audit{declared: true, missing: []string{"ERROR: " + strings.ReplaceAll(err.Error(), dir, root)}}
	}
	return audit{declared: true, pass: pass, missing: missing}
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
			"(no variable, backtick or command substitution; chore(tooling): … or docs: … while the repository is not tooled). " +
			"See `harness local tooling --repo " + root + "`.")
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
