package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func taskEnv(dir, task string) func(string) string {
	return func(name string) string {
		return map[string]string{"CHECK_REPORT_DIR": dir, "MISE_TASK_NAME": task}[name]
	}
}

func written(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path) //nolint:gosec // G304: a file of the test's own folder
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(data)
}

func TestGateVerdictWritesTheVerdictOfTheTask(t *testing.T) {
	dir := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := run([]string{"gate", "verdict", "--pass", "nothing to mutate since x"}, &stdout, &stderr, taskEnv(dir, "mutation:helm:demo"))
	if code != 0 || stdout.String() != "nothing to mutate since x\nPASS\n" {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
	}
	if got := written(t, filepath.Join(dir, "mutation-helm-demo.verdict")); got != "PASS\n" {
		t.Errorf("verdict %q", got)
	}
}

func TestGateVerdictOutsideATaskOfAPassWritesNothing(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for _, env := range []func(string) string{taskEnv("", "mutation:a"), taskEnv(dir, "")} {
		var stdout, stderr bytes.Buffer
		if code := run([]string{"gate", "verdict", "--pass", "x"}, &stdout, &stderr, env); code != 0 {
			t.Errorf("exit %d, stderr %q", code, stderr.String())
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("wrote %v", entries)
	}
}

func TestGateVerdictKeepsAFailure(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "mutation-a.verdict")
	if err := os.WriteFile(file, []byte("FAIL\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	run([]string{"gate", "verdict", "--pass", "x"}, &stdout, &stderr, taskEnv(dir, "mutation:a"))
	if got := written(t, file); got != "FAIL\n" {
		t.Errorf("verdict %q", got)
	}
}

func TestGateVerdictRefusesWhatItCannotDo(t *testing.T) {
	for _, args := range [][]string{{"gate", "verdict"}, {"gate", "verdict", "--pass", ""}, {"gate", "verdict", "--pass", "x", "y"}, {"gate", "verdict", "--nope"}} {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr, noEnv); code != 2 {
			t.Errorf("%v: exit %d", args, code)
		}
	}
	var stdout, stderr bytes.Buffer
	missing := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(missing, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"gate", "verdict", "--pass", "x"}, &stdout, &stderr, taskEnv(missing, "mutation:a")); code != 2 {
		t.Errorf("unwritable folder: exit %d", code)
	}
}

func TestGateMutationWritesItsVerdict(t *testing.T) {
	for name, c := range map[string]struct {
		report string
		code   int
		want   string
	}{
		"pass":       {`{"files":[]}`, 0, "PASS\n"},
		"lived":      {`{"files":[{"file_name":"a.go","mutations":[{"status":"LIVED","line":1,"column":1,"type":"X"}]}],"mutants_lived":1,"mutants_total":1}`, 1, "FAIL\n"},
		"unreadable": {`{`, 2, "FAIL\n"},
	} {
		dir := t.TempDir()
		report := filepath.Join(dir, "r.json")
		if err := os.WriteFile(report, []byte(c.report), 0o600); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		code := run([]string{"gate", "mutation", "--report", report, "--repo", dir}, &stdout, &stderr, taskEnv(dir, "mutation:go"))
		if got := written(t, filepath.Join(dir, "mutation-go.verdict")); code != c.code || got != c.want {
			t.Errorf("%s: exit %d, verdict %q\n%s", name, code, got, stdout.String())
		}
	}
}

func TestGateMutationFailsWhenItCannotWriteItsVerdict(t *testing.T) {
	dir := t.TempDir()
	report := filepath.Join(dir, "r.json")
	if err := os.WriteFile(report, []byte(`{"files":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"gate", "mutation", "--report", report, "--repo", dir}, &stdout, &stderr, taskEnv(report, "mutation:go")); code != 2 {
		t.Errorf("exit %d, stderr %q", code, stderr.String())
	}
}

func TestAFailureReplacesAPass(t *testing.T) {
	dir := t.TempDir()
	env := taskEnv(dir, "mutation:a")
	var stdout, stderr bytes.Buffer
	run([]string{"gate", "verdict", "--pass", "x"}, &stdout, &stderr, env)
	run([]string{"gate", "mutation", "--report", filepath.Join(dir, "none.json")}, &stdout, &stderr, env)
	if got := written(t, filepath.Join(dir, "mutation-a.verdict")); got != "FAIL\n" {
		t.Errorf("verdict %q", got)
	}
}
