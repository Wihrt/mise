package mutation

import "fmt"

// Judge lists the findings of a report. A LIVED or NOT COVERED mutant is always one;
// with a base, so is a SKIPPED mutant on a changed line.
func Judge(r Report, changed map[string]map[int]bool, withBase bool) (findings []string, pass bool) {
	for _, m := range r.Mutants {
		switch {
		case m.Status == "LIVED" || m.Status == "NOT COVERED":
			findings = append(findings, fmt.Sprintf("%s %s:%d %s", m.Status, m.File, m.Line, m.Type))
		case m.Status == "SKIPPED" && withBase && changed[m.File][m.Line]:
			findings = append(findings, fmt.Sprintf("SKIPPED ON CHANGED LINE %s:%d %s", m.File, m.Line, m.Type))
		}
	}
	return findings, len(findings) == 0
}
