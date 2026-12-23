package quality

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
)

// memFiles is a file system in memory: the files by path.
type memFiles struct {
	files map[string]string
	temps int
	// readOnly are the files that cannot be written.
	readOnly []string
	// links are the symbolic links, by path.
	links map[string]string
}

var errNoFile = errors.New("no such file")

func (m *memFiles) IsCharDevice(string) bool { return false }
func (m *memFiles) Resolve(p string) string {
	if target, ok := m.links[p]; ok {
		return target
	}
	return p
}
func (m *memFiles) Exists(p string) bool {
	names, _ := m.Names(p)
	_, ok := m.files[p]
	return ok || len(names) > 0
}
func (m *memFiles) Put(p, content string) error { return m.write(p, content) }

func (m *memFiles) Append(p, content string) error { return m.write(p, m.files[p]+content) }

func (m *memFiles) write(p, content string) error {
	if slices.Contains(m.readOnly, p) {
		return errors.New("read-only file")
	}
	m.files[p] = content
	return nil
}

func (m *memFiles) Read(p string) (string, error) {
	if content, ok := m.files[p]; ok {
		return content, nil
	}
	return "", errNoFile
}

func (m *memFiles) ReadLimited(p string, _ int64) (string, error) { return m.Read(p) }

func (m *memFiles) Names(dir string) ([]string, error) {
	var names []string
	for p := range m.files {
		if rest, ok := strings.CutPrefix(p, dir+"/"); ok {
			name, _, _ := strings.Cut(rest, "/")
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}

func (m *memFiles) List(dir string) ([]string, error) {
	names, _ := m.Names(dir)
	var out []string
	for _, n := range names {
		if strings.HasSuffix(n, ".xml") {
			out = append(out, path.Join(dir, n))
		}
	}
	return out, nil
}

func (m *memFiles) RemoveAll(p string) error {
	for name := range m.files {
		if name == p || strings.HasPrefix(name, p+"/") {
			delete(m.files, name)
		}
	}
	return nil
}

func (m *memFiles) TempDir() (string, error) {
	m.temps++
	return fmt.Sprintf("/tmp/pass-%d", m.temps), nil
}
