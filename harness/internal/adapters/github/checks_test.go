package github

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Wihrt/mise/harness/internal/domain"
)

const (
	green   = `{"name":"check","status":"completed","conclusion":"success"}`
	red     = `{"name":"lint","status":"completed","conclusion":"failure"}`
	running = `{"name":"check","status":"in_progress","conclusion":null}`

	noStatus = `{"state":"pending","total_count":0}`
	pending  = `{"state":"pending","total_count":1}`
	oneGreen = `{"state":"success","total_count":1}`
	failed   = `{"state":"failure","total_count":2}`
)

var statusPath = get("/commits/abc/status")

func runsPath(page string) string {
	return get("/commits/abc/check-runs?per_page=100&page=" + page + " --jq .check_runs")
}

func TestChecksReadsTheRunsOfTheHeadCommit(t *testing.T) {
	calls := fakeGh(t, say(pullJSON(2, "feat/a", nil), array(green), noStatus)...)
	got, err := newForge(t).Checks(2)
	if err != nil || got != domain.ChecksPass {
		t.Errorf("got %v, %v", got, err)
	}
	called(t, calls, get("/pulls/2"), runsPath("1"), statusPath)
}

func TestARedRunOnTheSecondPageFails(t *testing.T) {
	calls := fakeGh(t, say(array(slices.Repeat([]string{green}, 100)...), array(red), noStatus)...)
	got, err := newForge(t).CommitChecks("abc")
	if err != nil || got != domain.ChecksFail {
		t.Errorf("got %v, %v", got, err)
	}
	called(t, calls, runsPath("1"), runsPath("2"), statusPath)
}

func TestARunningCheckIsReadAgainUntilItEnds(t *testing.T) {
	calls := fakeGh(t, say(array(running), noStatus, array(running), noStatus, array(green), noStatus)...)
	got, err := newForge(t).CommitChecks("abc")
	if err != nil || got != domain.ChecksPass {
		t.Errorf("got %v, %v", got, err)
	}
	called(t, calls, runsPath("1"), statusPath, runsPath("1"), statusPath, runsPath("1"), statusPath)
}

func TestARequestWithoutARunHasNoChecksAtOnce(t *testing.T) {
	calls := fakeGh(t, say(pullJSON(2, "feat/a", nil), `[]`, noStatus)...)
	forge := NewForge(t.TempDir(), domain.Timing{Interval: time.Millisecond, Grace: time.Minute, Timeout: time.Minute})
	got, err := forge.Checks(2)
	if err != nil || got != domain.ChecksNone {
		t.Errorf("got %v, %v", got, err)
	}
	called(t, calls, get("/pulls/2"), runsPath("1"), statusPath)
}

func TestACommitWithoutARunIsGivenTheGraceToGetOne(t *testing.T) {
	fakeGh(t, say(`[]`, noStatus, array(green), noStatus)...)
	forge := NewForge(t.TempDir(), domain.Timing{Interval: time.Millisecond, Grace: time.Minute, Timeout: time.Minute})
	if got, err := forge.CommitChecks("abc"); err != nil || got != domain.ChecksPass {
		t.Errorf("got %v, %v", got, err)
	}
}

func TestACommitStillWithoutARunAfterTheGraceHasNoChecks(t *testing.T) {
	fakeGh(t, say(`[]`, noStatus)...)
	if got, err := newForge(t).CommitChecks("abc"); err != nil || got != domain.ChecksNone {
		t.Errorf("got %v, %v", got, err)
	}
}

func TestARunStillGoingAtTheTimeoutIsAnError(t *testing.T) {
	fakeGh(t, say(slices.Repeat([]string{array(running), noStatus}, 100)...)...)
	forge := NewForge(t.TempDir(), domain.Timing{Interval: time.Millisecond, Timeout: 30 * time.Millisecond})
	_, err := forge.CommitChecks("abc")
	if err == nil || !strings.Contains(err.Error(), "still running") {
		t.Errorf("err %v", err)
	}
}

// verdictOf reads the checks of a commit that answers these runs and statuses, one pair a read.
func verdictOf(t *testing.T, answers ...string) (domain.Checks, error) {
	t.Helper()
	fakeGh(t, say(answers...)...)
	return newForge(t).CommitChecks("abc")
}

