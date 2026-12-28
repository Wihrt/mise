package github

import (
	"errors"
	"time"

	"github.com/Wihrt/mise/harness/internal/domain"
)

type checkRun struct {
	Name, Status, Conclusion string
	StartedAt                time.Time `json:"started_at"`
	App                      struct{ Slug string }
}

// checkRuns lists the check runs of a commit.
func (f *Forge) checkRuns(sha string) ([]checkRun, error) {
	return list[checkRun](f, repository+"/commits/"+sha+"/check-runs?", "--jq", ".check_runs")
}

// Checks implements app.Forge. A request without a run has no pipeline: no grace.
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

// waitChecks reads the runs of a commit until they have all ended; grace is how long it
// may stay without any run before it is said to have none.
func (f *Forge) waitChecks(sha string, grace time.Duration) (domain.Checks, error) {
	graceEnd, deadline := time.Now().Add(grace), time.Now().Add(f.timing.Timeout)
	for {
		runs, err := f.checkRuns(sha)
		if err != nil {
			return domain.ChecksFail, err
		}
		if len(runs) == 0 {
			if time.Now().After(graceEnd) {
				return domain.ChecksNone, nil
			}
		} else if verdict, done := conclude(runs); done {
			return verdict, nil
		}
		if time.Now().After(deadline) {
			return domain.ChecksFail, errors.New("pipelines still running at the timeout")
		}
		time.Sleep(f.timing.Interval)
	}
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
