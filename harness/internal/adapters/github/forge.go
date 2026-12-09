// Package github drives the merge requests of a GitHub repository through the gh CLI.
package github

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Wihrt/mise/harness/internal/domain"
)

// Forge runs gh in the directory of a clone.
type Forge struct {
	dir    string
	timing domain.Timing
}

// NewForge builds the adapter.
func NewForge(dir string, timing domain.Timing) *Forge { return &Forge{dir: dir, timing: timing} }

// gh returns the trimmed standard output of a gh call; its error carries what gh wrote.
func (f *Forge) gh(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), f.timing.Timeout+time.Minute)
	defer cancel()
	// The subcommands are fixed by this package; references come from the command line of the user.
	cmd := exec.CommandContext(ctx, "gh", args...) //nolint:gosec // G204
	cmd.Dir = f.dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		return strings.TrimSpace(stdout.String()), fmt.Errorf("gh %s: %s: %w", args[0], firstLine(msg), err)
	}
	return strings.TrimSpace(stdout.String()), nil
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

const prFields = "number,url,headRefName,baseRefName,headRefOid,state,isDraft,mergedAt"

type pr struct {
	Number      int       `json:"number"`
	URL         string    `json:"url"`
	HeadRefName string    `json:"headRefName"`
	BaseRefName string    `json:"baseRefName"`
	HeadRefOid  string    `json:"headRefOid"`
	State       string    `json:"state"`
	IsDraft     bool      `json:"isDraft"`
	MergedAt    time.Time `json:"mergedAt"`

	IsCrossRepository bool `json:"isCrossRepository"`
}

func (p pr) domain() domain.PullRequest {
	return domain.PullRequest{
		Number: p.Number, URL: p.URL, Head: p.HeadRefName, Base: p.BaseRefName,
		SHA: p.HeadRefOid, State: strings.ToLower(p.State), Open: p.State == "OPEN", Draft: p.IsDraft, MergedAt: p.MergedAt,
	}
}

// Get implements app.Forge.
func (f *Forge) Get(ref string) (domain.PullRequest, error) {
	out, err := f.gh("pr", "view", ref, "--json", prFields)
	if err != nil {
		return domain.PullRequest{}, err
	}
	var p pr
	if err := json.Unmarshal([]byte(out), &p); err != nil {
		return domain.PullRequest{}, fmt.Errorf("decode gh pr view: %w", err)
	}
	return p.domain(), nil
}

// ByHead implements app.Forge.
func (f *Forge) ByHead(branch string) (domain.PullRequest, bool, error) {
	out, err := f.gh("pr", "list", "--head", branch, "--state", "open", "--json", prFields)
	if err != nil {
		return domain.PullRequest{}, false, err
	}
	var prs []pr
	if err := json.Unmarshal([]byte(out), &prs); err != nil {
		return domain.PullRequest{}, false, fmt.Errorf("decode gh pr list: %w", err)
	}
	if len(prs) == 0 {
		return domain.PullRequest{}, false, nil
	}
	return prs[0].domain(), true, nil
}

// ByBase implements app.Forge.
func (f *Forge) ByBase(branch string) ([]domain.PullRequest, error) {
	out, err := f.gh("pr", "list", "--base", branch, "--state", "open", "--json", prFields)
	if err != nil {
		return nil, err
	}
	var prs []pr
	if err := json.Unmarshal([]byte(out), &prs); err != nil {
		return nil, fmt.Errorf("decode gh pr list: %w", err)
	}
	res := make([]domain.PullRequest, len(prs))
	for i, p := range prs {
		res[i] = p.domain()
	}
	return res, nil
}

