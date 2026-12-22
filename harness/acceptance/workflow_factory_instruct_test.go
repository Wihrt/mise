package acceptance

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// [FAB-034] an instruction at the arbitration gate routes by its letter and reaches the acceptance agent.
func TestFAB034_ArbitrationInstructionReachesTheAcceptanceAgent(t *testing.T) {
	f := facTrialRepo(t, facOpts{silent: 1})
	_, status, out := f.startWith(false, "A\nA: corrige le test caduc\nA\n")
	ev := f.events()
	if n := facCount(ev, "acceptance un"); n != 2 {
		t.Errorf("acceptance visited %d times, want 2: %v\n%s", n, ev, out)
	}
	p := filepath.Join(f.count, "feedback-acc-un-2")
	if !exists(p) {
		t.Errorf("the recalled acceptance recorded no output of factory:feedback: %v\n%s", ev, out)
	} else if got := read(t, p); !strings.Contains(got, "corrige le test caduc") {
		t.Errorf("factory:feedback gave %q to the recalled acceptance, want the instruction", got)
	}
	if status != "SUCCEEDED" {
		t.Errorf("status %q, want SUCCEEDED\n%s", status, out)
	}
	if len(f.branches()) == 0 {
		t.Errorf("no branch published\n%s", out)
	}
}

// [FAB-035] an instruction at the delivery gate sends the run back to the implementation.
func TestFAB035_DeliveryInstructionSendsBackToTheImplementation(t *testing.T) {
	f := facTrialRepo(t, facOpts{})
	_, status, out := f.startWith(false, "A\nR: mets le gabarit à jour\nA\n")
	ev := f.events()
	if n := facCount(ev, "implement un"); n != 2 {
		t.Errorf("implementation visited %d times, want 2: %v\n%s", n, ev, out)
	}
	p := filepath.Join(f.count, "feedback-un-2")
	if !exists(p) {
		t.Errorf("the recalled implementation recorded no output of factory:feedback: %v\n%s", ev, out)
	} else if got := read(t, p); !strings.Contains(got, "mets le gabarit à jour") {
		t.Errorf("factory:feedback gave %q to the recalled implementation, want the instruction", got)
	}
	if status != "SUCCEEDED" {
		t.Errorf("status %q, want SUCCEEDED\n%s", status, out)
	}
	if len(f.branches()) == 0 {
		t.Errorf("no branch published\n%s", out)
	}
}

var fiArbitrationAsked = regexp.MustCompile(`\? Arbitr[e]r`)

// [FAB-036] a text without a recognised letter asks the question again.
func TestFAB036_TextWithoutLetterAsksTheQuestionAgain(t *testing.T) {
	f := facTrialRepo(t, facOpts{silent: 1})
	_, _, out := f.startWith(false, "A\nje ne s\x61is pas\nS\n")
	ev := f.events()
	if n := len(fiArbitrationAsked.FindAllString(out, -1)); n != 2 {
		t.Errorf("arbitration gate asked %d times, want 2\n%s", n, out)
	}
	if n := facCount(ev, "acceptance un"); n != 1 {
		t.Errorf("acceptance visited %d times, want 1 (not recalled): %v", n, ev)
	}
	if n := facCount(ev, "implement un"); n != 1 {
		t.Errorf("implementation visited %d times, want 1 (not recalled): %v", n, ev)
	}
	if b := f.branches(); len(b) != 0 {
		t.Errorf("published branches %v, want none", b)
	}
}
