package mutation

import "fmt"

// Judge lists the findings of a report. A LIVED or NOT COVERED mutant is always one;
// with a base, so is a SKIPPED mutant on a changed line.
// An ERRORED or TIMED OUT mutant is one on a changed line, and anywhere without a base.
func Judge(r Report, changed map[string]map[int]bool, withBase bool) (findings []string, pass bool) {
	for _, m := range r.Mutants {
		switch m.Status {
		case "ERRORED", "TIMED OUT":
			if !withBase || changed[m.File][m.Line] {
				findings = append(findings, fmt.Sprintf("%s %s:%d %s", m.Status, m.File, m.Line, m.Type))
			}
		case "LIVED", "NOT COVERED":
			findings = append(findings, fmt.Sprintf("%s %s:%d %s", m.Status, m.File, m.Line, m.Type))
		case "SKIPPED":
			if withBase && changed[m.File][m.Line] {
				findings = append(findings, fmt.Sprintf("SKIPPED ON CHANGED LINE %s:%d %s", m.File, m.Line, m.Type))
			}
		}
	}
	return findings, len(findings) == 0
}
