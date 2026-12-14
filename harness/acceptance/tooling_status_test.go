package acceptance

import (
	"encoding/json"
	"strings"
	"testing"
)

// [OUT-011]
func TestOUT011_SessionStartShowsTheMissingRequirements(t *testing.T) {
	dir := failingRepo(t)
	code, audit := tooling(t, dir)
	var missing []string
	for _, l := range lines(audit) {
		if strings.HasPrefix(l, "MISSING") {
			missing = append(missing, l)
		}
	}
	if code != 1 || len(missing) == 0 {
		t.Fatalf("the fixture must fail the audit with MISSING lines, got exit %d:\n%s", code, audit)
	}

	input, err := json.Marshal(map[string]string{"hook_event_name": "SessionStart", "cwd": dir})
	if err != nil {
		t.Fatal(err)
	}
	hookCode, out, errOut := hookRun(t, dir, "tooling-status", string(input))

	if hookCode != 0 {
		t.Errorf("the hook exited %d:\n%s%s", hookCode, out, errOut)
	}
	with(t, out+errOut, missing...)
}
