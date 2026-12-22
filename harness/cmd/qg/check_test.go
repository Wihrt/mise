package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/app/check"
)

func TestParseSummary(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		want    check.SummaryOptions
		wantErr bool
	}{
		{"both", []string{"--report", "r.json", "--level", "full"}, check.SummaryOptions{Report: "r.json", Level: "full"}, false},
		{"all", []string{"--report", "r", "--level", "full", "--junit", "j", "--reports", "d", "--log", "l", "--tail", "5"},
			check.SummaryOptions{Report: "r", Level: "full", JUnit: "j", ReportsDir: "d", Log: "l", Tail: 5}, false},
		{"no report", []string{"--level", "full"}, check.SummaryOptions{}, true},
		{"no level", []string{"--report", "r.json"}, check.SummaryOptions{}, true},
		{"negative tail", []string{"--report", "r", "--level", "full", "--tail", "-1"}, check.SummaryOptions{}, true},
		{"stray argument", []string{"--report", "r", "--level", "full", "x"}, check.SummaryOptions{}, true},
		{"unknown flag", []string{"--report", "r", "--level", "full", "--repo", "."}, check.SummaryOptions{}, true},
	}
	for _, tt := range tests {
		got, err := parseSummary(tt.args)
		if (err != nil) != tt.wantErr || got != tt.want {
			t.Errorf("%s: got %+v %v", tt.name, got, err)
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
	if code := runCheck([]string{"summary"}, &out, &errOut, noEnv); code != 2 || !strings.Contains(errOut.String(), "qg check summary:") {
		t.Errorf("no flag: exit %d, stderr %q", code, errOut.String())
	}
}

func TestRunCheckWithoutSummaryAnswersUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"run"}} {
		var out, errOut bytes.Buffer
		if code := runCheck(args, &out, &errOut, noEnv); code != 2 || !strings.Contains(errOut.String(), "qg check summary") || out.Len() != 0 {
			t.Errorf("%v: exit %d, stderr %q", args, code, errOut.String())
		}
	}
}

func TestRunCheckSummaryHelpPrintsUsage(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := runCheck([]string{"summary", "-h"}, &out, &errOut, noEnv); code != 0 || !strings.Contains(out.String(), "qg check summary") {
		t.Errorf("exit %d, stdout %q", code, out.String())
	}
}
