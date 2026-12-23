// Package repofiles tells the audit what a repository holds: tracked files
// (from git), files at its root, and its mise monorepo_root.
package repofiles

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/Wihrt/mise/harness/internal/domain/tooling"

	gitadapter "github.com/Wihrt/mise/harness/internal/adapters/git"
)

// Files answers about one repository directory.
type Files struct{}

// New builds the adapter.
func New() *Files { return &Files{} }

// Tracked lists the files git tracks under repo, slash-separated, relative to repo.
func (*Files) Tracked(repo string) ([]string, error) {
	cmd := exec.CommandContext(context.Background(), "git", "-C", repo, "ls-files", "-z") //nolint:gosec // G204: fixed subcommand
	cmd.Env = gitadapter.Env()
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-files in %s: %w", repo, err)
	}
	var files []string
	for _, f := range strings.Split(string(out), "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}
	return files, nil
}

// Exists reports a file or folder at rel under repo.
func (*Files) Exists(repo, rel string) bool {
	_, err := os.Stat(filepath.Join(repo, rel))
	return err == nil
}

// Escapes reports a folder that exists and, once its symbolic links are resolved, is not under repo.
func (*Files) Escapes(repo, rel string) bool {
	root, err := filepath.EvalSymlinks(repo)
	if err != nil {
		return false
	}
	folder, err := filepath.EvalSymlinks(filepath.Join(repo, rel))
	if err != nil {
		return false // a folder that is not there is reported as a missing stack.toml
	}
	inside, err := filepath.Rel(root, folder)
	return err != nil || inside == ".." || strings.HasPrefix(inside, ".."+string(filepath.Separator))
}

// MonorepoRoot is monorepo_root and the config_roots of the first root mise config found.
func (*Files) MonorepoRoot(repo string) (bool, []string, error) {
	for _, name := range tooling.MiseFiles() {
		data, err := os.ReadFile(filepath.Join(repo, name)) //nolint:gosec // G304: the audit reads the repository it judges
		if err != nil {
			continue
		}
		var cfg struct {
			MonorepoRoot bool `toml:"monorepo_root"`
			Monorepo     struct {
				ConfigRoots []string `toml:"config_roots"`
			} `toml:"monorepo"`
		}
		if err := toml.Unmarshal(data, &cfg); err != nil {
			return false, nil, fmt.Errorf("%s: %w", name, err)
		}
		return cfg.MonorepoRoot, cfg.Monorepo.ConfigRoots, nil
	}
	return false, nil, nil
}

// Read is the content of the file at rel under repo, and false when there is none.
func (*Files) Read(repo, rel string) (string, bool, error) {
	data, err := os.ReadFile(filepath.Join(repo, rel)) //nolint:gosec // G304: the audit reads the repository it judges
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("%s: %w", rel, err)
	}
	return string(data), true, nil
}
