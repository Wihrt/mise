// Package prek reads the hooks of a repository's prek configuration.
package prek

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"go.yaml.in/yaml/v3"

	"github.com/Wihrt/mise/harness/internal/domain/tooling"
)

// Reader reads the prek configuration at the root of a repository.
type Reader struct{}

// New builds the reader.
func New() *Reader { return &Reader{} }

type config struct {
	DefaultStages []string `yaml:"default_stages" toml:"default_stages"`
	Files         any      `yaml:"files" toml:"files"`
	Exclude       any      `yaml:"exclude" toml:"exclude"`
	Repos         []struct {
		Repo  string `yaml:"repo" toml:"repo"`
		Rev   string `yaml:"rev" toml:"rev"`
		Hooks []struct {
			ID           string   `yaml:"id" toml:"id"`
			Entry        string   `yaml:"entry" toml:"entry"`
			Stages       []string `yaml:"stages" toml:"stages"`
			Files        any      `yaml:"files" toml:"files"`
			Exclude      any      `yaml:"exclude" toml:"exclude"`
			Types        []string `yaml:"types" toml:"types"`
			TypesOr      []string `yaml:"types_or" toml:"types_or"`
			ExcludeTypes []string `yaml:"exclude_types" toml:"exclude_types"`
			AlwaysRun    bool     `yaml:"always_run" toml:"always_run"`
		} `yaml:"hooks" toml:"hooks"`
	} `yaml:"repos" toml:"repos"`
}

// pattern reads a `files` or `exclude`: a regular expression, or prek's `{glob: <glob or list of globs>}`.
// Any other form (a bare list, another key) is not read: the pattern is marked unreadable, for the hooks it
// applies to only. Checked with `prek validate-config` (prek 0.5.12): a bare list and an unknown key are errors.
func pattern(v any) (tooling.Pattern, bool) {
	switch x := v.(type) {
	case nil:
		return tooling.Pattern{}, false
	case string:
		return tooling.Pattern{Regexp: x}, x != ""
	case map[string]any:
		if g := globs(x["glob"]); len(g) > 0 && len(x) == 1 {
			return tooling.Pattern{Globs: g}, true
		}
	}
	return tooling.Pattern{Unreadable: true}, true
}

// globs reads a glob or a list of globs; nil when it is neither.
func globs(v any) []string {
	switch x := v.(type) {
	case string:
		return []string{x}
	case []any:
		var out []string
		for _, e := range x {
			g, ok := e.(string)
			if !ok {
				return nil
			}
			out = append(out, g)
		}
		return out
	}
	return nil
}

// patterns are the readable-or-not patterns among the given values, those that are set.
func patterns(values ...any) []tooling.Pattern {
	var out []tooling.Pattern
	for _, v := range values {
		if p, set := pattern(v); set {
			out = append(out, p)
		}
	}
	return out
}

// Read returns the hooks of the first of the configuration files that exists
// (in the order given; prek picks prek.toml, then .pre-commit-config.yaml, then .yml).
func (*Reader) Read(repo string, files []string) ([]tooling.Hook, error) {
	for _, name := range files {
		data, err := os.ReadFile(filepath.Join(repo, name)) //nolint:gosec // G304: the audit reads the repository it judges
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		hooks, err := Decode(name, data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		return hooks, nil
	}
	return nil, nil
}

// Decode reads the hooks of a configuration file, TOML when the name ends in .toml, YAML otherwise.
func Decode(name string, data []byte) ([]tooling.Hook, error) {
	var cfg config
	var err error
	if strings.HasSuffix(name, ".toml") {
		err = toml.Unmarshal(data, &cfg)
	} else {
		err = yaml.Unmarshal(data, &cfg)
	}
	if err != nil {
		return nil, err
	}
	var hooks []tooling.Hook
	for _, r := range cfg.Repos {
		for _, h := range r.Hooks {
			stages := h.Stages
			if stages == nil {
				stages = cfg.DefaultStages
			}
			hooks = append(hooks, tooling.Hook{Repo: r.Repo, ID: h.ID, Entry: h.Entry, Stages: stages, Rev: r.Rev,
				Selection: tooling.Selection{
					Include: patterns(cfg.Files, h.Files), Exclude: patterns(cfg.Exclude, h.Exclude),
					Types: h.Types, TypesOr: h.TypesOr, ExcludeTypes: h.ExcludeTypes, AlwaysRun: h.AlwaysRun,
				}})
		}
	}
	return hooks, nil
}
