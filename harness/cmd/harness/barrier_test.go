package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunBarrierRefusesAnythingButPolicyForOpencode(t *testing.T) {
	for _, args := range [][]string{{}, {"run"}, {"run", "--agent", "other", "--", "x"}, {"policy"}, {"policy", "--agent", "other"}, {"policy", "--bogus"}} {
		var out, errOut bytes.Buffer
		if code := runBarrier(args, &out, &errOut, func(string) string { return "/h" }); code != 2 || out.Len() != 0 || !strings.Contains(errOut.String(), "usage") {
			t.Errorf("runBarrier(%v) = %d, stdout %q, stderr %q; want 2, usage on stderr", args, code, out.String(), errOut.String())
		}
	}
}

func TestRunBarrierPrintsTheSettingsOfTheCurrentRepository(t *testing.T) {
	repo, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if out, err := exec.CommandContext(context.Background(), "git", "-C", repo, "init", "-q").CombinedOutput(); err != nil { //nolint:gosec // G204: fixed test arguments
		t.Fatalf("git init: %v\n%s", err, out)
	}
	policy := filepath.Join(repo, "p.toml")
	if err := os.WriteFile(policy, []byte("[network]\nhosts = [\"a.example\"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(repo)
	var out, errOut bytes.Buffer
	code := runBarrier([]string{"policy", "--agent", "opencode", "--policy", policy}, &out, &errOut, func(string) string { return "/h" })
	if code != 0 || !strings.Contains(out.String(), `"a.example"`) || !strings.Contains(out.String(), `"`+repo+`"`) {
		t.Errorf("runBarrier = %d, stdout %q, stderr %q", code, out.String(), errOut.String())
	}
}

func TestRunBarrierFailsWithCodeTwoOutsideARepository(t *testing.T) {
	t.Chdir(t.TempDir())
	var out, errOut bytes.Buffer
	code := runBarrier([]string{"policy", "--agent", "opencode", "--policy", "/missing.toml"}, &out, &errOut, func(string) string { return "/h" })
	if code != 2 || out.Len() != 0 || errOut.Len() == 0 {
		t.Errorf("runBarrier = %d, stdout %q, stderr %q; want 2, nothing on stdout, a message", code, out.String(), errOut.String())
	}
}

func TestRunBarrierRunRefusesAMissingCommand(t *testing.T) {
	var out, errOut bytes.Buffer
	code := runBarrier([]string{"run", "--agent", "opencode", "--"}, &out, &errOut, func(string) string { return "/h" })
	if code != 2 || !strings.Contains(errOut.String(), "usage") {
		t.Errorf("runBarrier = %d, stderr %q; want 2 and usage", code, errOut.String())
	}
}

func TestRunBarrierRunReturns127ForACommandNotFound(t *testing.T) {
	var out, errOut bytes.Buffer
	code := runBarrier([]string{"run", "--agent", "opencode", "--", "no-such-command-here"}, &out, &errOut, func(string) string { return "/h" })
	if code != 127 || !strings.Contains(errOut.String(), "no-such-command-here") {
		t.Errorf("runBarrier = %d, stderr %q; want 127 naming the command", code, errOut.String())
	}
}

func TestRunBarrierRunFailsWithCodeTwoOutsideARepository(t *testing.T) {
	t.Chdir(t.TempDir())
	var out, errOut bytes.Buffer
	code := runBarrier([]string{"run", "--agent", "opencode", "--policy", "/missing.toml", "--", "sh"}, &out, &errOut, func(string) string { return "/h" })
	if code != 2 || errOut.Len() == 0 {
		t.Errorf("runBarrier = %d, stderr %q; want 2 and a message", code, errOut.String())
	}
}

func TestRunBarrierPolicyRefusesACommand(t *testing.T) {
	var out, errOut bytes.Buffer
	code := runBarrier([]string{"policy", "--agent", "opencode", "--", "sh"}, &out, &errOut, func(string) string { return "/h" })
	if code != 2 || !strings.Contains(errOut.String(), "usage") {
		t.Errorf("runBarrier = %d, stderr %q; want 2 and usage", code, errOut.String())
	}
}
