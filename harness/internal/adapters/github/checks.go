package github

import (
	"errors"
	"slices"
	"time"

	"github.com/Wihrt/mise/harness/internal/domain"
)

type checkRun struct {
	Name, Status, Conclusion string
	StartedAt                time.Time `json:"started_at"`
	App                      struct{ Slug string }
	CheckSuite               struct{ ID int64 } `json:"check_suite"`
	// Event is the one of the workflow run of the suite, empty without one; known only
	// when a run of the commit is cancelled.
	Event string `json:"-"`
}

func cancelled(r checkRun) bool { return r.Conclusion == "cancelled" }

// checkRuns lists the check runs of a commit, with their events when current needs them.
func (f *Forge) checkRuns(sha string) ([]checkRun, error) {
	runs, err := list[checkRun](f, repository+"/commits/"+sha+"/check-runs?", "--jq", ".check_runs")
	if err != nil || !slices.ContainsFunc(runs, cancelled) {
		return runs, err
	}
	events, err := f.events(sha)
	for i := range runs {
		runs[i].Event = events[runs[i].CheckSuite.ID]
	}
	return runs, err
}

// events is the event of each check suite a workflow run of a commit has. GitHub only
// matches a full sha.
func (f *Forge) events(sha string) (map[int64]string, error) {
	workflows, err := list[struct {
		CheckSuiteID int64 `json:"check_suite_id"`
		Event        string
	}](f, repository+"/actions/runs?head_sha="+sha+"&", "--jq", ".workflow_runs")
	events := make(map[int64]string, len(workflows))
	for _, w := range workflows {
		events[w.CheckSuiteID] = w.Event
	}
	return events, err
}

// statuses is what GitHub combines the commit statuses of a commit into, and how many there
// are: without any, the state says pending.
func (f *Forge) statuses(sha string) (state string, total int, err error) {
	var s struct {
		State      string
		TotalCount int `json:"total_count"`
	}
	err = f.get(&s, repository+"/commits/"+sha+"/status")
	return s.State, s.TotalCount, err
}

// Checks implements app.Forge. A request without a run nor a status has no pipeline: no grace.
func (f *Forge) Checks(number int) (domain.Checks, error) {
	p, err := f.read(number)
	if err != nil {
		return domain.ChecksFail, err
	}
	return f.waitChecks(p.Head.Sha, 0)
}

// CommitChecks implements app.Forge.
func (f *Forge) CommitChecks(sha string) (domain.Checks, error) {
	return f.waitChecks(sha, f.timing.Grace)
}

// waitChecks reads a commit until its runs and statuses have all ended; grace is how long
// it may stay without any of them before it is said to have none.
func (f *Forge) waitChecks(sha string, grace time.Duration) (domain.Checks, error) {
	graceEnd, deadline := time.Now().Add(grace), time.Now().Add(f.timing.Timeout)
	for {
		verdict, found, done, err := f.readChecks(sha)
		if err != nil {
			return domain.ChecksFail, err
		}
		if !found {
			if time.Now().After(graceEnd) {
				return domain.ChecksNone, nil
			}
		} else if done {
			return verdict, nil
		}
		if time.Now().After(deadline) {
			return domain.ChecksFail, errors.New("pipelines still running at the timeout")
		}
		time.Sleep(f.timing.Interval)
	}
}

// readChecks reads once what a commit carries: found tells whether it has a run or a
// status, done whether they have all ended.
func (f *Forge) readChecks(sha string) (verdict domain.Checks, found, done bool, err error) {
	runs, err := f.checkRuns(sha)
	if err != nil {
		return domain.ChecksFail, false, false, err
	}
	state, total, err := f.statuses(sha)
	if err != nil {
		return domain.ChecksFail, false, false, err
	}
	verdict, done = conclude(current(runs))
	if total > 0 {
		switch state {
		case "failure": // an error status is combined into it
			verdict = domain.ChecksFail
		case "pending":
			done = false
		}
	}
	return verdict, len(runs) > 0 || total > 0, done, nil
}

// current sets aside a cancelled run that a later one of the same check and event replaces:
// another event may run only part of the job. Never a failed one: two workflows may name a
// job alike, and the green one would hide the red one.
func current(runs []checkRun) []checkRun {
	var kept []checkRun
	for _, r := range runs {
		replaced := func(o checkRun) bool {
			return o.Name == r.Name && o.App.Slug == r.App.Slug && o.Event == r.Event && o.StartedAt.After(r.StartedAt)
		}
		if !cancelled(r) || !slices.ContainsFunc(runs, replaced) {
			kept = append(kept, r)
		}
	}
	return kept
}

// conclude gives the verdict of the runs once they have all ended.
func conclude(runs []checkRun) (verdict domain.Checks, done bool) {
	verdict = domain.ChecksPass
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
