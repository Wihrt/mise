// Package stacktoml reads the stack.toml of a repository.
package stacktoml

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/Wihrt/mise/harness/internal/domain/tooling"
)

// Reader reads stack.toml from the root of a repository.
type Reader struct{}

// New builds the reader.
func New() *Reader { return &Reader{} }

type entry struct {
	Task string `toml:"task"`
	Tool string `toml:"tool"`
}

type file struct {
	Project struct {
		Tools     []string  `toml:"tools"`
		Layout    string    `toml:"layout"`
		Exposes   []string  `toml:"exposes"`
		Languages *[]string `toml:"languages"`
		Packages  *[]string `toml:"packages"`
	} `toml:"project"`
	Legacy struct {
		Tasks []string `toml:"tasks"`
	} `toml:"legacy"`
	Tests      map[string]entry  `toml:"tests"`
	Exceptions map[string]string `toml:"exceptions"`
}

// Read returns the declaration, and false when the repository has no stack.toml.
// Unknown keys and wrong types are errors; values are checked by Declaration.Validate.
func (*Reader) Read(repo string) (tooling.Declaration, bool, error) {
	data, err := os.ReadFile(filepath.Join(repo, "stack.toml")) //nolint:gosec // G304: the audit reads the repository it judges
	if errors.Is(err, fs.ErrNotExist) {
		return tooling.Declaration{}, false, nil
	}
	if err != nil {
		return tooling.Declaration{}, false, fmt.Errorf("stack.toml: %w", err)
	}
	var raw file
	dec := toml.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return tooling.Declaration{}, false, fmt.Errorf("stack.toml: %w", err)
	}
	if raw.Project.Languages != nil || raw.Project.Packages != nil {
		return tooling.Declaration{}, false, fmt.Errorf("stack.toml: languages and packages are replaced by tools: write %s", translation(raw.Project.Languages, raw.Project.Packages))
	}
	d := tooling.Declaration{
		Tools:       raw.Project.Tools,
		Layout:      raw.Project.Layout,
		Exposes:     raw.Project.Exposes,
		LegacyTasks: raw.Legacy.Tasks,
		Tests:       map[tooling.Need]tooling.Entry{},
		Exceptions:  map[tooling.Need]string{},
	}
	for need, e := range raw.Tests {
		d.Tests[tooling.Need(need)] = tooling.Entry{Task: e.Task, Tool: e.Tool}
	}
	for need, reason := range raw.Exceptions {
		d.Exceptions[tooling.Need(need)] = reason
	}
	return d, true, nil
}

// translation is the tools line that replaces the old languages and packages keys.
func translation(languages, packages *[]string) string {
	var ids []string
	for _, list := range []*[]string{languages, packages} {
		if list != nil {
			ids = append(ids, *list...)
		}
	}
	quoted := make([]string, len(ids))
	for i, id := range ids {
		quoted[i] = strconv.Quote(id)
	}
	return "tools = [" + strings.Join(quoted, ", ") + "]"
}
