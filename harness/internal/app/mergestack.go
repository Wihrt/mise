package app

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/Wihrt/mise/harness/internal/domain"
)

// Forge is the merge request side of the repository host.
type Forge interface {
	// Get reads a request by number, URL or head branch.
	Get(ref string) (domain.PullRequest, error)
	// ByHead finds the open request that comes from a branch.
	ByHead(branch string) (domain.PullRequest, bool, error)
	// ByBase lists the open requests that target a branch.
	ByBase(branch string) ([]domain.PullRequest, error)
	// WasHead finds a request of the repository itself, in any state, that came from a branch.
	WasHead(branch string) (domain.PullRequest, bool, error)
	Retarget(number int, base string) error
	// Default is the default branch of the repository.
	Default() (string, error)
	// Checks waits for the pipelines of a request to end.
	Checks(number int) (domain.Checks, error)
	// Merge merges a request with a merge commit, only if its head is still sha.
	Merge(number int, sha string) error
	// CommitChecks waits for the pipelines of a commit of the target branch to end.
	CommitChecks(sha string) (domain.Checks, error)
}

// History reads the commits of the local clone.
type History interface {
	Fetch() error
	// Remote is the commit of a branch on the remote, after Fetch.
	Remote(branch string) (string, error)
	Tree(rev string) (string, error)
	IsAncestor(ancestor, descendant string) bool
	// ChangedFiles lists the files that differ between two commits.
	ChangedFiles(from, to string) ([]string, error)
}

// Validator runs a validation command on a commit, outside the working tree.
type Validator interface {
	Run(sha, command string) error
}

// Cleaner tidies the branches of a stack that was merged.
type Cleaner interface {
	Run(branches []string) bool
}

// MergeStack merges a stack of merge requests, bottom first, then proves that
// the target branch holds the code of the top of the stack and that it passes.
type MergeStack struct {
	forge     Forge
	history   History
	validator Validator
	cleaner   Cleaner
	out       io.Writer
}

// NewMergeStack builds the use case.
func NewMergeStack(forge Forge, history History, validator Validator, cleaner Cleaner, out io.Writer) *MergeStack {
	return &MergeStack{forge: forge, history: history, validator: validator, cleaner: cleaner, out: out}
}

// MergeOptions tunes one run.
type MergeOptions struct {
	Top      string // number, URL or branch of the top request
	DryRun   bool   // check, merge nothing
	Validate string // command run on the merged target branch when it has no pipeline
}

func (m *MergeStack) say(format string, args ...any) {
	_, _ = fmt.Fprintf(m.out, format+"\n", args...)
}

// Run reports whether the stack was merged and proven; it stops at the first doubt.
func (m *MergeStack) Run(opt MergeOptions) bool {
	target, stack, err := m.resolve(opt.Top)
	var merged alreadyMerged
	if errors.As(err, &merged) {
		m.say("ALREADY MERGED #%d", merged.number)
		m.say("PASS nothing to merge")
		return true
	}
	if err != nil {
		m.say("FAIL %v", err)
		return false
	}
	m.say("STACK %d: %s", len(stack), describe(stack))
	if !m.ready(target, stack) {
		m.say("FAIL nothing merged")
		return false
	}
	if opt.DryRun {
		m.say("READY")
		m.say("PASS nothing merged (dry run)")
		return true
	}
	if !m.merge(target, stack) {
		return false
	}
	if !m.prove(target, stack.Top(), opt.Validate) {
		return false
	}
	def, err := m.forge.Default()
	if err != nil {
		m.say("FAIL stack merged, cleanup incomplete: %v", err)
		return false
	}
	if target != def {
		m.say("PASS")
		return true
	}
	heads := make([]string, len(stack))
	for i, pr := range stack {
		heads[i] = pr.Head
	}
	if !m.cleaner.Run(heads) {
		m.say("FAIL stack merged, cleanup incomplete")
		return false
	}
	m.say("PASS")
	return true
}

// resolve walks down from the top request to the branch the stack lands on, refusing one that is, or was, the head of a request.
// alreadyMerged is the answer to a top request the forge has already merged.
type alreadyMerged struct{ number int }

func (alreadyMerged) Error() string { return "already merged" }

func (m *MergeStack) resolve(top string) (string, domain.Stack, error) {
	pr, err := m.forge.Get(top)
	if err != nil {
		return "", nil, fmt.Errorf("merge request %s: %w", top, err)
	}
	if !pr.MergedAt.IsZero() {
		return "", nil, alreadyMerged{pr.Number}
	}
	stack := domain.Stack{pr}
	seen := map[string]bool{pr.Head: true}
	for {
		below, found, err := m.forge.ByHead(pr.Base)
		if err != nil {
			return "", nil, fmt.Errorf("merge request of %s: %w", pr.Base, err)
		}
		if !found {
			break
		}
		if seen[below.Head] {
			return "", nil, fmt.Errorf("the merge requests form a loop at %s", below.Head)
		}
		seen[below.Head] = true
		stack = append(domain.Stack{below}, stack...)
		pr = below
	}
	target := pr.Base
	gone, found, err := m.forge.WasHead(target)
	if err != nil {
		return "", nil, fmt.Errorf("merge requests from %s: %w", target, err)
	}
	if found {
		return "", nil, fmt.Errorf("%s is the branch of #%d (%s); retarget #%d on the branch it should land on, then ask again", target, gone.Number, gone.State, pr.Number)
	}
	return target, stack, nil
}

