// Package github drives the merge requests of a GitHub repository through the REST API, with
// the gh CLI: a Claude Code cloud session refuses the GraphQL calls of its other subcommands.
package github

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Wihrt/mise/harness/internal/domain"
)

// repository is the path of the repository of the clone; gh fills the placeholders.
const repository = "repos/{owner}/{repo}"

// pageSize is the largest page GitHub serves.
const pageSize = 100

// Forge runs gh in the directory of a clone.
type Forge struct {
	dir    string
	timing domain.Timing
}

// NewForge builds the adapter.
func NewForge(dir string, timing domain.Timing) *Forge { return &Forge{dir: dir, timing: timing} }

// api returns the standard output of a `gh api` call; its error carries what gh wrote. The
// method is always given: gh makes a POST of a call with fields and none.
func (f *Forge) api(method, path string, args ...string) ([]byte, error) {
	// No call waits for anything: the waits are loops of this package.
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	// The paths are built by this package; references come from the command line of the user.
	cmd := exec.CommandContext(ctx, "gh", append([]string{"api", "-X", method, path}, args...)...) //nolint:gosec // G204
	cmd.Dir = f.dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		msg, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n")
		return nil, fmt.Errorf("gh api: %s: %w", msg, err)
	}
	return stdout.Bytes(), nil
}

// get decodes the answer of a GET call.
func (f *Forge) get(into any, path string, args ...string) error {
	out, err := f.api("GET", path, args...)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(out, into); err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}
	return nil
}

// list reads every page of a list; path ends where the page parameters go. Not
// `--paginate`, which may stop at the first page in a cloud session.
func list[T any](f *Forge, path string, args ...string) ([]T, error) {
	var all []T
	for page := 1; ; page++ {
		var got []T
		if err := f.get(&got, fmt.Sprintf("%sper_page=%d&page=%d", path, pageSize, page), args...); err != nil {
			return nil, err
		}
		all = append(all, got...)
		if len(got) < pageSize {
			return all, nil
		}
	}
}

type branch struct {
	Ref, Sha string
	// Repo stays empty when the repository of a fork was deleted.
	Repo struct {
		FullName string `json:"full_name"`
	}
}

type pull struct {
	Number    int
	HTMLURL   string `json:"html_url"`
	State     string
	Draft     bool
	MergedAt  time.Time `json:"merged_at"`
	Mergeable *bool     // nil in a list, and while GitHub computes it
	// MergeableState tells why a mergeable request may still be refused.
	MergeableState string `json:"mergeable_state"`
	Head, Base     branch
}

func (p pull) domain() domain.PullRequest {
	state := p.State
	if !p.MergedAt.IsZero() { // REST says closed for a merged request too
		state = "merged"
	}
	return domain.PullRequest{
		Number: p.Number, URL: p.HTMLURL, Head: p.Head.Ref, Base: p.Base.Ref,
		SHA: p.Head.Sha, State: state, Open: state == "open", Draft: p.Draft, MergedAt: p.MergedAt,
	}
}

func pullPath(number int) string { return repository + "/pulls/" + strconv.Itoa(number) }

func (f *Forge) read(number int) (pull, error) {
	var p pull
	err := f.get(&p, pullPath(number))
	return p, err
}

// pulls lists the pull requests a filter selects.
func (f *Forge) pulls(filter string) ([]pull, error) {
	return list[pull](f, repository+"/pulls?"+filter+"&")
}

// from lists the requests of this repository that come from a branch, never a fork's. GitHub
// ignores a head filter it does not understand and answers every request: check each branch.
func (f *Forge) from(state, head string) ([]domain.PullRequest, error) {
	all, err := f.pulls("state=" + state + "&head={owner}:" + url.QueryEscape(head))
	var own []domain.PullRequest
	for _, p := range all {
		if p.Head.Ref == head && p.Head.Repo.FullName == p.Base.Repo.FullName {
			own = append(own, p.domain())
		}
	}
	return own, err
}

