package mise

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestGoEnvAddsCount1(t *testing.T) {
	tests := []struct {
		name string
		in   []string
		want string
	}{
		{"unset", []string{"A=1"}, "GOFLAGS=-count=1"},
		{"other flag", []string{"GOFLAGS=-mod=mod"}, "GOFLAGS=-mod=mod -count=1"},
		{"already there", []string{"GOFLAGS=-count=1 -mod=mod"}, "GOFLAGS=-count=1 -mod=mod"},
	}
	for _, tt := range tests {
		got := goEnv(tt.in)
		if got[len(got)-1] != tt.want {
			t.Errorf("%s: %v, want last %q", tt.name, got, tt.want)
		}
		if tt.name == "unset" && !slices.Contains(got, "A=1") {
			t.Errorf("unset: other variables are kept, got %v", got)
		}
	}
}

// fakeMise puts a `mise` script that runs body first in the PATH.
func scriptMise(t *testing.T, body string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "mise"), []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil { //nolint:gosec // a test script
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

func TestStreamCopiesTheOutputAndReturnsTheExitCode(t *testing.T) {
	scriptMise(t, `echo "args: $*"; echo "base=$MUTATION_BASE" >&2; pwd; exit 3`)
	dir := t.TempDir()
	var out bytes.Buffer
	code := (&Runner{environ: []string{"MUTATION_BASE=main"}}).Stream(dir, "check", []string{"-v"}, &out)
	real, _ := filepath.EvalSymlinks(dir)
	want := "args: run check -v\nbase=main\n" + real + "\n"
	if code != 3 || out.String() != want {
		t.Errorf("exit %d, output %q, want %q", code, out.String(), want)
	}
}

func TestStreamSucceeds(t *testing.T) {
	scriptMise(t, "exit 0")
	if code := (&Runner{}).Stream(t.TempDir(), "check", nil, io.Discard); code != 0 {
		t.Errorf("exit %d", code)
	}
}

func TestStreamWithoutMise(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if code := (&Runner{}).Stream(t.TempDir(), "check", nil, io.Discard); code != 127 {
		t.Errorf("exit %d, want 127", code)
	}
}

func TestStreamMiseThatCannotRun(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "mise"), []byte("#!/nonexistent\n"), 0o700); err != nil { //nolint:gosec // a test script
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	if code := (&Runner{}).Stream(t.TempDir(), "check", nil, io.Discard); code != 127 {
		t.Errorf("exit %d, want 127", code)
	}
}
