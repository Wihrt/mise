package main

import (
	"bytes"
	"strings"
	"testing"
)

func noEnv(string) string { return "" }

func TestRunVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"version"}, &stdout, &stderr, noEnv); code != 0 {
		t.Fatalf("exit %d, want 0", code)
	}
	if got := stdout.String(); got != "dev\n" {
		t.Errorf("stdout = %q, want %q", got, "dev\n")
	}
}

func TestRunRejectsUnknownSubcommand(t *testing.T) {
	for _, args := range [][]string{nil, {"hook", "never-merge"}, {"merge-stack"}} {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr, noEnv); code != 2 || !strings.Contains(stderr.String(), "usage: qg") || stdout.Len() != 0 {
			t.Errorf("%v: exit %d, stderr %q", args, code, stderr.String())
		}
	}
}

func TestRunDispatchesEachValidation(t *testing.T) {
	for name, want := range map[string]string{
		"gate": "qg gate mutation", "check": "qg check summary", "diagram": "Usage of diagram",
		"criteria": "Usage of criteria", "local": "qg local forge",
	} {
		var stdout, stderr bytes.Buffer
		code := run([]string{name, "--nope"}, &stdout, &stderr, noEnv)
		if code != 2 || !strings.Contains(stderr.String(), want) {
			t.Errorf("%s: exit %d, stderr %q, want %q", name, code, stderr.String(), want)
		}
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"lint", "unicode", "--root", t.TempDir()}, &stdout, &stderr, noEnv); code != 0 {
		t.Errorf("lint: exit %d, stderr %q", code, stderr.String())
	}
}
