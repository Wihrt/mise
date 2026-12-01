package claudecode

import (
	"strings"
	"testing"
)

func TestReadCwd(t *testing.T) {
	got, err := ReadCwd(strings.NewReader(`{"hook_event_name":"SessionStart","cwd":"/work/repo","source":"startup"}`))
	if err != nil || got != "/work/repo" {
		t.Errorf("ReadCwd = %q, %v", got, err)
	}
	if got, err := ReadCwd(strings.NewReader(`{}`)); err != nil || got != "" {
		t.Errorf("no cwd: ReadCwd = %q, %v", got, err)
	}
	if _, err := ReadCwd(strings.NewReader(`nope`)); err == nil || !strings.Contains(err.Error(), "decode hook input") {
		t.Errorf("invalid input: err = %v", err)
	}
}
