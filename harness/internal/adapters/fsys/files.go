// Package fsys gives the gates the local file system.
package fsys

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Files reads and writes local files.
type Files struct{}

// New builds the adapter.
func New() *Files { return &Files{} }

// Read returns the content of a file, invalid UTF-8 replaced.
func (*Files) Read(path string) (string, error) {
	data, err := os.ReadFile(path) //nolint:gosec // G304: the gate reads the files of the repository it judges
	return strings.ToValidUTF8(string(data), "�"), err
}

// Write replaces the content of a file.
func (*Files) Write(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o644) //nolint:gosec // G306: COVERAGE.md is committed, not secret
}

// Put writes a file, creating its folder.
func (*Files) Put(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644) //nolint:gosec // G306: the proof is not secret
}

// Append adds to the end of a file, creating it: the job summary of a CI is shared by every step.
func (*Files) Append(path, content string) (err error) {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644) //nolint:gosec // G302, G304: the path is the CI's own summary file, not secret
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	_, err = f.WriteString(content)
	return err
}

// List names the .xml files directly in a folder, sorted; a folder that does not exist has none.
func (*Files) List(dir string) ([]string, error) {
	return filepath.Glob(filepath.Join(dir, "*.xml"))
}

// IsFile reports a regular file.
func (*Files) IsFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// Exists reports a file or a directory.
func (*Files) Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// HasNamed reports a file called name at any depth below dir; .git is not searched.
func (*Files) HasNamed(dir, name string) bool {
	found := false
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if !d.IsDir() && d.Name() == name {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

// Remove deletes a file; a missing file is fine.
func (*Files) Remove(path string) { _ = os.Remove(path) }

// Resolve makes a path absolute, symbolic links followed.
func (*Files) Resolve(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return real
	}
	return abs
}
