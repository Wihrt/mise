package acceptance

import (
	"bytes"
	"errors"
	"os/exec"
	"strings"
	"testing"
)

// fiInstruct runs `qg factory instruct --for <letter> --repo <repo>` with the gate text on standard input.
func fiInstruct(t *testing.T, r *repo, letter, stdin string) (int, string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), qg, "factory", "instruct", "--for", letter, "--repo", r.dir) //nolint:gosec // G204: the tests choose the command
	var out bytes.Buffer
	cmd.Dir, cmd.Stdout, cmd.Stderr, cmd.Env = r.dir, &out, &out, inheritedEnv()
	cmd.Stdin = strings.NewReader(stdin)
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0, out.String()
	case errors.As(err, &exit):
		return exit.ExitCode(), out.String()
	default:
		t.Fatalf("qg factory instruct: %v", err)
		return 0, ""
	}
}

// [FAB-033] the text of a gate becomes the instruction when it starts with the expected letter.
func TestFAB033_GateTextBecomesTheInstructionWithTheExpectedLetter(t *testing.T) {
	r := frTask(t, "alpha")
	steps := []struct {
		text, verdict, feedback string
		code                    int
	}{
		{"I: reprends le gabarit", "OTHER", "NONE", 1},
		{"A:", "OTHER", "NONE", 1},
		{"A: corrige PSS-005", "INSTRUCTED", "corrige PSS-005", 0},
	}
	for _, s := range steps {
		code, out := fiInstruct(t, r, "A", s.text)
		if code != s.code || strings.TrimSpace(out) != s.verdict {
			t.Errorf("instruct --for A with %q: exit %d, output %q, want exit %d and %s", s.text, code, out, s.code, s.verdict)
		}
		code, out = frVerb(t, r, "", "feedback")
		if code != 0 || strings.TrimSpace(out) != s.feedback {
			t.Errorf("feedback after %q: exit %d, output %q, want %q", s.text, code, out, s.feedback)
		}
	}
}
