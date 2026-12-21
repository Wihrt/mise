// Package evidence judges what a pass proves: which suites played tests, which criteria have a test. It is pure: it
// reads values the app layer has already read.
package evidence

import "strings"

// Kinds of finding, the first words of an output line.
const (
	NotRun      = "NOT RUN"
	NoReport    = "NO REPORT"
	NoTests     = "NO TESTS"
	RuleChanged = "RULE CHANGED"
)

// Kinds of finding of the proof of the red.
const (
	Red                     = "RED"
	NotRed                  = "NOT RED"
	Characterization        = "CHARACTERIZATION"
	CharacterizationRefused = "CHARACTERIZATION REFUSED"
	NoAcceptanceFor         = "NO ACCEPTANCE FOR"
)

// Finding is one line of the gate. Detail is empty when the kind and the subject say it all.
type Finding struct{ Kind, Subject, Detail string }

// Line is the output line: the fields that are not empty, separated by a space.
func (f Finding) Line() string {
	var parts []string
	for _, p := range []string{f.Kind, f.Subject, f.Detail} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, " ")
}

// Blocking says whether the finding fails the pass; a rule change, a red criterion and a characterization are shown
// to the reviewer, not refused.
func (f Finding) Blocking() bool {
	return f.Kind != RuleChanged && f.Kind != Red && f.Kind != Characterization
}
