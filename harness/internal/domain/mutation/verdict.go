package mutation

import "fmt"

// Judge lists the findings of a report. With a base, a SKIPPED mutant is one on a changed line; an ERRORED or TIMED
// OUT mutant is one on a changed line, and anywhere without a base. A KILLED mutant, one that is NOT VIABLE and one
// whose tests saw it by running too long (RUN TIMED OUT) pass. Any other status is one, the unknown ones included: a
// mutant of unknown fate is never a success.
func Judge(r Report, changed map[string]map[int]bool, withBase bool) (findings []string, pass bool) {
	for _, m := range r.Mutants {
		switch m.Status {
		case "KILLED", "NOT VIABLE", detectedSlow:
		case "ERRORED", "TIMED OUT":
			if !withBase || changed[m.File][m.Line] {
				findings = append(findings, line(m))
			}
		case "SKIPPED":
			if withBase && changed[m.File][m.Line] {
				findings = append(findings, "SKIPPED ON CHANGED LINE "+fmt.Sprintf("%s:%d %s", m.File, m.Line, m.Type))
			}
		default:
			findings = append(findings, line(m))
		}
	}
	return findings, len(findings) == 0
}

// Shown lists the mutants that pass and are still told: those a timeout detected.
func Shown(r Report) []string {
	var shown []string
	for _, m := range r.Mutants {
		if m.Status == detectedSlow {
			shown = append(shown, line(m))
		}
	}
	return shown
}

func line(m Mutant) string { return fmt.Sprintf("%s %s:%d %s", m.Status, m.File, m.Line, m.Type) }
