package acceptance

import (
	"encoding/json"
	"strings"
	"testing"
)

// Slug bascule-quality-gate: JUG-021. A hook that cannot read its input refuses the tool call, in the form of the Claude
// Code hook contract: exit 0 and a deny decision.

// [JUG-021]
func TestJUG021_AnUnreadableHookInputIsRefused(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct{ name, input string }{
		{"not JSON", "not json"},
		{"empty", ""},
	} {
		code, out, errOut := hookRun(t, dir, "never-merge", c.input)
		got := decision(code, out)
		if got != "deny" || code != 0 {
			t.Errorf("%s input: exit %d, decision %q, want exit 0 and deny:\n%s%s", c.name, code, got, out, errOut)
			continue
		}
		var parsed struct {
			Output struct {
				Reason string `json:"permissionDecisionReason"`
			} `json:"hookSpecificOutput"`
		}
		if err := json.Unmarshal([]byte(out), &parsed); err != nil || !strings.HasPrefix(parsed.Output.Reason, "harness: unreadable hook input: ") {
			t.Errorf("%s input: the reason does not start with %q:\n%s", c.name, "harness: unreadable hook input: ", out)
		}
	}
}
