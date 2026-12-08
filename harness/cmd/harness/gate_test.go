package main

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestParseGateCoverage(t *testing.T) {
	o, err := parseGate([]string{"coverage", "--task", "t", "--coverage", "a", "--coverage", "b", "--baseline"})
	if err != nil {
		t.Fatal(err)
	}
	if o.Task != "t" || o.Repo != "." || o.Timeout != 540 || !o.Baseline || !slices.Equal(o.Coverage, []string{"a", "b"}) {
		t.Errorf("options = %+v", o)
	}
}

func TestParseGateUsageErrors(t *testing.T) {
	bad := [][]string{
		{},
		{"red", "--task", "t"},
		{"coverage", "--task", "t"},
		{"coverage", "--coverage", "a"},
		{"coverage", "--task", "t", "--coverage", "a", "extra"},
		{"coverage", "--task", "t", "--coverage", "a", "--bogus"},
	}
	for _, argv := range bad {
		var stdout, stderr bytes.Buffer
		if code := runGate(argv, &stdout, &stderr); code != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "harness gate:") {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", argv, code, stdout.String(), stderr.String())
		}
	}
}

func TestRunGateHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := runGate([]string{"coverage", "-h"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "harness gate coverage") {
		t.Errorf("exit %d, stdout %q", code, stdout.String())
	}
}

func TestRunLocalUsage(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"local", "nope"}, strings.NewReader(""), &stdout, &stderr, noEnv); code != 2 {
		t.Errorf("exit %d, want 2", code)
	}
}

func TestRunLocalStack(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/go.mod", []byte("module x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir+"/cmd", 0o750); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := run([]string{"local", "stack", "--repo", dir}, strings.NewReader(""), &stdout, &stderr, noEnv)
	if want := ". stack=stack-go-app image=no\n"; code != 0 || stdout.String() != want {
		t.Errorf("exit %d, stdout %q, want %q", code, stdout.String(), want)
	}
	if err := os.WriteFile(dir+"/mise.toml", []byte("monorepo_root = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"local", "stack", "--repo", dir}, strings.NewReader(""), &stdout, &stderr, noEnv); code != 2 || !strings.Contains(stderr.String(), "config_roots") {
		t.Errorf("exit %d, stderr %q", code, stderr.String())
	}
}

func TestParseMutation(t *testing.T) {
	o, err := parseMutation([]string{"--report", "r.json", "--base", "main", "--repo", "/r"})
	if err != nil || o.Report != "r.json" || o.Base != "main" || o.Repo != "/r" {
		t.Errorf("got %+v %v", o, err)
	}
	if o, _ := parseMutation([]string{"--report", "r.json"}); o.Repo != "." || o.Base != "" {
		t.Errorf("defaults: %+v", o)
	}
	for _, args := range [][]string{{}, {"--report", "r", "extra"}, {"--bogus"}} {
		if _, err := parseMutation(args); err == nil {
			t.Errorf("%v: want an error", args)
		}
	}
}

func TestRunGateMutationUsageError(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := runGate([]string{"mutation"}, &out, &errOut); code != 2 || !strings.Contains(errOut.String(), "--report is required") {
		t.Errorf("code %d, stderr %q", code, errOut.String())
	}
}

func TestParseGateReuseCheck(t *testing.T) {
	o, err := parseGate([]string{"coverage", "--reuse-check", "--task", "t", "--coverage", "a"})
	if err != nil || !o.ReuseCheck {
		t.Errorf("options = %+v, err = %v", o, err)
	}
}

func TestProofVerifierGivesTheReasonsOfARefusal(t *testing.T) {
	ok, reasons := proofVerifier{}.Verify(t.TempDir())
	if ok || !strings.HasPrefix(reasons, "MISSING ") || strings.Contains(reasons, "FAIL") {
		t.Errorf("ok = %v, reasons = %q", ok, reasons)
	}
}
