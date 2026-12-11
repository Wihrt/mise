package acceptance

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// searchHintRun runs `harness hook search-hint` on a Grep call that reads like a question, with the given PATH.
func searchHintRun(t *testing.T, path string) (int, string) {
	t.Helper()
	input := `{"hook_event_name":"PreToolUse","tool_name":"Grep","tool_input":{"pattern":"where are tokens refreshed"}}`
	cmd := exec.CommandContext(t.Context(), harness, "hook", "search-hint") //nolint:gosec // G204: the tests choose the command
	var out, errOut bytes.Buffer
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr = t.TempDir(), strings.NewReader(input), &out, &errOut
	cmd.Env = []string{"PATH=" + path, "HOME=" + t.TempDir()}
	code := 0
	if err := cmd.Run(); err != nil {
		exit, ok := err.(*exec.ExitError) //nolint:errorlint // direct type of Run's error
		if !ok {
			t.Fatalf("harness hook search-hint: %v", err)
		}
		code = exit.ExitCode()
	}
	return code, out.String()
}

// [SEP-005]
func TestSEP005_SearchNoteIsSilentWithoutSemble(t *testing.T) {
	withSemble := t.TempDir()
	if err := os.WriteFile(filepath.Join(withSemble, "semble"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil { //nolint:gosec // G306: a fake executable
		t.Fatal(err)
	}
	t.Run("with semble on the PATH the note advises semble search", func(t *testing.T) {
		code, out := searchHintRun(t, withSemble)
		if got := decision(code, out); got != "allow" {
			t.Fatalf("decision %q, want allow:\n%s", got, out)
		}
		if !strings.Contains(out, "semble search") {
			t.Errorf("answer carries no note advising semble search:\n%s", out)
		}
	})
	t.Run("without semble on the PATH there is no note", func(t *testing.T) {
		code, out := searchHintRun(t, t.TempDir())
		if got := decision(code, out); got != "allow" {
			t.Fatalf("decision %q, want allow:\n%s", got, out)
		}
		if strings.Contains(out, "semble") || strings.Contains(out, "additionalContext") {
			t.Errorf("answer carries a note:\n%s", out)
		}
	})
}
