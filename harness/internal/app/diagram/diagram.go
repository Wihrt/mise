// Package diagram compares the diagram a spec draws with the one the code has.
package diagram

import (
	"fmt"

	"github.com/Wihrt/mise/harness/internal/domain/diagram"
	"github.com/Wihrt/mise/harness/internal/domain/layout"
)

// Extractor reads the diagram of the code in dir.
type Extractor interface {
	Extract(dir string) (diagram.Extraction, error)
}

// Changes lists the files changed since a base revision.
type Changes interface {
	ChangedFiles(dir, base string) ([]string, error)
}

// Service reads the code of a repository and compares it to a spec.
type Service struct {
	// Extractors are indexed by stack skill: stack-go-app, stack-py-app.
	Extractors map[string]Extractor
	Changes    Changes
	// Has reports whether a path relative to the repository exists.
	Has func(rel string) bool
}

// Run returns the actual diagram, restricted to the perimeter, and its gaps against the spec.
func (s Service) Run(dir, specMarkdown, base string) (string, []diagram.Gap, error) {
	spec, err := diagram.ParseSpec(specMarkdown)
	if err != nil {
		return "", nil, err
	}
	got, scope, err := s.read(dir, spec, base)
	if err != nil {
		return "", nil, err
	}
	return diagram.Render(diagram.Restrict(got.Diagram, scope)), diagram.Compare(spec, got.Diagram, scope), nil
}

// Actual returns the actual diagram restricted to the files changed since base.
func (s Service) Actual(dir, base string) (string, error) {
	got, scope, err := s.read(dir, diagram.New(), base)
	if err != nil {
		return "", err
	}
	return diagram.Render(diagram.Restrict(got.Diagram, scope)), nil
}

func (s Service) read(dir string, spec diagram.Diagram, base string) (diagram.Extraction, diagram.Scope, error) {
	extractors, err := s.extractors()
	if err != nil {
		return diagram.Extraction{}, diagram.Scope{}, err
	}
	changed, err := s.Changes.ChangedFiles(dir, base)
	if err != nil {
		return diagram.Extraction{}, diagram.Scope{}, err
	}
	got := diagram.Extraction{Diagram: diagram.New(), Files: map[string][]string{}}
	for _, extractor := range extractors {
		one, err := extractor.Extract(dir)
		if err != nil {
			return diagram.Extraction{}, diagram.Scope{}, err
		}
		got = got.Merge(one)
	}
	return got, diagram.ScopeOf(spec, got, changed), nil
}

func (s Service) extractors() ([]Extractor, error) {
	lines := layout.Detect(s.Has, ".")
	var found []Extractor
	for _, l := range lines {
		if e, ok := s.Extractors[l.Stack]; ok {
			found = append(found, e)
		}
	}
	if len(found) == 0 {
		return nil, fmt.Errorf("no diagram extractor for the stack of the repository (%s)", lines[0].Stack)
	}
	return found, nil
}
