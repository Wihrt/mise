package acceptance

import (
	"path/filepath"
	"strings"
	"testing"
)

// [FAB-030] a task review that refuses sends the run back to the implementation with its gaps.
func TestFAB030_RefusingTaskReviewSendsBackWithItsGaps(t *testing.T) {
	f := facTrialRepo(t, facOpts{taskKO: 1})
	_, status, out := f.start(true)
	ev := f.events()
	if n := facCount(ev, "implement un"); n != 2 {
		t.Errorf("implementation visited %d times, want 2: %v\n%s", n, ev, out)
	}
	p := filepath.Join(f.count, "feedback-un-2")
	if !exists(p) {
		t.Errorf("the recalled implementation recorded no output of factory:feedback: %v\n%s", ev, out)
	} else if got := read(t, p); !strings.Contains(got, "il manque un test pour le cas vide") {
		t.Errorf("factory:feedback gave %q to the recalled implementation, want the gap", got)
	}
	first := facIndex(ev, "task_review")
	if first < 0 {
		t.Fatalf("the task review never ran: %v\n%s", ev, out)
	}
	rest := ev[first+1:]
	second := facIndex(rest, "task_review")
	if second < 0 {
		t.Fatalf("the task review did not run a second time: %v\n%s", ev, out)
	}
	if facCount(rest[:second], "check") == 0 {
		t.Errorf("check not replayed between the two task reviews: %v", ev)
	}
	if status != "SUCCEEDED" {
		t.Errorf("status %q, want SUCCEEDED\n%s", status, out)
	}
	if len(f.branches()) == 0 {
		t.Errorf("no branch published\n%s", out)
	}
}

// [FAB-031] three refusals of the same task lead to the arbitration.
func TestFAB031_ThreeRefusalsLeadToArbitration(t *testing.T) {
	f := facTrialRepo(t, facOpts{taskKO: -1})
	_, _, out := f.startWith(false, "A\nS\n")
	ev := f.events()
	if n := facCount(ev, "implement un"); n != 3 {
		t.Errorf("implementation visited %d times, want 3: %v\n%s", n, ev, out)
	}
	if n := facCount(ev, "task_review"); n != 3 {
		t.Errorf("task review visited %d times, want 3: %v", n, ev)
	}
	if b := f.branches(); len(b) != 0 {
		t.Errorf("published branches %v, want none", b)
	}
}

// [FAB-032] a task review that writes fails the run.
func TestFAB032_TaskReviewThatWritesFailsTheRun(t *testing.T) {
	f := facTrialRepo(t, facOpts{taskEdit: true})
	code, status, out := f.start(true)
	if facCount(f.events(), "task_review") == 0 {
		t.Fatalf("the task review never ran: the run did not reach it\n%s", out)
	}
	if code == 0 || status != "FAILED" {
		t.Errorf("exit %d, status %q, want a failure and Status FAILED\n%s", code, status, out)
	}
	if b := f.branches(); len(b) != 0 {
		t.Errorf("published branches %v, want none", b)
	}
}
