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
	Repos         []struct {
		Repo  string `yaml:"repo" toml:"repo"`
		Hooks []struct {
			ID      string   `yaml:"id" toml:"id"`
			Entry   string   `yaml:"entry" toml:"entry"`
			Stages  []string `yaml:"stages" toml:"stages"`
			Files   string   `yaml:"files" toml:"files"`
			Exclude string   `yaml:"exclude" toml:"exclude"`
			Types   []string `yaml:"types" toml:"types"`
			TypesOr []string `yaml:"types_or" toml:"types_or"`
		} `yaml:"hooks" toml:"hooks"`
	} `yaml:"repos" toml:"repos"`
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
			hooks = append(hooks, tooling.Hook{Repo: r.Repo, ID: h.ID, Entry: h.Entry, Stages: stages, Files: h.Files, Exclude: h.Exclude, Types: h.Types, TypesOr: h.TypesOr})
		}
	}
	return hooks, nil
}
