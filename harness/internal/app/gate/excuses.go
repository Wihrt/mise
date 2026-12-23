package gate

import (
	"maps"
	"slices"
	"strings"

	"github.com/Wihrt/mise/harness/internal/domain/rules"
)

// ledger gathers the lines of a gate on functions whose refusals a table of [exceptions] can excuse, keyed
// `<file> <function>`, followed for some gates by what was approved of it; the value is the reason.
type ledger struct {
	exceptions map[string]string
	// covers says, by key of a function that was judged, whether an exception covers something.
	covers  map[string]bool
	lines   []string
	refused bool
}

func newLedger(exceptions map[string]string) *ledger {
	return &ledger{exceptions: exceptions, covers: map[string]bool{}}
}

// refuse adds a line that no exception excuses.
func (l *ledger) refuse(line string) { l.lines, l.refused = append(l.lines, line), true }

// judged takes the verdict of one function: finding is "" when it needs no exception, else one with a reason excuses
// it.
func (l *ledger) judged(key, finding string) {
	l.covers[key] = l.covers[key] || finding != ""
	reason := strings.TrimSpace(l.exceptions[key])
	switch {
	case finding == "":
	case reason != "":
		l.lines = append(l.lines, "EXCEPTION "+rules.Escape(key)+" "+rules.Escape(reason))
	default:
		l.refuse(finding)
	}
}

// close refuses the exceptions that cover nothing, and gives the lines and whether nothing is refused. An exception
// covers nothing when its function was judged without needing it, or is not held as its key says: a function the range leaves alone is
// not judged, and nothing says its exception is useless.
func (l *ledger) close(held func(file, name string) bool) ([]string, bool) {
	for _, key := range slices.Sorted(maps.Keys(l.exceptions)) {
		covers, judged := l.covers[key]
		if !judged {
			file, name, _ := strings.Cut(key, " ")
			covers = held(file, name)
		}
		if !covers {
			l.refuse("STALE EXCEPTION " + rules.Escape(key))
		}
	}
	return l.lines, !l.refused
}

// heldAt tells whether a file of the commit holds a function, by what list finds in it.
func heldAt[F any](g *Gate, top, head string, list func(file, src string) ([]F, error), name func(F) string) func(file, function string) bool {
	return func(file, function string) bool {
		source, found, err := g.committed(top, head, file)
		if err != nil || !found {
			return false
		}
		// A file that does not parse holds no function.
		functions, _ := list(file, source)
		return slices.ContainsFunc(functions, func(f F) bool { return name(f) == function })
	}
}
