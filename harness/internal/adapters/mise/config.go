package mise

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Wihrt/mise/harness/internal/domain/tooling"
)

// Reader asks mise for the configuration it resolves for a folder. It only
// uses read-only subcommands: nothing is installed, no task runs.
type Reader struct {
	environ []string
	timeout time.Duration
}

// NewReader builds the adapter over the process environment.
func NewReader() *Reader { return &Reader{environ: os.Environ(), timeout: 2 * time.Minute} }

// Config is what mise resolves for dir: tools with the version asked for, tasks
// (includes and bricks resolved), and the task documentation it generates.
// The folder is declared trusted for these calls only, and mise is never left asking a question.
func (r *Reader) Config(dir string) (tooling.MiseConfig, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return tooling.MiseConfig{}, fmt.Errorf("mise: %w", err)
	}
	env := append(slices.Clone(r.environ), "MISE_TRUSTED_CONFIG_PATHS="+abs, "MISE_YES=1")
	var cfg tooling.MiseConfig
	toolsJSON, err := r.call(env, abs, "ls", "--current", "--json")
	if err != nil {
		return cfg, err
	}
	if cfg.Tools, err = DecodeTools(toolsJSON, dirs(abs)); err != nil {
		return cfg, err
	}
	tasksJSON, err := r.call(env, abs, "tasks", "ls", "--json")
	if err != nil {
		return cfg, err
	}
	listed, err := DecodeTasks(tasksJSON)
	if err != nil {
		return cfg, err
	}
	cfg.Tasks = map[string]tooling.Task{}
	for _, t := range listed {
		info, err := r.call(env, abs, "tasks", "info", t.Name, "--json")
		if err != nil {
			return cfg, err
		}
		if t.Params, err = DecodeParams(info); err != nil {
			return cfg, fmt.Errorf("mise tasks info %s: %w", t.Name, err)
		}
		cfg.Tasks[t.Name] = t
	}
	docs, err := r.call(env, abs, "generate", "task-docs")
	if err != nil {
		return cfg, err
	}
	cfg.Docs = string(docs)
	return cfg, nil
}

// dirs are the spellings of a folder mise may print: as given and with symbolic links resolved.
func dirs(abs string) []string {
	dirs := []string{abs}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		dirs = append(dirs, real)
	}
	return dirs
}

// call runs `mise <args>` in dir and returns its standard output.
func (r *Reader) call(env []string, dir string, args ...string) ([]byte, error) {
	path, err := exec.LookPath("mise")
	if err != nil {
		return nil, errors.New("mise not found in PATH")
	}
	ctx, cancel := context.WithTimeout(context.Background(), r.timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...) //nolint:gosec // G204: fixed read-only subcommands
	var out, errOut bytes.Buffer
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = dir, env, &out, &errOut
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("mise %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(errOut.String()))
	}
	return out.Bytes(), nil
}

// DecodeTools reads `mise ls --current --json`. Only the tools the folder's own
// configuration asks for count: a tool of the user's global configuration is not the repository's.
func DecodeTools(data []byte, dirs []string) ([]tooling.Tool, error) {
	var raw map[string][]struct {
		Version   string `json:"version"`
		Installed bool   `json:"installed"`
		Requested string `json:"requested_version"`
		Source    struct {
			Path string `json:"path"`
		} `json:"source"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("mise ls --json: %w", err)
	}
	var tools []tooling.Tool
	for name, entries := range raw {
		for _, e := range entries {
			if underAny(e.Source.Path, dirs) {
				tools = append(tools, tooling.Tool{Name: name, Requested: e.Requested, Resolved: e.Version, Installed: e.Installed})
			}
		}
	}
	slices.SortFunc(tools, func(a, b tooling.Tool) int { return strings.Compare(a.Name, b.Name) })
	return tools, nil
}

func underAny(file string, dirs []string) bool {
	return slices.ContainsFunc(dirs, func(dir string) bool { return strings.HasPrefix(file, dir+string(filepath.Separator)) })
}

// DecodeTasks reads `mise tasks ls --json`, without the tasks of the user's global configuration.
// Params are left empty: they come from `mise tasks info`.
func DecodeTasks(data []byte) ([]tooling.Task, error) {
	var raw []struct {
		Name        string            `json:"name"`
		Description string            `json:"description"`
		Global      bool              `json:"global"`
		Depends     []string          `json:"depends"`
		DependsPost []string          `json:"depends_post"`
		Run         []json.RawMessage `json:"run"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("mise tasks ls --json: %w", err)
	}
	var tasks []tooling.Task
	for _, r := range raw {
		if r.Global {
			continue
		}
		runs, err := runEntries(r.Run)
		if err != nil {
			return nil, fmt.Errorf("mise tasks ls --json: task %s: %w", r.Name, err)
		}
		tasks = append(tasks, tooling.Task{
			Name: r.Name, Description: r.Description, Depends: r.Depends, DependsPost: r.DependsPost, Runs: runs,
		})
	}
	return tasks, nil
}

// runEntries are the tasks named by the items of a `run` list: strings are
// scripts, objects carry `task` or `tasks`.
func runEntries(items []json.RawMessage) ([]string, error) {
	var names []string
	for _, item := range items {
		var script string
		if json.Unmarshal(item, &script) == nil {
			continue
		}
		var entry struct {
			Task  string   `json:"task"`
			Tasks []string `json:"tasks"`
		}
		if err := json.Unmarshal(item, &entry); err != nil {
			return nil, fmt.Errorf("run entry %s: %w", item, err)
		}
		if entry.Task != "" {
			names = append(names, entry.Task)
		}
		names = append(names, entry.Tasks...)
	}
	return names, nil
}

// DecodeParams reads the arguments and options of `mise tasks info <task> --json`.
func DecodeParams(data []byte) ([]tooling.Param, error) {
	var raw struct {
		Spec struct {
			Cmd struct {
				Args []struct {
					Name string `json:"name"`
					Env  string `json:"env"`
				} `json:"args"`
				Flags []struct {
					Name string `json:"name"`
					Env  string `json:"env"`
				} `json:"flags"`
			} `json:"cmd"`
		} `json:"usage_spec"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	var params []tooling.Param
	for _, a := range raw.Spec.Cmd.Args {
		params = append(params, tooling.Param{Kind: "arg", Name: a.Name, Env: a.Env})
	}
	for _, f := range raw.Spec.Cmd.Flags {
		params = append(params, tooling.Param{Kind: "flag", Name: f.Name, Env: f.Env})
	}
	return params, nil
}
