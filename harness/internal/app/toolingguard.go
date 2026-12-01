package app

import (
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
// repository it commits to; outside a git repository it passes.
func (g *ToolingGuard) Evaluate(req domain.Request) domain.Decision {
	for _, inv := range gitCalls(g.parser, req, "commit") {
		root, ok := g.repos.Toplevel(gitDir(inv, req.Cwd))
		if !ok {
			continue
		}
		if d := g.commit(root, inv); d.Verdict != domain.Allow {
			return d
		}
	}
	return domain.Allowed()
}

// commit judges one `git commit` of the repository at root.
func (g *ToolingGuard) commit(root string, inv domain.Invocation) domain.Decision {
	pass, missing, err := g.auditor.Audit(root)
	if err != nil {
		return domain.Denied("Commits are blocked: the tooling of " + root + " cannot be judged: " + err.Error() +
			". Run `harness local tooling --repo " + root + "`.")
	}
	if pass {
		return domain.Allowed()
	}
	state := "The repository " + root + " is not tooled; " + cite(missing) + ". "
	message, ok := domain.CommitMessage(inv)
	if !ok {
		return domain.Denied(state + "This commit gives no message the hook can read: pass it with -m " +
			"(chore(tooling): … or docs: … while the repository is not tooled).")
	}
	if !domain.ToolingOrDocs(message) {
		return domain.Denied(state + "Only chore(tooling) and docs commits pass until `harness local tooling --repo " +
			root + "` is PASS.")
	}
	return domain.Allowed()
}

// cite quotes the first MISSING lines.
func cite(missing []string) string {
	shown := missing
	if len(shown) > citedLines {
		shown = shown[:citedLines]
	}
	text := strings.Join(shown, "; ")
	if rest := len(missing) - len(shown); rest > 0 {
		text += "; and " + strconv.Itoa(rest) + " more"
	}
	return text
}