func describe(stack domain.Stack) string {
	parts := make([]string, len(stack))
	for i, pr := range stack {
		parts[i] = fmt.Sprintf("#%d %s", pr.Number, pr.Head)
	}
	return strings.Join(parts, " -> ")
}

// ready checks everything that can be checked before the first merge, and
// names every obstacle rather than the first one.
func (m *MergeStack) ready(target string, stack domain.Stack) bool {
	if err := m.history.Fetch(); err != nil {
		m.say("FETCH FAILED %v", err)
		return false
	}
	base, err := m.history.Remote(target)
	if err != nil {
		m.say("FETCH FAILED %v", err)
		return false
	}
	ok := true
	below := base
	for _, pr := range stack {
		switch {
		case !pr.Open:
			m.say("NOT OPEN #%d", pr.Number)
			ok = false
		case pr.Draft:
			m.say("DRAFT #%d", pr.Number)
			ok = false
		case pr.Conflicts:
			m.say("CONFLICTS #%d", pr.Number)
			ok = false
		case pr.MergeStatus != "" && pr.MergeStatus != "mergeable":
			m.say("NOT MERGEABLE #%d: %s", pr.Number, pr.MergeStatus)
			ok = false
		}
		if !m.history.IsAncestor(below, pr.SHA) {
			if below == base {
				m.say("OUTDATED #%d: %s is not in %s; rebase the stack on %s, then ask again", pr.Number, target, pr.Head, target)
			} else {
				m.say("NOT STACKED #%d: %s does not contain the branch below it", pr.Number, pr.Head)
			}
			ok = false
		}
		below = pr.SHA
	}
	if !ok {
		return false
	}
	for _, pr := range stack {
		checks, err := m.forge.Checks(pr.Number)
		switch {
		case err != nil:
			m.say("CHECKS UNKNOWN #%d: %v", pr.Number, err)
			ok = false
		case checks == domain.ChecksFail:
			m.say("CHECKS FAIL #%d", pr.Number)
			ok = false
		}
	}
	return ok
}

// merge merges the requests bottom first and stops at the first that resists.
func (m *MergeStack) merge(target string, stack domain.Stack) bool {
	for i, pr := range stack {
		err := error(nil)
		if pr.Base != target {
			err = m.forge.Retarget(pr.Number, target)
		}
		if err == nil {
			err = m.forge.Merge(pr.Number, pr.SHA)
		}
		if err != nil {
			m.say("STOPPED #%d: %v", pr.Number, err)
			m.say("MERGED:%s", numbers(stack[:i]))
			m.say("REMAINING:%s", numbers(stack[i:]))
			m.say("FAIL stack partly merged")
			return false
		}
		m.say("MERGED #%d %s", pr.Number, pr.URL)
	}
	return true
}

func numbers(stack domain.Stack) string {
	if len(stack) == 0 {
		return " none"
	}
	var b strings.Builder
	for _, pr := range stack {
		_, _ = fmt.Fprintf(&b, " #%d", pr.Number)
	}
	return b.String()
}

// prove checks that the target branch is the code that was reviewed, and that it passes.
func (m *MergeStack) prove(target string, top domain.PullRequest, validate string) bool {
	if err := m.history.Fetch(); err != nil {
		m.say("FAIL stack merged, not proven: %v", err)
		return false
	}
	tip, err := m.history.Remote(target)
	if err != nil {
		m.say("FAIL stack merged, not proven: %v", err)
		return false
	}
	want, err1 := m.history.Tree(top.SHA)
	got, err2 := m.history.Tree(tip)
	if err1 != nil || err2 != nil {
		m.say("FAIL stack merged, not proven: cannot read the trees")
		return false
	}
	if want != got {
		files, _ := m.history.ChangedFiles(top.SHA, tip)
		m.say("TREE DIFFERS %s is not the code of #%d: %s", target, top.Number, strings.Join(files, " "))
		m.say("FAIL stack merged, %s differs from the top of the stack", target)
		return false
	}
	m.say("TREE IDENTICAL %s is the code of #%d", target, top.Number)

	checks, err := m.forge.CommitChecks(tip)
	switch {
	case err != nil:
		m.say("CHECKS UNKNOWN %s: %v", target, err)
		m.say("FAIL stack merged, %s not verified", target)
		return false
	case checks == domain.ChecksFail:
		m.say("CHECKS FAIL %s", target)
		m.say("FAIL stack merged, %s is red", target)
		return false
	case checks == domain.ChecksPass:
		m.say("CHECKS PASS %s", target)
	case validate == "":
		m.say("CHECKS NONE %s has no pipeline and no --validate command was given", target)
		m.say("FAIL stack merged, %s not verified", target)
		return false
	default:
		if err := m.validator.Run(tip, validate); err != nil {
			m.say("VALIDATION FAIL %s: %v", validate, err)
			m.say("FAIL stack merged, %s is red", target)
			return false
		}
		m.say("VALIDATION PASS %s", validate)
	}
	return true
}
