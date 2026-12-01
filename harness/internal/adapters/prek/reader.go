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
	Repos []struct {
		Repo  string `yaml:"repo" toml:"repo"`
		Hooks []struct {
			ID    string `yaml:"id" toml:"id"`
			Entry string `yaml:"entry" toml:"entry"`
		} `yaml:"hooks" toml:"hooks"`
	} `yaml:"repos" toml:"repos"`
}

// Read returns the hooks of the first configuration prek would pick (prek.toml,
// .pre-commit-config.yaml, .pre-commit-config.yml), and false when there is none.
func (*Reader) Read(repo string) ([]tooling.Hook, bool, error) {
	for _, name := range tooling.PrekFiles() {
		data, err := os.ReadFile(filepath.Join(repo, name)) //nolint:gosec // G304: the audit reads the repository it judges
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, false, fmt.Errorf("%s: %w", name, err)
		}
		hooks, err := Decode(name, data)
		if err != nil {
			return nil, false, fmt.Errorf("%s: %w", name, err)
		}
		return hooks, true, nil
	}
	return nil, false, nil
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
			hooks = append(hooks, tooling.Hook{Repo: r.Repo, ID: h.ID, Entry: h.Entry})
		}
	}
	return hooks, nil
}
