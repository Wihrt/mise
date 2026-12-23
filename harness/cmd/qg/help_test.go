package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestHelpAnswersZero(t *testing.T) {
	for _, command := range []string{
		"run", "rules", "criteria", "diagram", "lint", "lint claude", "lint unicode", "gate", "gate bodies", "gate complexity",
		"gate mutation", "gate tests", "gate coverage", "gate verdict", "check", "check summary", "local", "local stack",
	} {
		for _, help := range []string{"--help", "-h"} {
			var stdout, stderr bytes.Buffer
			code := run(append(strings.Fields(command), help), &stdout, &stderr, noEnv)
			if code != 0 || !strings.Contains(stdout.String()+stderr.String(), "usage") && !strings.Contains(stderr.String(), "Usage") ||
				strings.Contains(stdout.String(), "FAIL\n") {
				t.Errorf("%s %s: exit %d\n%s%s", command, help, code, stdout.String(), stderr.String())
			}
		}
	}
}

func TestUsageNamesEveryGate(t *testing.T) {
	var stdout, stderr bytes.Buffer
	run(nil, &stdout, &stderr, noEnv)
	if !strings.Contains(stderr.String(), "qg gate <bodies|complexity|mutation|verdict|tests|coverage>") {
		t.Errorf("%s", stderr.String())
	}
}

// A lint that walks nothing has judged nothing.
func TestLintRefusesAMissingRoot(t *testing.T) {
	for _, tool := range []string{"claude", "unicode"} {
		var stdout, stderr bytes.Buffer
		code := run([]string{"lint", tool, "--root", filepath.Join(t.TempDir(), "gone")}, &stdout, &stderr, noEnv)
		if code != 2 || !strings.Contains(stderr.String(), "gone") {
			t.Errorf("%s: exit %d, %q %q", tool, code, stdout.String(), stderr.String())
		}
	}
}
