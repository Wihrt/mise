package main

import (
	"bytes"
	"context"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func TestParseCheck(t *testing.T) {
	tests := []struct {
		name             string
		args             []string
		mode, repo, base string
		rest             []string
		wantErr          bool
	}{
		{"run", []string{"run"}, "run", ".", "", nil, false},
		{"run with repo and args", []string{"run", "--repo", "d", "--", "-v", "x"}, "run", "d", "", []string{"-v", "x"}, false},
		{"verify with base", []string{"verify", "--mutation-base", "main"}, "verify", ".", "main", nil, false},
		{"no mode", nil, "", "", "", nil, true},
		{"unknown mode", []string{"stamp"}, "", "", "", nil, true},
		{"base is for verify", []string{"run", "--mutation-base", "main"}, "", "", "", nil, true},
		{"stray argument", []string{"verify", "x"}, "", "", "", nil, true},
	}
	for _, tt := range tests {
		mode, repo, base, rest, err := parseCheck(tt.args)
		if (err != nil) != tt.wantErr || mode != tt.mode || repo != tt.repo || base != tt.base || !slices.Equal(rest, tt.rest) {
			t.Errorf("%s: got %q %q %q %v %v", tt.name, mode, repo, base, rest, err)
		}
	}
}

func TestRunCheckAnswersUsage(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := runCheck([]string{"run", "-h"}, &out, &errOut, noEnv); code != 0 || !strings.Contains(out.String(), "harness check run") {
		t.Errorf("help: exit %d, stdout %q", code, out.String())
	}
	out.Reset()
	if code := runCheck([]string{"stamp"}, &out, &errOut, noEnv); code != 2 || !strings.Contains(errOut.String(), "harness check: a mode is required") || out.Len() != 0 {
		t.Errorf("bad mode: exit %d, stderr %q", code, errOut.String())
	}
}

func TestRunCheckVerifyJudgesTheProofOfTheRepo(t *testing.T) {
	var out, errOut bytes.Buffer
	code := runCheck([]string{"verify", "--repo", gitDir(t)}, &out, &errOut, noEnv)
	if code != 1 || out.String() != "MISSING .tdd/check-proof.json\nFAIL\n" {
		t.Errorf("exit %d, stdout %q", code, out.String())
	}
}

// gitDir is an empty git repository.
func gitDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if out, err := exec.CommandContext(context.Background(), "git", "-C", dir, "init", "-q").CombinedOutput(); err != nil { //nolint:gosec // G204: fixed test arguments
		t.Fatalf("git init: %v\n%s", err, out)
	}
	return dir
}

func TestRunCheckWithNoArgumentAnswersUsage(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := runCheck(nil, &out, &errOut, noEnv); code != 2 || !strings.Contains(errOut.String(), "a mode is required") {
		t.Errorf("exit %d, stderr %q", code, errOut.String())
	}
}
