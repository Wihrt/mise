package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	appcriteria "github.com/Wihrt/mise/harness/internal/app/criteria"
)

func criteriaRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "."}, {"-c", "user.email=a@b", "-c", "user.name=a", "commit", "-q", "-m", "base"}} {
		if out, err := exec.CommandContext(context.Background(), "git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil { //nolint:gosec // G204: fixed test arguments
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return dir
}

func TestRunCriteriaPass(t *testing.T) {
	dir := criteriaRepo(t, map[string]string{"TESTS.md": "**ABC-001 T**\n- Implemented by: `a_test.go`\n", "a_test.go": "// [ABC-001]\n"})
	var out bytes.Buffer
	if code := runCriteria([]string{"--repo", dir}, &out, &out); code != 0 || out.String() != "PASS\n" {
		t.Errorf("code = %d, output = %q", code, out.String())
	}
}

func TestRunCriteriaFail(t *testing.T) {
	dir := criteriaRepo(t, map[string]string{"TESTS.md": "**ABC-001 T**\n- Implemented by: `a_test.go`\n", "a_test.go": "// [ABC-001]\n", "b.mjs": "[ABC-099]\n"})
	var out bytes.Buffer
	if code := runCriteria([]string{"--repo", dir}, &out, &out); code != 1 || out.String() != "b.mjs:1: ABC-099: cited but not in TESTS.md\nFAIL\n" {
		t.Errorf("code = %d, output = %q", code, out.String())
	}
}

func TestRunCriteriaErrors(t *testing.T) {
	dir := criteriaRepo(t, map[string]string{"a": "x"})
	for name, args := range map[string][]string{
		"not a repository": {"--repo", t.TempDir()},
		"unknown base":     {"--repo", dir, "--base", "nope"},
	} {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			if code := runCriteria(args, &out, &out); code != 2 || !strings.HasPrefix(out.String(), "ERROR ") {
				t.Errorf("code = %d, output = %q", code, out.String())
			}
		})
	}
	var out bytes.Buffer
	if code := runCriteria([]string{"--nope"}, &out, &out); code != 2 {
		t.Errorf("bad flag: code = %d", code)
	}
}

func TestRunCriteriaIgnoresDeletedAndNonRegularFiles(t *testing.T) {
	dir := criteriaRepo(t, map[string]string{"gone.txt": "x", "keep.txt": "y"})
	if err := os.Remove(filepath.Join(dir, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if code := runCriteria([]string{"--repo", dir}, &out, &out); code != 0 {
		t.Errorf("code = %d, output = %q", code, out.String())
	}
}

func TestBoundedReaderReadsAsIsUpToTheLimit(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(p, []byte("a\xffb"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := boundedReader{}.Read(p)
	if err != nil || got != "a\xffb" {
		t.Errorf("Read = %q, %v; want the bytes as they are", got, err)
	}
	if err := os.WriteFile(p, bytes.Repeat([]byte("x"), appcriteria.MaxFileSize+100), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = boundedReader{}.Read(p)
	if err != nil || len(got) != appcriteria.MaxFileSize+1 {
		t.Errorf("Read of a large file = %d bytes, %v; want %d", len(got), err, appcriteria.MaxFileSize+1)
	}
	if _, err := (boundedReader{}).Read(p + "-none"); err == nil {
		t.Error("want an error for a missing file")
	}
}
