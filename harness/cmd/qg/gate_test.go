package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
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
		if code := runGate(argv, &stdout, &stderr, noEnv); code != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "qg gate:") {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", argv, code, stdout.String(), stderr.String())
		}
	}
}

func TestRunGateHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := runGate([]string{"coverage", "-h"}, &stdout, &stderr, noEnv); code != 0 || !strings.Contains(stdout.String(), "qg gate coverage") {
		t.Errorf("exit %d, stdout %q", code, stdout.String())
	}
}

func TestRunLocalUsage(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"local", "nope"}, &stdout, &stderr, noEnv); code != 2 {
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
	code := run([]string{"local", "stack", "--repo", dir}, &stdout, &stderr, noEnv)
	if want := ". stack=stack-go-app image=no\n"; code != 0 || stdout.String() != want {
		t.Errorf("exit %d, stdout %q, want %q", code, stdout.String(), want)
	}
	if err := os.WriteFile(dir+"/mise.toml", []byte("monorepo_root = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"local", "stack", "--repo", dir}, &stdout, &stderr, noEnv); code != 2 || !strings.Contains(stderr.String(), "config_roots") {
		t.Errorf("exit %d, stderr %q", code, stderr.String())
	}
}

func TestRunLocalDirty(t *testing.T) {
	dir := t.TempDir()
	var stdout, stderr bytes.Buffer
	if code := run([]string{"local", "dirty", "--repo", dir}, &stdout, &stderr, noEnv); code != 2 || !strings.Contains(stderr.String(), "not in a git repository") {
		t.Errorf("outside git: exit %d, stderr %q", code, stderr.String())
	}
	if out, err := exec.CommandContext(context.Background(), "git", "-C", dir, "init", "-q").CombinedOutput(); err != nil { //nolint:gosec // G204: fixed test arguments
		t.Fatal(string(out), err)
	}
	stderr.Reset()
	if code := run([]string{"local", "dirty", "--repo", dir}, &stdout, &stderr, noEnv); code != 0 || stdout.Len() != 0 {
		t.Errorf("clean: exit %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
	}
	if err := os.WriteFile(dir+"/note.txt", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"local", "dirty", "--repo", dir}, &stdout, &stderr, noEnv); code != 1 || stdout.String() != "note.txt\n" {
		t.Errorf("dirty: exit %d, stdout %q", code, stdout.String())
	}
}

func TestRunLocalRepoCommandsAreRecognisedOnlyWithTheirRepo(t *testing.T) {
	dir := t.TempDir()
	if out, err := exec.CommandContext(context.Background(), "git", "-C", dir, "init", "-q").CombinedOutput(); err != nil { //nolint:gosec // G204: fixed test arguments
		t.Fatal(string(out), err)
	}
	for _, command := range []string{"forge", "stack", "tools", "catalog", "dirty"} {
		for name, args := range map[string][]string{
			"repo as one argument":  {"local", command, "--repo=" + dir},
			"repo as two arguments": {"local", command, "--repo", dir},
		} {
			var stdout, stderr bytes.Buffer
			run(args, &stdout, &stderr, noEnv)
			if strings.Contains(stderr.String(), "usage:") {
				t.Errorf("%s, %s: refused as a usage error: %s", command, name, stderr.String())
			}
		}
		for name, args := range map[string][]string{
			"no repo":          {"local", command},
			"empty repo":       {"local", command, "--repo="},
			"another option":   {"local", command, "--other", dir},
			"an argument more": {"local", command, "--repo", dir, "more"},
		} {
			var stdout, stderr bytes.Buffer
			if code := run(args, &stdout, &stderr, noEnv); code != 2 || !strings.Contains(stderr.String(), "usage:") {
				t.Errorf("%s, %s: exit %d, stderr %q, want the usage and 2", command, name, code, stderr.String())
			}
		}
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"local", "other", "--repo", dir}, &stdout, &stderr, noEnv); code != 2 || !strings.Contains(stderr.String(), "usage:") {
		t.Errorf("unknown command: exit %d, stderr %q", code, stderr.String())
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
	if code := runGate([]string{"mutation"}, &out, &errOut, noEnv); code != 2 || !strings.Contains(errOut.String(), "--report is required") {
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
	ok, reasons := proofVerifier{}.Verify(gitDir(t))
	if ok || !strings.HasPrefix(reasons, "MISSING ") || strings.Contains(reasons, "FAIL") {
		t.Errorf("ok = %v, reasons = %q", ok, reasons)
	}
}

func TestParseGateTests(t *testing.T) {
	o, err := parseTests([]string{"--report", "r", "--level", "full", "--reports", "d", "--base", "origin/main", "--repo", "x"})
	if err != nil {
		t.Fatal(err)
	}
	if o.Report != "r" || o.Level != "full" || o.Reports != "d" || o.Base != "origin/main" || o.Repo != "x" {
		t.Errorf("options = %+v", o)
	}
	if o, err = parseTests([]string{"--report", "r", "--level", "normal"}); err != nil || o.Repo != "." || o.Reports != "" || o.Base != "" {
		t.Errorf("defaults: options = %+v, err = %v", o, err)
	}
}

func TestParseGateTestsUsageErrors(t *testing.T) {
	bad := map[string][]string{
		"--report is required": {"--level", "full"},
		"--level is required":  {"--report", "r"},
		"unrecognized":         {"--report", "r", "--level", "full", "extra"},
	}
	for want, argv := range bad {
		if _, err := parseTests(argv); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v: err = %v, want %q", argv, err, want)
		}
	}
	if _, err := parseTests([]string{"--report", "r", "--level", "lite"}); err == nil {
		t.Error("level lite accepted")
	}
}

func TestRunGateTestsReadsCheckTasksFromTheEnvironment(t *testing.T) {
	dir := t.TempDir()
	report := dir + "/report.json"
	if err := os.WriteFile(report, []byte(`{"version":1,"status":"passed","tasks":[{"name":"test:a","status":"passed"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	getenv := func(k string) string { return map[string]string{"CHECK_TASKS": "lint test:a"}[k] }
	var out, errOut bytes.Buffer
	code := runGate([]string{"tests", "--report", report, "--level", "full"}, &out, &errOut, getenv)
	if code != 1 || out.String() != "NO REPORT test:a\nFAIL\n" {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out.String(), errOut.String())
	}
	out.Reset()
	if code = runGate([]string{"tests", "--report", report, "--level", "full"}, &out, &errOut, noEnv); code != 0 || out.String() != "PASS\n" {
		t.Errorf("no CHECK_TASKS: exit %d, stdout %q", code, out.String())
	}
}

func TestRunGateTestsUsageError(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := runGate([]string{"tests"}, &out, &errOut, noEnv); code != 2 || !strings.Contains(errOut.String(), "--report is required") {
		t.Errorf("code %d, stderr %q", code, errOut.String())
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
