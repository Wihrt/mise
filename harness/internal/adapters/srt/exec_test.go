package srt

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestExecRunsSrtWithTheSettingsFile(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "srt"), []byte("#!/bin/sh\n"), 0o700); err != nil { //nolint:gosec // G306: a fake executable
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	var gotPath string
	var gotArgv, gotEnv []string
	l := &Launcher{exec: func(path string, argv, env []string) error {
		gotPath, gotArgv, gotEnv = path, argv, env
		return nil
	}}
	if err := l.Exec([]byte(`{"a":1}`), []string{"git", "status"}, []string{"K=V"}); err != nil {
		t.Fatal(err)
	}
	if gotPath != filepath.Join(bin, "srt") {
		t.Errorf("path = %q", gotPath)
	}
	if len(gotArgv) != 5 || gotArgv[0] != "srt" || gotArgv[1] != "--settings" || !slices.Equal(gotArgv[3:], []string{"git", "status"}) {
		t.Fatalf("argv = %v", gotArgv)
	}
	t.Cleanup(func() { _ = os.Remove(gotArgv[2]) })
	if data, err := os.ReadFile(gotArgv[2]); err != nil || string(data) != `{"a":1}` {
		t.Errorf("settings file = %q, %v", data, err)
	}
	if !slices.Equal(gotEnv, []string{"K=V"}) {
		t.Errorf("env = %v", gotEnv)
	}
}

func TestExecFailsWhenSrtIsNotOnPath(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	called := false
	l := &Launcher{exec: func(string, []string, []string) error { called = true; return nil }}
	if err := l.Exec(nil, []string{"x"}, nil); err == nil || called {
		t.Errorf("err = %v, exec called = %v; want an error and no exec", err, called)
	}
}

func TestExistsLooksTheCommandUpOnPath(t *testing.T) {
	l := NewLauncher()
	if !l.Exists("sh") || l.Exists("no-such-command-here") {
		t.Errorf("Exists(sh) = %v, Exists(missing) = %v", l.Exists("sh"), l.Exists("no-such-command-here"))
	}
}

func TestTempDirIsAnExistingDirectory(t *testing.T) {
	dir, err := NewLauncher().TempDir()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(dir) })
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Errorf("TempDir %q: %v", dir, err)
	}
}

func TestChildrenListsTheNamesInsideADirectory(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"b", "a"} {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	l := NewLauncher()
	if got := l.Children(dir); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("Children = %v", got)
	}
	if got := l.Children(filepath.Join(dir, "missing")); got != nil {
		t.Errorf("Children of a missing dir = %v, want none", got)
	}
}
