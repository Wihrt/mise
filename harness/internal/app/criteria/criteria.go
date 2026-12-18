// Package criteria checks that every acceptance criterion is in the registry and proved by a file that cites it.
package criteria

import (
	"fmt"
	"path/filepath"
	"unicode/utf8"

	"github.com/Wihrt/mise/harness/internal/domain/criteria"
)

// MaxFileSize is the size over which a tracked file is not read.
const MaxFileSize = 1 << 20

// Tracked lists the files git tracks.
type Tracked interface {
	TrackedFiles(dir string) ([]string, error)
}

// Reader reads a file as it is, at most max bytes of it.
type Reader interface {
	ReadRaw(path string, max int64) (string, error)
}

// Changes lists the files changed since a base revision.
type Changes interface {
	ChangedFiles(dir, base string) ([]string, error)
}

// Service reads the tracked files of a repository and judges its criteria.
type Service struct {
	Tracked Tracked
	Files   Reader
	Changes Changes
	// IsFile reports whether a path is a file of the tree.
	IsFile func(path string) bool
}

// Run returns the violations, with a base only those that involve a file changed since, and the number of
// planned criteria.
func (s Service) Run(dir, base string) ([]criteria.Violation, int, error) {
	tracked, err := s.Tracked.TrackedFiles(dir)
	if err != nil {
		return nil, 0, fmt.Errorf("list tracked files: %w", err)
	}
	in := criteria.Input{Files: map[string]bool{}, Dirs: map[string]bool{}}
	for _, p := range tracked {
		for i, c := range p {
			if c == '/' {
				in.Dirs[p[:i]] = true
			}
		}
		full := filepath.Join(dir, p)
		if !s.IsFile(full) {
			continue
		}
		in.Files[p] = true
		text, err := s.Files.ReadRaw(full, MaxFileSize+1)
		if err != nil {
			return nil, 0, fmt.Errorf("read %s: %w", p, err)
		}
		if len(text) > MaxFileSize || !utf8.ValidString(text) {
			continue
		}
		if p == criteria.RegistryFile {
			reg := criteria.ParseRegistry(text)
			in.Registry = &reg
		}
		if criteria.IsPlan(p) {
			if in.Named == nil {
				in.Named = map[string]map[criteria.ID]bool{}
			}
			in.Named[p] = map[criteria.ID]bool{}
			for _, id := range criteria.NamedIDs(text) {
				in.Named[p][id] = true
			}
		}
		if criteria.IsDefinitionSource(p) {
			in.Definitions = append(in.Definitions, criteria.ParseDefinitions(p, text)...)
		}
		in.Citations = append(in.Citations, criteria.FindCitations(p, text)...)
	}
	planned := 0
	if in.Registry != nil {
		planned = in.Registry.Planned()
	}
	violations := criteria.Check(in)
	if base == "" {
		return violations, planned, nil
	}
	changed, err := s.Changes.ChangedFiles(dir, base)
	if err != nil {
		return nil, 0, fmt.Errorf("changed files since %s: %w", base, err)
	}
	return criteria.Select(violations, changed), planned, nil
}
