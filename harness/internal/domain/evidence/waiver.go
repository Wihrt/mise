package evidence

import "strings"

// ParseWaiver returns the reasons of the `Sans-critere:` lines of a commit message; a line without reason declares none.
func ParseWaiver(message string) []string {
	var reasons []string
	for _, line := range strings.Split(message, "\n") {
		if rest, ok := strings.CutPrefix(line, "Sans-critere:"); ok {
			if reason := strings.TrimSpace(rest); reason != "" {
				reasons = append(reasons, reason)
			}
		}
	}
	return reasons
}
