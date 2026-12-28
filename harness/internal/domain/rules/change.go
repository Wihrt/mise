// Package rules tells which changes between two revisions touch a rule that judges a merge request.
package rules

import (
	"strconv"
	"strings"
)

// The kinds of change.
const (
	ControlFile = "RULE FILE"
	ToolRaised  = "TOOL RAISED"
	ToolChanged = "TOOL CHANGED"
	// ExemptionAdded is an added line that makes a tool skip it.
	ExemptionAdded = "EXEMPTION"
	TestTouched    = "ACCEPTED TEST CHANGED"
	TestDeleted    = "TEST DELETED"
	Waiver         = "NO CRITERION ACCEPTED"
)

// Change is one change to a rule, or one thing that needs the same approval.
type Change struct {
	Kind, Subject, Detail string
}

// Line is the one output line of the change.
func (c Change) Line() string {
	line := c.Kind + " " + Escape(c.Subject)
	if c.Detail != "" {
		line += " " + Escape(c.Detail)
	}
	return line
}

// NeedsApproval is false for the one change a merge request makes on its own: a raised tool version.
func (c Change) NeedsApproval() bool { return c.Kind != ToolRaised }

// commands are the two syntaxes of a GitHub workflow command, written so that the runner reads neither.
var commands = strings.NewReplacer("::", `:\x3a`, "##[", `##\x5b`)

// Escape makes a text read from the repository safe to print: on one line, and never a workflow command.
func Escape(text string) string {
	quoted := strconv.Quote(text)
	return commands.Replace(quoted[1 : len(quoted)-1])
}
