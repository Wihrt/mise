package rules

import (
	"strings"
	"testing"
)

func TestLine(t *testing.T) {
	for want, c := range map[string]Change{
		"RULE FILE mise.toml":                      {Kind: ControlFile, Subject: "mise.toml"},
		"TOOL RAISED go 1.2 -> 1.3 in mise.toml":   {Kind: ToolRaised, Subject: "go", Detail: "1.2 -> 1.3 in mise.toml"},
		`RULE FILE mise-tasks/é\n:\x3aerror:\x3ax`: {Kind: ControlFile, Subject: "mise-tasks/é\n::error::x"},
		`TOOL CHANGED a ##\x5bset-output name=x]y`: {Kind: ToolChanged, Subject: "a", Detail: "##[set-output name=x]y"},
		`RULE FILE \u2028:\x3a:\x3a \"q\"`:         {Kind: ControlFile, Subject: "\u2028:::: \"q\""},
	} {
		if got := c.Line(); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestLineEscapesControl(t *testing.T) {
	got := Escape("a\n::error::x\r\n##[debug]y")
	if strings.ContainsAny(got, "\r\n") || strings.Contains(got, "::") || strings.Contains(got, "##[") {
		t.Errorf("not escaped: %q", got)
	}
}

func TestNeedsApproval(t *testing.T) {
	for kind, want := range map[string]bool{ControlFile: true, ToolChanged: true, ToolRaised: false} {
		if got := (Change{Kind: kind}).NeedsApproval(); got != want {
			t.Errorf("%s: %v, want %v", kind, got, want)
		}
	}
}
