package srt

import (
	"fmt"
	"os"
	"os/exec"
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
	return l.exec(srt, append([]string{"srt", "--settings", file.Name()}, command...), env)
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