// WasHead implements app.Forge: the latest request of this repository, in any state, never a fork's.
func (f *Forge) WasHead(branch string) (domain.PullRequest, bool, error) {
	out, err := f.gh("pr", "list", "--head", branch, "--state", "all", "--limit", "1000", "--json", prFields+",isCrossRepository")
	if err != nil {
		return domain.PullRequest{}, false, err
	}
	var prs []pr
	if err := json.Unmarshal([]byte(out), &prs); err != nil {
		return domain.PullRequest{}, false, fmt.Errorf("decode gh pr list: %w", err)
	}
	var own []pr
	for _, p := range prs {
		if !p.IsCrossRepository {
			own = append(own, p)
		}
	}
	if len(own) == 0 {
		return domain.PullRequest{}, false, nil
	}
	latest := slices.MaxFunc(own, func(a, b pr) int { return cmp.Compare(a.Number, b.Number) })
	return latest.domain(), true, nil
}

// Default implements app.CleanupForge.
func (f *Forge) Default() (string, error) {
	return f.gh("repo", "view", "--json", "defaultBranchRef", "--jq", ".defaultBranchRef.name")
}

// Retarget implements app.Forge.
func (f *Forge) Retarget(number int, base string) error {
	_, err := f.gh("pr", "edit", strconv.Itoa(number), "--base", base)
	return err
}

// Checks implements app.Forge.
func (f *Forge) Checks(number int) (domain.Checks, error) {
	_, err := f.gh("pr", "checks", strconv.Itoa(number), "--watch", "--interval", strconv.Itoa(max(1, int(f.timing.Interval.Seconds()))))
	switch {
	case err == nil:
		return domain.ChecksPass, nil
	case strings.Contains(err.Error(), "no checks reported"):
		return domain.ChecksNone, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return domain.ChecksFail, nil
	}
	return domain.ChecksFail, err
}

// Merge implements app.Forge. After a change of base the forge computes
// mergeability in the background: wait for its answer before merging.
func (f *Forge) Merge(number int, sha string) error {
	n := strconv.Itoa(number)
	deadline := time.Now().Add(f.timing.Timeout)
	for {
		state, err := f.gh("pr", "view", n, "--json", "mergeable", "--jq", ".mergeable")
		if err != nil {
			return err
		}
		if state == "CONFLICTING" {
			return errors.New("conflicts with its base")
		}
		if state == "MERGEABLE" {
			break
		}
		if time.Now().After(deadline) {
			return errors.New("the forge never said whether it can be merged")
		}
		time.Sleep(f.timing.Interval)
	}
	if _, err := f.gh("pr", "merge", n, "--merge", "--match-head-commit", sha); err != nil {
		return err
	}
	state, err := f.gh("pr", "view", n, "--json", "state", "--jq", ".state")
	if err != nil {
		return err
	}
	if state != "MERGED" {
		return fmt.Errorf("still %s after the merge", strings.ToLower(state))
	}
	return nil
}

type checkRun struct {
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
}

// CommitChecks implements app.Forge.
func (f *Forge) CommitChecks(sha string) (domain.Checks, error) {
	start := time.Now()
	for {
		out, err := f.gh("api", "repos/{owner}/{repo}/commits/"+sha+"/check-runs", "--jq", ".check_runs")
		if err != nil {
			return domain.ChecksFail, err
		}
		var runs []checkRun
		if err := json.Unmarshal([]byte(out), &runs); err != nil {
			return domain.ChecksFail, fmt.Errorf("decode check runs: %w", err)
		}
		elapsed := time.Since(start)
		if len(runs) == 0 {
			if elapsed >= f.timing.Grace {
				return domain.ChecksNone, nil
			}
		} else if verdict, done := conclude(runs); done {
			return verdict, nil
		}
		if elapsed >= f.timing.Timeout {
			return domain.ChecksFail, errors.New("pipelines still running at the timeout")
		}
		time.Sleep(f.timing.Interval)
	}
}

// conclude gives the verdict of the runs once they have all ended.
func conclude(runs []checkRun) (domain.Checks, bool) {
	verdict := domain.ChecksPass
	for _, r := range runs {
		if r.Status != "completed" {
			return domain.ChecksFail, false
		}
		switch r.Conclusion {
		case "success", "skipped", "neutral":
		default:
			verdict = domain.ChecksFail
		}
	}
	return verdict, true
}
