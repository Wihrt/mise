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
)

func runsPath(page string) string {
	return get("/commits/abc/check-runs?per_page=100&page=" + page + " --jq .check_runs")
}

func TestChecksReadsTheRunsOfTheHeadCommit(t *testing.T) {
	calls := fakeGh(t, say(pullJSON(2, "feat/a", nil), array(green))...)
	got, err := newForge(t).Checks(2)
	if err != nil || got != domain.ChecksPass {
		t.Errorf("got %v, %v", got, err)
	}
	called(t, calls, get("/pulls/2"), runsPath("1"))
}

func TestARedRunOnTheSecondPageFails(t *testing.T) {
	calls := fakeGh(t, say(array(slices.Repeat([]string{green}, 100)...), array(red))...)
	got, err := newForge(t).CommitChecks("abc")
	if err != nil || got != domain.ChecksFail {
		t.Errorf("got %v, %v", got, err)
	}
	called(t, calls, runsPath("1"), runsPath("2"))
}

func TestARunningCheckIsReadAgainUntilItEnds(t *testing.T) {
	calls := fakeGh(t, say(array(running), array(running), array(green))...)
	got, err := newForge(t).CommitChecks("abc")
	if err != nil || got != domain.ChecksPass {
		t.Errorf("got %v, %v", got, err)
	}
	called(t, calls, runsPath("1"), runsPath("1"), runsPath("1"))
}

func TestARequestWithoutARunHasNoChecksAtOnce(t *testing.T) {
	calls := fakeGh(t, say(pullJSON(2, "feat/a", nil), `[]`)...)
	forge := NewForge(t.TempDir(), domain.Timing{Interval: time.Millisecond, Grace: time.Minute, Timeout: time.Minute})
	got, err := forge.Checks(2)
	if err != nil || got != domain.ChecksNone {
		t.Errorf("got %v, %v", got, err)
	}
	called(t, calls, get("/pulls/2"), runsPath("1"))
}

func TestACommitWithoutARunIsGivenTheGraceToGetOne(t *testing.T) {
	fakeGh(t, say(`[]`, array(green))...)
	forge := NewForge(t.TempDir(), domain.Timing{Interval: time.Millisecond, Grace: time.Minute, Timeout: time.Minute})
	if got, err := forge.CommitChecks("abc"); err != nil || got != domain.ChecksPass {
		t.Errorf("got %v, %v", got, err)
	}
}

func TestACommitStillWithoutARunAfterTheGraceHasNoChecks(t *testing.T) {
	fakeGh(t, say(`[]`)...)
	if got, err := newForge(t).CommitChecks("abc"); err != nil || got != domain.ChecksNone {
		t.Errorf("got %v, %v", got, err)
	}
}

func TestARunStillGoingAtTheTimeoutIsAnError(t *testing.T) {
	fakeGh(t, say(array(running))...)
	forge := NewForge(t.TempDir(), domain.Timing{Interval: time.Millisecond, Timeout: 30 * time.Millisecond})
	_, err := forge.CommitChecks("abc")
	if err == nil || !strings.Contains(err.Error(), "still running") {
		t.Errorf("err %v", err)
	}
}
