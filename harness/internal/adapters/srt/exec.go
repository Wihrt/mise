package srt

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// Launcher starts commands under srt, found on PATH.
type Launcher struct {
	exec func(path string, argv, env []string) error
}

// NewLauncher builds the adapter; Exec replaces the current process.
func NewLauncher() *Launcher {
	return &Launcher{exec: syscall.Exec}
}

// TempDir creates a directory for the TMPDIR of the sandboxed command.
func (l *Launcher) TempDir() (string, error) {
	return os.MkdirTemp("", "harness-barrier-")
}

// MakeDir creates dir and its parents: srt leaves a write path that does not exist closed.
func (l *Launcher) MakeDir(dir string) error {
	return os.MkdirAll(dir, 0o750)
}

// Exists reports whether command is on PATH.
func (l *Launcher) Exists(command string) bool {
	_, err := exec.LookPath(command)
	return err == nil
}

// Exec writes the settings to a temporary file and replaces the process by srt running command with them.
func (l *Launcher) Exec(settings []byte, command, env []string) error {
	srt, err := exec.LookPath("srt")
	if err != nil {
		return err
	}
	file, err := os.CreateTemp("", "harness-srt-*.json")
	if err != nil {
		return err
	}
	if _, err := file.Write(settings); err != nil {
		_ = file.Close()
		return fmt.Errorf("write settings: %w", err)
	}
	if err := file.Close(); err != nil {
		return err
	}
	return l.exec(srt, append([]string{"srt", "--settings", file.Name(), "--"}, command...), env)
}

// Children lists the names inside dir; none when it cannot be read.
func (l *Launcher) Children(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	return names
}

// Present reports whether something exists at path.
func (l *Launcher) Present(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// WriteFile writes content to dir/name and returns its path.
func (l *Launcher) WriteFile(dir, name, content string) (string, error) {
	path := filepath.Join(dir, name)
	return path, os.WriteFile(path, []byte(content), 0o600)
}

// GlobalExcludes is the content of the user's global git ignore file: core.excludesFile, else git's default
// $XDG_CONFIG_HOME/git/ignore; empty when there is none.
func (l *Launcher) GlobalExcludes() string {
	path, _ := exec.CommandContext(context.Background(), "git", "config", "--get", "--type=path", "core.excludesFile").Output() //nolint:gosec // G204: fixed arguments
	file := strings.TrimSpace(string(path))
	if file == "" {
		base := os.Getenv("XDG_CONFIG_HOME")
		if base == "" {
			home, _ := os.UserHomeDir()
			base = filepath.Join(home, ".config")
		}
		file = filepath.Join(base, "git", "ignore")
	}
	content, _ := os.ReadFile(file) //nolint:gosec // G304: the user's own ignore file
	return string(content)
}