func TestACommitStatusInFailureFails(t *testing.T) {
	if got, err := verdictOf(t, array(green), failed); err != nil || got != domain.ChecksFail {
		t.Errorf("got %v, %v", got, err)
	}
}

func TestAPendingCommitStatusIsReadAgainUntilItEnds(t *testing.T) {
	calls := fakeGh(t, say(`[]`, pending, `[]`, oneGreen)...)
	got, err := newForge(t).CommitChecks("abc")
	if err != nil || got != domain.ChecksPass {
		t.Errorf("got %v, %v", got, err)
	}
	called(t, calls, runsPath("1"), statusPath, runsPath("1"), statusPath)
}

func TestACommitWithoutAStatusIsNotPending(t *testing.T) {
	calls := fakeGh(t, say(array(green), noStatus)...)
	if got, err := newForge(t).CommitChecks("abc"); err != nil || got != domain.ChecksPass {
		t.Errorf("got %v, %v", got, err)
	}
	called(t, calls, runsPath("1"), statusPath)
}

func TestACommitStatusAloneIsAPipeline(t *testing.T) {
	if got, err := verdictOf(t, `[]`, oneGreen); err != nil || got != domain.ChecksPass {
		t.Errorf("got %v, %v", got, err)
	}
}

func TestUnreadableStatusesAreAnError(t *testing.T) {
	fakeGh(t, reply{out: `[]`}, reply{fail: "gh: Server Error (HTTP 502)\n"})
	if _, err := newForge(t).CommitChecks("abc"); err == nil || !strings.Contains(err.Error(), "HTTP 502") {
		t.Errorf("err %v", err)
	}
}

func TestAReplacedCancelledRunDoesNotFail(t *testing.T) {
	runs := array(
		`{"name":"check","status":"completed","conclusion":"cancelled","started_at":"2026-12-25T18:09:15Z","app":{"slug":"github-actions"}}`,
		`{"name":"check","status":"completed","conclusion":"success","started_at":"2026-12-25T18:12:44Z","app":{"slug":"github-actions"}}`,
	)
	if got, err := verdictOf(t, runs, noStatus); err != nil || got != domain.ChecksPass {
		t.Errorf("got %v, %v", got, err)
	}
}

// run is a completed run of a check, started at that minute.
func run(name, app, conclusion string, minute int) checkRun {
	r := checkRun{Name: name, Status: "completed", Conclusion: conclusion, StartedAt: time.Date(2026, 12, 25, 18, minute, 0, 0, time.UTC)}
	r.App.Slug = app
	return r
}

func TestCurrentDropsOnlyACancelledRunReplacedByALaterOne(t *testing.T) {
	cancelled, later := run("check", "actions", "cancelled", 9), run("check", "actions", "success", 12)
	for name, c := range map[string]struct{ runs, want []checkRun }{
		"replaced":            {[]checkRun{later, cancelled}, []checkRun{later}},
		"replaced by a red":   {[]checkRun{cancelled, run("check", "actions", "failure", 12)}, []checkRun{run("check", "actions", "failure", 12)}},
		"cancelled alone":     {[]checkRun{cancelled}, []checkRun{cancelled}},
		"cancelled last":      {[]checkRun{run("check", "actions", "cancelled", 13), later}, []checkRun{run("check", "actions", "cancelled", 13), later}},
		"started together":    {[]checkRun{run("check", "actions", "cancelled", 12), later}, []checkRun{run("check", "actions", "cancelled", 12), later}},
		"failure then green":  {[]checkRun{run("check", "actions", "failure", 9), later}, []checkRun{run("check", "actions", "failure", 9), later}},
		"another application": {[]checkRun{cancelled, run("check", "other", "success", 12)}, []checkRun{cancelled, run("check", "other", "success", 12)}},
		"another name":        {[]checkRun{cancelled, run("lint", "actions", "success", 12)}, []checkRun{cancelled, run("lint", "actions", "success", 12)}},
	} {
		if got := current(c.runs); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %+v, want %+v", name, got, c.want)
		}
	}
}

func TestSkippedAndNeutralRunsPass(t *testing.T) {
	got, done := conclude([]checkRun{run("a", "x", "skipped", 1), run("b", "x", "neutral", 1)})
	if !done || got != domain.ChecksPass {
		t.Errorf("got %v, %v", got, done)
	}
}
