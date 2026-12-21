// Package policyfile reads the declared barrier policy, a TOML file.
package policyfile

import (
	"fmt"
	"os"

	"github.com/pelletier/go-toml/v2"

	"github.com/Wihrt/mise/harness/internal/domain"
)

type file struct {
	Network struct {
		Hosts []string `toml:"hosts"`
	} `toml:"network"`
	Filesystem struct {
		Read  []string `toml:"read"`
		Write []string `toml:"write"`
	} `toml:"filesystem"`
	Sockets struct {
		Docker bool `toml:"docker"`
	} `toml:"sockets"`
	Env map[string]string `toml:"env"`
}

// Read parses the policy at path.
func Read(path string) (domain.Policy, error) {
	data, err := os.ReadFile(path) //nolint:gosec // G304: the path is the policy the user names
	if err != nil {
		return domain.Policy{}, fmt.Errorf("read policy: %w", err)
	}
	var f file
	if err := toml.Unmarshal(data, &f); err != nil {
		return domain.Policy{}, fmt.Errorf("policy %s: %w", path, err)
	}
	return domain.Policy{Hosts: f.Network.Hosts, Read: f.Filesystem.Read, Write: f.Filesystem.Write, Docker: f.Sockets.Docker, Env: f.Env}, nil
}