// Get implements app.Forge: a number, the URL of a request of the repository, or a head
// branch: its open request, else its latest one, so that a merged branch is said to be.
func (f *Forge) Get(ref string) (domain.PullRequest, error) {
	if strings.Contains(ref, "://") {
		return f.byURL(ref)
	}
	if n, err := strconv.Atoi(ref); err == nil {
		p, err := f.read(n)
		return p.domain(), err
	}
	pr, found, err := f.ByHead(ref)
	if err == nil && !found {
		pr, found, err = f.WasHead(ref)
	}
	if err == nil && !found {
		err = fmt.Errorf("no pull request comes from %s", ref)
	}
	return pr, err
}

// byURL reads the request a URL names. The number alone would name another request when
// the URL is of another repository: compare what GitHub answers.
func (f *Forge) byURL(ref string) (domain.PullRequest, error) {
	before, tail, _ := strings.Cut(ref, "/pull/")
	digits := tail[:len(tail)-len(strings.TrimLeft(tail, "0123456789"))]
	n, _ := strconv.Atoi(digits) // without a number, #0, which GitHub does not have
	p, err := f.read(n)
	if err == nil && !strings.EqualFold(p.HTMLURL, before+"/pull/"+digits) {
		err = errors.New("not a pull request of this clone")
	}
	return p.domain(), err
}

// ByHead implements app.Forge.
func (f *Forge) ByHead(head string) (domain.PullRequest, bool, error) {
	prs, err := f.from("open", head)
	if err != nil || len(prs) == 0 {
		return domain.PullRequest{}, false, err
	}
	return prs[0], true, nil
}

// ByBase implements app.Forge. Forks included: the cleanup retargets their requests before
// it deletes their base branch, or GitHub closes them.
func (f *Forge) ByBase(base string) ([]domain.PullRequest, error) {
	all, err := f.pulls("state=open&base=" + url.QueryEscape(base))
	res := make([]domain.PullRequest, len(all))
	for i, p := range all {
		res[i] = p.domain()
	}
	return res, err
}

// WasHead implements app.Forge: the latest request of this repository, in any state, never a fork's.
func (f *Forge) WasHead(head string) (domain.PullRequest, bool, error) {
	prs, err := f.from("all", head)
	if err != nil || len(prs) == 0 {
		return domain.PullRequest{}, false, err
	}
	latest := slices.MaxFunc(prs, func(a, b domain.PullRequest) int { return cmp.Compare(a.Number, b.Number) })
	return latest, true, nil
}

// Default implements app.CleanupForge.
func (f *Forge) Default() (string, error) {
	var r struct {
		DefaultBranch string `json:"default_branch"`
	}
	err := f.get(&r, repository)
	return r.DefaultBranch, err
}

// Retarget implements app.Forge.
func (f *Forge) Retarget(number int, base string) error {
	_, err := f.api("PATCH", pullPath(number), "-f", "base="+base)
	return err
}

// refusal is why gh would not merge a request without --admin. REST leaves the rules of the
// branch to GitHub, which lets a token that may bypass them merge.
func (p pull) refusal() error {
	switch {
	case !*p.Mergeable:
		return errors.New("conflicts with its base")
	case p.MergeableState == "blocked":
		return errors.New("the base branch policy prohibits the merge")
	case p.MergeableState == "behind":
		return errors.New("the head branch is not up to date with the base branch")
	}
	return nil
}

// Merge implements app.Forge. After a change of base the forge computes
// mergeability in the background: wait for its answer before merging.
func (f *Forge) Merge(number int, sha string) error {
	deadline := time.Now().Add(f.timing.Timeout)
	for {
		p, err := f.read(number)
		if err != nil {
			return err
		}
		if p.Mergeable != nil {
			if err := p.refusal(); err != nil {
				return err
			}
			break
		}
		if time.Now().After(deadline) {
			return errors.New("the forge never said whether it can be merged")
		}
		time.Sleep(f.timing.Interval)
	}
	// GitHub refuses the merge when the head is no longer the commit that was checked.
	_, err := f.api("PUT", pullPath(number)+"/merge", "-f", "merge_method=merge", "-f", "sha="+sha)
	return err
}
