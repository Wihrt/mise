// Package fsys gives the gates the local file system.
package fsys

import (
	"errors"
	"fmt"
	"io"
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

// ReadRaw returns the first max bytes of a file as they are, invalid UTF-8 kept: the caller judges what it reads.
func (*Files) ReadRaw(path string, max int64) (text string, err error) {
	f, err := os.Open(path) //nolint:gosec // G304: the gate reads the files of the repository it judges
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	data, err := io.ReadAll(io.LimitReader(f, max))
	return string(data), err
}

// ErrTooLarge is the error of ReadLimited for a file over the limit.
var ErrTooLarge = errors.New("file too large")

// ReadLimited returns the content of a file of at most max bytes, invalid UTF-8 replaced; a larger file is not read.
func (*Files) ReadLimited(path string, max int64) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if info.Size() > max {
		return "", fmt.Errorf("%w: %d bytes, the limit is %d", ErrTooLarge, info.Size(), max)
	}
	data, err := os.ReadFile(path) //nolint:gosec // G304: a report the pass's own suites wrote
	return strings.ToValidUTF8(string(data), "�"), err
}

// ReadTail returns the last max bytes of a file, from the start of a line when the file was cut, invalid UTF-8
// replaced. The log of a pass can be large: only its end is read.
func (*Files) ReadTail(path string, max int64) (content string, err error) {
	f, err := os.Open(path) //nolint:gosec // G304: the log the pass wrote
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	cut := info.Size() > max
	if cut {
		if _, err = f.Seek(-max, io.SeekEnd); err != nil {
			return "", err
		}
	}
	data, err := io.ReadAll(f)
	text := strings.ToValidUTF8(string(data), "�")
	if cut {
		if _, rest, found := strings.Cut(text, "\n"); found {
			text = rest
		}
	}
	return text, err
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

// MkdirAll creates a folder and the ones above it.
func (*Files) MkdirAll(path string) error { return os.MkdirAll(path, 0o750) }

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

// IsCharDevice reports whether path is itself a character device (a symbolic link is not followed). A path
// that cannot be read is not one.
func (*Files) IsCharDevice(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&(os.ModeDevice|os.ModeCharDevice) == os.ModeDevice|os.ModeCharDevice
}

// Names lists the entries of a folder; a folder that does not exist has none.
func (*Files) Names(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names, err
}

// RemoveAll deletes a file or a folder and what it holds; a missing one is fine.
func (*Files) RemoveAll(path string) error { return os.RemoveAll(path) }

// TempDir creates a new empty folder under the system's.
func (*Files) TempDir() (string, error) { return os.MkdirTemp("", "qg-") }
