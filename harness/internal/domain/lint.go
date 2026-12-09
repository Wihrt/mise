package domain

import "fmt"

// Problem is one defect a lint found; Line is 0 when the defect has no position.
type Problem struct {
	File      string
	Line, Col int
	Text      string
}

// String renders the problem as `lint:<tool>: <file>[:<line>:<col>]: <text>`.
func (p Problem) String(tool string) string {
	if p.Line > 0 {
		return fmt.Sprintf("lint:%s: %s:%d:%d: %s", tool, p.File, p.Line, p.Col, p.Text)
	}
	return fmt.Sprintf("lint:%s: %s: %s", tool, p.File, p.Text)
}
