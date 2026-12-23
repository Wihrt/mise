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

	"github.com/Wihrt/mise/harness/internal/domain/catalog"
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
	Tests      map[string]map[string]entry  `toml:"tests"`
	Exceptions map[string]map[string]string `toml:"exceptions"`
	// Rules belongs to `qg rules`, which reads it at the base of a merge request.
	Rules struct {
		Files []string `toml:"files"`
	} `toml:"rules"`
}

// oldFormat finds the tables of the format that predates the per-tool needs: a [tests.<need>]
// whose keys are not tables, an [exceptions] whose values are not tables.
type oldFormat struct {
	Project struct {
		Tools     []string  `toml:"tools"`
		Languages *[]string `toml:"languages"`
		Packages  *[]string `toml:"packages"`
	} `toml:"project"`
	Tests      map[string]map[string]any `toml:"tests"`
	Exceptions map[string]any            `toml:"exceptions"`
}

func (o oldFormat) found() bool {
	for _, table := range o.Tests {
		for _, v := range table {
			if _, isTable := v.(map[string]any); !isTable {
				return true
			}
		}
	}
	for _, v := range o.Exceptions {
		if _, isTable := v.(map[string]any); !isTable {
			return true
		}
	}
	return false
}

// message gives the translation of the old format: the tables per tool, preceded by the tools
// line when the file still names its tools with languages and packages.
func (o oldFormat) message() string {
	const head = "needs are declared under the tool that requires them: write "
	if len(o.Project.Tools) == 0 && (o.Project.Languages != nil || o.Project.Packages != nil) {
		tools := legacyTools(o.Project.Languages, o.Project.Packages)
		return head + translation(o.Project.Languages, o.Project.Packages) + " and " + needsTranslation(tools)
	}
	return head + needsTranslation(o.Project.Tools)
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
	var probe oldFormat
	_ = toml.Unmarshal(data, &probe) // a file that does not decode is refused by the strict decode below
	if probe.found() {
		return tooling.Declaration{}, false, fmt.Errorf("stack.toml: %s", probe.message())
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
		Tests:       map[string]map[tooling.Need]tooling.Entry{},
		Exceptions:  map[string]map[tooling.Need]string{},
	}
	for id, needs := range raw.Tests {
		d.Tests[id] = map[tooling.Need]tooling.Entry{}
		for need, e := range needs {
			d.Tests[id][tooling.Need(need)] = tooling.Entry{Task: e.Task, Tool: e.Tool}
		}
	}
	for id, needs := range raw.Exceptions {
		d.Exceptions[id] = map[tooling.Need]string{}
		for need, reason := range needs {
			d.Exceptions[id][tooling.Need(need)] = reason
		}
	}
	return d, true, nil
}

// translation is the tools line that replaces the old languages and packages keys.
func translation(languages, packages *[]string) string {
	ids := legacyTools(languages, packages)
	quoted := make([]string, len(ids))
	for i, id := range ids {
		quoted[i] = strconv.Quote(id)
	}
	return "tools = [" + strings.Join(quoted, ", ") + "]"
}

// legacyTools are the tools the old languages then packages keys name, in order.
func legacyTools(languages, packages *[]string) []string {
	var ids []string
	for _, list := range []*[]string{languages, packages} {
		if list != nil {
			ids = append(ids, *list...)
		}
	}
	return ids
}

// needsTranslation are the tables that replace the old per-need ones: for each listed tool, in
// order, one [tests.<tool>.<need>] per need the tool requires.
func needsTranslation(tools []string) string {
	var tables []string
	for _, id := range tools {
		tool, _ := catalog.Lookup(id)
		for _, need := range tool.Needs {
			tables = append(tables, "[tests."+id+"."+need+"]")
		}
	}
	return strings.Join(tables, ", ")
}
