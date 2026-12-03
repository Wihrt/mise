package app

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/Wihrt/mise/harness/internal/domain"
)

// Branches names the branches of the repository in a directory; "" when unknown.
type Branches interface {
	Exists(dir string) bool
	Default(dir string) string
	Current(dir string) string
}

// NeverMerge refuses merges, pushes to the default branch and force pushes
// without a lease. The one way to merge is `harness merge-stack`, which it
// hands to the user: their go is the authorisation, for that stack only.
type NeverMerge struct {
	parser   CommandParser
	branches Branches
}

// NewNeverMerge builds the policy.
func NewNeverMerge(parser CommandParser, branches Branches) *NeverMerge {
	return &NeverMerge{parser: parser, branches: branches}
}

var (
	forgeFlags = []string{"-R", "--repo"}
	shortForce = regexp.MustCompile(`^-[A-Za-z]*f[A-Za-z]*$`)

	// apiFlags are the options of `gh api` and `glab api` that take a value.
	apiFlags = []string{"-X", "--method", "-f", "-F", "--raw-field", "--field", "-H", "--header", "--hostname", "--input", "-q", "--jq", "-t", "--template", "-p", "--preview", "--cache", "-R", "--repo"}

	glabMergePath = regexp.MustCompile(`(^|/)merge_requests/[^/]+/merge$`)
	ghMergePath   = regexp.MustCompile(`(^|/)pulls/[^/]+/merge$`)

	ghMergeMutation   = regexp.MustCompile(`\b(mergePullRequest|enablePullRequestAutoMerge)\b`)
	glabMergeMutation = regexp.MustCompile(`\bmergeRequestAccept\b`)
)

// Evaluate implements Policy.
func (p *NeverMerge) Evaluate(req domain.Request) domain.Decision {
	if req.Tool != "Bash" {
		return domain.Allowed()
	}
	for _, inv := range p.parser.Parse(req.Command) {
		inv = inv.Unwrap()
		var d domain.Decision
		switch path.Base(inv.Name()) {
		case "harness":
			d = mergeStack(inv)
		case "glab":
			const reason = "glab mr merge is blocked. Stop at a green pipeline and hand over the MR link; when the user asks for the merge, run `harness merge-stack <top MR>`."
			d = forgeMerge(inv, "mr", reason)
			if d.Verdict == domain.Allow {
				d = forgeAPI(inv, glabMergePath, glabMergeMutation, reason)
			}
		case "gh":
			const reason = "gh pr merge is blocked. Stop at a green pipeline and hand over the PR link; when the user asks for the merge, run `harness merge-stack <top PR>`."
			d = forgeMerge(inv, "pr", reason)
			if d.Verdict == domain.Allow {
				d = forgeAPI(inv, ghMergePath, ghMergeMutation, reason)
			}
		case "git":
			d = p.git(inv, req.Cwd)
		}
		if d.Verdict != domain.Allow {
			return d
		}
	}
	return domain.Allowed()
}

// mergeStack asks the user before a stack is merged; a dry run merges nothing.
func mergeStack(inv domain.Invocation) domain.Decision {
	ops := inv.Operands("--validate", "-validate")
	if len(ops) == 0 || ops[0] != "merge-stack" || inv.WantsHelp() || inv.HasArg("--dry-run", "-dry-run") {
		return domain.Allowed()
	}
	target := "this merge request"
	if len(ops) > 1 {
		target = ops[1]
	}
	return domain.Asked("Merge " + target + " and every merge request below it into the default branch? Your go covers this stack only.")
}

func forgeMerge(inv domain.Invocation, noun, reason string) domain.Decision {
	ops := inv.Operands(forgeFlags...)
	if len(ops) >= 2 && ops[0] == noun && ops[1] == "merge" && !inv.WantsHelp() {
		return domain.Denied(reason)
	}
	return domain.Allowed()
}

// forgeAPI refuses `gh api` / `glab api` calls to a merge endpoint, unless the
// method is an explicit GET, and GraphQL calls whose inline query runs a merge
// mutation of the forge.
func forgeAPI(inv domain.Invocation, restPath, mutation *regexp.Regexp, reason string) domain.Decision {
	ops := inv.Operands(apiFlags...)
	if len(ops) < 2 || ops[0] != "api" || inv.WantsHelp() {
		return domain.Allowed()
	}
	if ops[1] == "graphql" {
		for _, f := range inv.FlagValues("-f", "-F", "--field", "--raw-field") {
			if q, ok := strings.CutPrefix(f, "query="); ok && mutation.MatchString(q) {
				return domain.Denied(reason)
			}
		}
		return domain.Allowed()
	}
	endpoint, _, _ := strings.Cut(ops[1], "?")
	if !restPath.MatchString(endpoint) {
		return domain.Allowed()
	}
	methods := inv.FlagValues("-X", "--method")
	if len(methods) > 0 && !slices.ContainsFunc(methods, func(m string) bool { return !strings.EqualFold(m, "GET") }) {
		return domain.Allowed()
	}
	return domain.Denied(reason)
}

func (p *NeverMerge) git(inv domain.Invocation, cwd string) domain.Decision {
	ops := inv.Operands(gitFlags...)
	if len(ops) == 0 {
		return domain.Allowed()
	}
	dir := gitDir(inv, cwd)
	switch ops[0] {
	case "push":
		if forces(inv) {
			return domain.Denied("Force pushes are blocked. Use git push --force-with-lease instead.")
		}
		if !p.branches.Exists(dir) {
			return domain.Allowed()
		}
		def := p.branches.Default(dir)
		if def == "" {
			return domain.Allowed()
		}
		targets := ops[1:]
		onDefault := p.branches.Current(dir) == def && len(targets) <= 1
		if onDefault || pushesTo(targets, def) {
			return domain.Denied("Pushing to the default branch (" + def + ") is blocked. Push a branch and go through a merge request.")
		}
	case "merge":
		if !p.branches.Exists(dir) {
			return domain.Allowed()
		}
		cur, def := p.branches.Current(dir), p.branches.Default(dir)
		if cur != "" && cur == def {
			return domain.Denied("git merge on the default branch (" + def + ") is blocked. Work on a branch and go through a merge request.")
		}
	}
	return domain.Allowed()
}

// forces reports a force push that carries no lease.
func forces(inv domain.Invocation) bool {
	force, lease := false, false
	for _, a := range inv.Args() {
		if a == "--force" || shortForce.MatchString(a) {
			force = true
		}
		if strings.HasPrefix(a, "--force-with-lease") {
			lease = true
		}
	}
	return force && !lease
}

// pushesTo reports whether one of the refspecs writes the branch.
func pushesTo(refspecs []string, branch string) bool {
	for _, r := range refspecs {
		dst := strings.TrimPrefix(r, "+")
		if src, d, ok := strings.Cut(r, ":"); ok {
			if strings.Contains(d, ":") || strings.Contains(src, ":") {
				continue
			}
			dst = d
		}
		if strings.TrimPrefix(dst, "refs/heads/") == branch {
			return true
		}
	}
	return false
}
