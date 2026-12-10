package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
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

func TestParseSummary(t *testing.T) {
	tests := []struct {
		name          string
		args          []string
		report, level string
		junit         string
		wantErr       bool
	}{
		{"both", []string{"--report", "r.json", "--level", "full"}, "r.json", "full", "", false},
		{"junit", []string{"--report", "r.json", "--level", "full", "--junit", "j.xml"}, "r.json", "full", "j.xml", false},
		{"no report", []string{"--level", "full"}, "", "", "", true},
		{"no level", []string{"--report", "r.json"}, "", "", "", true},
		{"stray argument", []string{"--report", "r", "--level", "full", "x"}, "", "", "", true},
		{"unknown flag", []string{"--report", "r", "--level", "full", "--repo", "."}, "", "", "", true},
	}
	for _, tt := range tests {
		report, level, junit, err := parseSummary(tt.args)
		if (err != nil) != tt.wantErr || report != tt.report || level != tt.level || junit != tt.junit {
			t.Errorf("%s: got %q %q %q %v", tt.name, report, level, junit, err)
		}
	}
}

func TestRunCheckSummaryPrintsTheTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "r.json")
	report := `{"version":1,"status":"failed","duration_ms":5,"tasks":[{"name":"b","status":"failed","exit_code":3,"duration_ms":400}]}`
	if err := os.WriteFile(path, []byte(report), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	code := runCheck([]string{"summary", "--report", path, "--level", "full"}, &out, &errOut, noEnv)
	if code != 0 || !strings.Contains(out.String(), "exit 3") || errOut.Len() != 0 {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out.String(), errOut.String())
	}
	out.Reset()
	if code := runCheck([]string{"summary", "--report", path + ".none", "--level", "full"}, &out, &errOut, noEnv); code != 2 || out.Len() != 0 {
		t.Errorf("missing report: exit %d, stdout %q", code, out.String())
	}
	if code := runCheck([]string{"summary"}, &out, &errOut, noEnv); code != 2 || !strings.Contains(errOut.String(), "harness check summary:") {
		t.Errorf("no flag: exit %d, stderr %q", code, errOut.String())
	}
}
