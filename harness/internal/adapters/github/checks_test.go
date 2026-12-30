package github

import (
	"fmt"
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

var eventsPath = get("/actions/runs?head_sha=abc&per_page=100&page=1 --jq .workflow_runs")

// suiteRun is a check run of an application, in a check suite, started at that minute.
func suiteRun(conclusion string, suite, minute int) string {
	return fmt.Sprintf(`{"name":"check","status":"completed","conclusion":%q,"started_at":"2026-12-25T18:%02d:00Z",`+
		`"app":{"slug":"github-actions"},"check_suite":{"id":%d}}`, conclusion, minute, suite)
}

func workflowRunOf(suite int, event string) string {
	return fmt.Sprintf(`{"check_suite_id":%d,"event":%q}`, suite, event)
}

func TestACancelledRunIsReplacedOnlyByALaterOneOfItsEvent(t *testing.T) {
	runs := array(suiteRun("success", 2, 12), suiteRun("cancelled", 1, 9))
	for name, c := range map[string]struct {
		workflows string
		want      domain.Checks
	}{
		"same event":           {array(workflowRunOf(1, "pull_request"), workflowRunOf(2, "pull_request")), domain.ChecksPass},
		"another event":        {array(workflowRunOf(1, "pull_request"), workflowRunOf(2, "workflow_dispatch")), domain.ChecksFail},
		"without workflow run": {`[]`, domain.ChecksPass},
	} {
		t.Run(name, func(t *testing.T) {
			calls := fakeGh(t, say(runs, c.workflows, noStatus)...)
			if got, err := newForge(t).CommitChecks("abc"); err != nil || got != c.want {
				t.Errorf("got %v, %v", got, err)
			}
			called(t, calls, runsPath("1"), eventsPath, statusPath)
		})
	}
}

func TestEveryPageOfWorkflowRunsIsRead(t *testing.T) {
	first := slices.Repeat([]string{workflowRunOf(1, "pull_request")}, 100)
	fakeGh(t, say(array(suiteRun("success", 2, 12), suiteRun("cancelled", 1, 9)),
		array(first...), array(workflowRunOf(2, "workflow_dispatch")), noStatus)...)
	if got, err := newForge(t).CommitChecks("abc"); err != nil || got != domain.ChecksFail {
		t.Errorf("got %v, %v", got, err)
	}
}

func TestUnreadableWorkflowRunsAreAnError(t *testing.T) {
	fakeGh(t, reply{out: array(suiteRun("success", 2, 12), suiteRun("cancelled", 1, 9))},
		reply{fail: "gh: Server Error (HTTP 502)\n"}, reply{out: noStatus})
	got, err := newForge(t).CommitChecks("abc")
	if err == nil || !strings.Contains(err.Error(), "HTTP 502") || got != domain.ChecksFail {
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
