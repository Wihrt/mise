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
	if len(gotArgv) != 6 || gotArgv[0] != "srt" || gotArgv[1] != "--settings" || !slices.Equal(gotArgv[3:], []string{"--", "git", "status"}) {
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

func TestPresentAndWriteFile(t *testing.T) {
	dir := t.TempDir()
	l := NewLauncher()
	path, err := l.WriteFile(dir, "x", "content")
	if err != nil || path != filepath.Join(dir, "x") {
		t.Fatalf("WriteFile = %q, %v", path, err)
	}
	if data, _ := os.ReadFile(path); string(data) != "content" { //nolint:gosec // G304: test file
		t.Errorf("content = %q", data)
	}
	if !l.Present(path) || l.Present(filepath.Join(dir, "none")) {
		t.Errorf("Present wrong")
	}
}

func TestGlobalExcludesReadsTheConfiguredFileElseTheXdgOne(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xdg"))
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, "gitconfig"))
	l := NewLauncher()
	if got := l.GlobalExcludes(); got != "" {
		t.Errorf("without any file: %q", got)
	}
	if err := os.MkdirAll(filepath.Join(home, "xdg", "git"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "xdg", "git", "ignore"), []byte("xdg\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := l.GlobalExcludes(); got != "xdg\n" {
		t.Errorf("xdg: %q", got)
	}
	own := filepath.Join(home, "own")
	if err := os.WriteFile(own, []byte("own\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "gitconfig"), []byte("[core]\n\texcludesFile = "+own+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := l.GlobalExcludes(); got != "own\n" {
		t.Errorf("configured: %q", got)
	}
}

func TestMakeDirCreatesTheParentsToo(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a", "b")
	if err := NewLauncher().MakeDir(dir); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Errorf("MakeDir %q: %v", dir, err)
	}
}
