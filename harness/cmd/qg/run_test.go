package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRunCommandUsage(t *testing.T) {
	for _, args := range [][]string{{"run"}, {"run", "--base", "x", "y"}, {"run", "--nope"}} {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr, noEnv); code != 2 || !strings.HasSuffix(stdout.String(), "FAIL\n") {
			t.Errorf("%v: exit %d, stdout %q", args, code, stdout.String())
		}
	}
}

// gitIn runs git in dir for a fixture.
func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	full := append([]string{"-C", dir, "-c", "user.name=a", "-c", "user.email=a@b", "-c", "commit.gpgsign=false"}, args...)
	if out, err := exec.CommandContext(t.Context(), "git", full...).CombinedOutput(); err != nil { //nolint:gosec // G204: fixture commands
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// The command over a real repository and a fake mise: every adapter is wired, and the registry is judged.
func TestRunCommandPlaysEveryControl(t *testing.T) {
	bin, repo := t.TempDir(), t.TempDir()
	// mise env answers the tasks; mise run writes the report and the JUnit of the suite.
	fake := `#!/bin/sh
if [ "$1" = config ] || [ "$1" = tasks ]; then echo '[]'; exit 0; fi
if [ "$2" = --json-extended ]; then echo '{}'; exit 0; fi
if [ "$1" = env ]; then echo '{"CHECK_TASKS":"test:a"}'; exit 0; fi
` +
		"while [ $# -gt 0 ]; do\n" +
		"  if [ \"$1\" = --report-file ]; then\n" +
		"    echo '{\"version\":1,\"status\":\"passed\",\"tasks\":[{\"name\":\"test:a\",\"status\":\"passed\",\"exit_code\":0}]}' >\"$2\"\n" +
		"    echo '<testsuite><testcase name=\"T1\"/></testsuite>' >\"$CHECK_REPORT_DIR/test-a.xml\"\n" +
		"  fi\n" +
		"  shift\n" +
		"done\n"
	if err := os.WriteFile(filepath.Join(bin, "mise"), []byte(fake), 0o700); err != nil { //nolint:gosec // G306: a script
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	for _, name := range []string{"CHECK_TASKS", "CHECK_ENV", "CHECK_DOWN", "CHECK_REPORT_DIR", "CHECK_JUNIT", "CHECK_BASE", "CHECK_LEVEL", "GITHUB_ACTIONS", "GITHUB_STEP_SUMMARY", "GITLAB_CI"} {
		t.Setenv(name, "")
	}
	gitIn(t, repo, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, ".gitignore"), []byte(".tdd/\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitIn(t, repo, "add", "-A")
	gitIn(t, repo, "commit", "-q", "-m", "chore(x): base")

	var stdout, stderr bytes.Buffer
	code := run([]string{"run", "--base", "main", "--repo", repo}, &stdout, &stderr, os.Getenv)
	out := stdout.String()
	if code != 0 || !strings.HasSuffix(out, "PASS\n") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	for _, l := range []string{"PASS rules", "PASS criteria", "PASS test:a", "PASS tests gate", "PASS complexity", "PASS test code", "PASS bodies",
		"quality-gate total"} {
		if !strings.Contains(out, l) {
			t.Errorf("output lacks %q:\n%s", l, out)
		}
	}

	// A registry that names a file which is not there is refused.
	registry := "# Registry\n\n## `docs/x.md`\n\n**DEM-001 x**\n- Implemented by: `gone_test.go`\n"
	if err := os.WriteFile(filepath.Join(repo, "TESTS.md"), []byte(registry), 0o600); err != nil {
		t.Fatal(err)
	}
	gitIn(t, repo, "add", "-A")
	gitIn(t, repo, "commit", "-q", "-m", "docs(x): registry")
	stdout.Reset()
	code = run([]string{"run", "--base", "main", "--repo", repo}, &stdout, &stderr, os.Getenv)
	if code != 1 || !strings.Contains(stdout.String(), "FAIL criteria") || !strings.Contains(stdout.String(), "DEM-001") {
		t.Errorf("exit %d:\n%s", code, stdout.String())
	}
}

func TestParseRunRefusesAFlagItDoesNotKnowAfterTheBase(t *testing.T) {
	if _, err := parseRun([]string{"--base", "main", "--nope"}); err == nil {
		t.Error("an unknown flag is accepted")
	}
	o, err := parseRun([]string{"--base", "main"})
	if err != nil || o.Base != "main" || o.Repo != "." {
		t.Errorf("%+v, %v", o, err)
	}
}

func TestRunCommandReadsTheExceptionsOfStackToml(t *testing.T) {
	deps := qualityDeps(t.Context(), &bytes.Buffer{}, &bytes.Buffer{}, noEnv)
	repo := t.TempDir()
	stack := "[exceptions.tests]\n\"test:a\" = \"no JUnit\"\n"
	if err := os.WriteFile(filepath.Join(repo, "stack.toml"), []byte(stack), 0o600); err != nil {
		t.Fatal(err)
	}
	gitIn(t, repo, "init", "-q", "-b", "main")
	gitIn(t, repo, "add", "-A")
	gitIn(t, repo, "commit", "-q", "-m", "chore(x): base")
	// What no commit holds covers nothing.
	if err := os.WriteFile(filepath.Join(repo, "stack.toml"), []byte("[exceptions.tests]\n\"test:b\" = \"x\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	exceptions, err := deps.Exceptions(repo, "HEAD")
	if err != nil || exceptions["test:a"] != "no JUnit" {
		t.Errorf("%v, %v", exceptions, err)
	}
}

// A child left behind by a task must write nothing after the verdict: the tasks do not get the output file of qg.
func TestRunCommandEndsWithItsVerdictWhenATaskLeavesAChild(t *testing.T) {
	bin, repo := t.TempDir(), t.TempDir()
	fake := `#!/bin/sh
if [ "$1" = config ] || [ "$1" = tasks ]; then echo '[]'; exit 0; fi
if [ "$2" = --json-extended ]; then echo '{}'; exit 0; fi
if [ "$1" = env ]; then echo '{"CHECK_TASKS":"test:a","CHECK_DOWN":"stop"}'; exit 0; fi
(sleep 1; echo PASS) &
exit 1
`
	if err := os.WriteFile(filepath.Join(bin, "mise"), []byte(fake), 0o700); err != nil { //nolint:gosec // G306: a script
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	for _, name := range []string{"CHECK_TASKS", "CHECK_ENV", "CHECK_DOWN", "CHECK_REPORT_DIR", "CHECK_JUNIT", "CHECK_BASE", "CHECK_LEVEL", "GITHUB_ACTIONS", "GITHUB_STEP_SUMMARY", "GITLAB_CI"} {
		t.Setenv(name, "")
	}
	gitIn(t, repo, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, ".gitignore"), []byte(".tdd/\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitIn(t, repo, "add", "-A")
	gitIn(t, repo, "commit", "-q", "-m", "chore(x): base")
	out, err := os.Create(filepath.Join(t.TempDir(), "out")) //nolint:gosec // G304: a file of the test
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = out.Close() }()
	code := run([]string{"run", "--base", "main", "--repo", repo}, out, out, os.Getenv)
	time.Sleep(1500 * time.Millisecond)
	if got := written(t, out.Name()); code != 2 || !strings.HasSuffix(got, "\nFAIL\n") {
		t.Errorf("exit %d:\n%s", code, got)
	}
}
