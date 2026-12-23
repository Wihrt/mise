package mise

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Wihrt/mise/harness/internal/domain/tooling"
)

// Reader asks mise for the configuration it resolves for a folder. It only
// uses read-only subcommands: nothing is installed, no task runs.
type Reader struct {
	environ   []string
	timeout   time.Duration
	waitDelay time.Duration // how long the pipes of a killed mise are waited for
}

// NewReader builds the adapter over the process environment.
func NewReader() *Reader {
	return &Reader{environ: os.Environ(), timeout: 2 * time.Minute, waitDelay: 2 * time.Second}
}

// Config is what mise resolves for dir: tools with the version asked for, tasks
// (includes and bricks resolved), and the task documentation it generates.
// It never lifts mise's trust check: a configuration mise does not trust is an error that
// tells the user to read it and run `mise trust`. mise never waits for an answer (no input).
func (r *Reader) Config(ctx context.Context, dir string) (tooling.MiseConfig, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return tooling.MiseConfig{}, fmt.Errorf("mise: %w", err)
	}
	env := withoutYes(r.environ)
	ctx, cancel := context.WithCancel(ctx) // an error ends the calls still running
	defer cancel()
	// The listings do not depend on each other: they run side by side, and the
	// `tasks info` calls that follow `tasks ls` overlap with `generate task-docs`.
	tools, tasks, docs, vars := r.start(ctx, env, abs, "ls", "--current", "--json"),
		r.start(ctx, env, abs, "tasks", "ls", "--json", "--hidden"),
		r.start(ctx, env, abs, "generate", "task-docs"),
		r.start(ctx, env, abs, "env", "--json-extended")
	var cfg tooling.MiseConfig
	toolsJSON, err := tools.wait()
	if err != nil {
		return cfg, err
	}
	if cfg.Tools, err = DecodeTools(toolsJSON, dirs(abs)); err != nil {
		return cfg, err
	}
	tasksJSON, err := tasks.wait()
	if err != nil {
		return cfg, err
	}
	listed, err := decodeTasks(tasksJSON, dirs(abs))
	if err != nil {
		return cfg, err
	}
	if cfg.Tasks, err = r.withParams(ctx, env, abs, listed); err != nil {
		return cfg, err
	}
	docsText, err := docs.wait()
	if err != nil {
		return cfg, err
	}
	cfg.Docs = string(docsText)
	varsJSON, err := vars.wait()
	if err != nil {
		return cfg, err
	}
	cfg.CheckTasks, cfg.CheckTasksSource, err = decodeCheckTasks(varsJSON, dirs(abs))
	return cfg, err
}

// Env is the value of each variable of the environment mise resolves for dir.
func (r *Reader) Env(ctx context.Context, dir string) (map[string]string, error) {
	var env map[string]string
	err := r.decode(ctx, dir, &env, "env", "--json")
	return env, err
}

// ignoredPaths is the setting that keeps mise from loading a configuration.
const ignoredPaths = "MISE_IGNORED_CONFIG_PATHS"

// Configs are the configuration files mise loads for dir, those of the environment files included, when told to ignore
// the ignored paths as configurations. A file a configuration loads with _.file is listed even then.
func (r *Reader) Configs(ctx context.Context, dir string, ignored []string) ([]string, error) {
	environ, err := ignoring(r.environ, ignored)
	if err != nil {
		return nil, err
	}
	var configs []struct {
		Path string `json:"path"`
	}
	if err := r.decodeWith(ctx, environ, dir, &configs, "config", "ls", "--json"); err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(configs))
	for _, c := range configs {
		paths = append(paths, c.Path)
	}
	return paths, nil
}

// ignoring is environ with paths added to those mise ignores. The list is split on ':', so a path holding one would be
// ignored in pieces, that is not at all.
func ignoring(environ, paths []string) ([]string, error) {
	if len(paths) == 0 {
		return environ, nil
	}
	var all []string
	for _, kv := range environ {
		if value, ok := strings.CutPrefix(kv, ignoredPaths+"="); ok && value != "" {
			all = []string{value}
		}
	}
	for _, p := range paths {
		if strings.Contains(p, ":") {
			return nil, fmt.Errorf("%s is not tracked by git, and its path holds ':': mise cannot be asked what loads it", p)
		}
		all = append(all, p)
	}
	return append(slices.Clone(environ), ignoredPaths+"="+strings.Join(all, ":")), nil
}

// TaskFiles are the files the tasks of dir come from: the one that declares each, and its script.
func (r *Reader) TaskFiles(ctx context.Context, dir string) ([]string, error) {
	var tasks []struct {
		Source string  `json:"source"`
		File   *string `json:"file"`
	}
	if err := r.decode(ctx, dir, &tasks, "tasks", "ls", "--json", "--hidden"); err != nil {
		return nil, err
	}
	var files []string
	for _, t := range tasks {
		files = append(files, t.Source)
		if t.File != nil {
			files = append(files, *t.File)
		}
	}
	return files, nil
}

// variable is one entry of `mise env --json-extended`; mise names no file for those it sets itself.
type variable struct {
	Value  string `json:"value"`
	Source string `json:"source"`
}

func (r *Reader) variables(ctx context.Context, dir string, flags ...string) (map[string]variable, error) {
	var env map[string]variable
	err := r.decode(ctx, dir, &env, append([]string{"env", "--json-extended"}, flags...)...)
	return env, err
}

// EnvSources are the variables of dir by the file that sets them, sorted. A _.source or _.file for which mise gives no
// source (a script that only sets PATH, tools = true) is not there: the caller cannot judge it.
func (r *Reader) EnvSources(ctx context.Context, dir string) (map[string][]string, error) {
	env, err := r.variables(ctx, dir)
	if err != nil {
		return nil, err
	}
	sources := map[string][]string{}
	for _, name := range slices.Sorted(maps.Keys(env)) {
		if source := env[name].Source; filepath.IsAbs(source) {
			sources[source] = append(sources[source], name)
		}
	}
	return sources, nil
}

// Redacted are the values mise is told to hide for dir.
func (r *Reader) Redacted(ctx context.Context, dir string) ([]string, error) {
	env, err := r.variables(ctx, dir, "--redacted")
	if err != nil {
		return nil, err
	}
	values := make([]string, 0, len(env))
	for _, v := range env {
		values = append(values, v.Value)
	}
	return values, nil
}

// decode reads the JSON a read-only mise call prints for dir.
func (r *Reader) decode(ctx context.Context, dir string, into any, args ...string) error {
	return r.decodeWith(ctx, r.environ, dir, into, args...)
}

// decodeWith repeats nothing mise says when it fails: its message quotes the lines of an env file it cannot read.
func (r *Reader) decodeWith(ctx context.Context, environ []string, dir string, into any, args ...string) error {
	command := "mise " + strings.Join(args, " ")
	out, err := r.call(ctx, withoutYes(environ), dir, args...)
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return fmt.Errorf("%s failed in %s (%w): run it there to see why; its message is not repeated, it may quote an env file", command, dir, exit)
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(out, into); err != nil {
		return fmt.Errorf("%s: %w", command, err)
	}
	return nil
}

// decodeCheckTasks reads CHECK_TASKS, a list of task names split on blanks, from `mise env --json-extended`,
// with the configuration file that sets it, relative to the folder ("" when it lies outside or is no file).
func decodeCheckTasks(data []byte, dirs []string) ([]string, string, error) {
	var env map[string]struct {
		Value  string `json:"value"`
		Source string `json:"source"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, "", fmt.Errorf("mise env --json-extended: %w", err)
	}
	v := env["CHECK_TASKS"]
	return strings.Fields(v.Value), relativeTo(v.Source, dirs), nil
}

// result is what a mise call gave.
type result struct {
	out []byte
	err error
}

// pending is a mise call that is running.
type pending struct{ done chan result }

func (p pending) wait() ([]byte, error) {
	res := <-p.done
	return res.out, res.err
}

// start runs a mise call in the background.
func (r *Reader) start(ctx context.Context, env []string, dir string, args ...string) pending {
	p := pending{done: make(chan result, 1)}
	go func() {
		out, err := r.call(ctx, env, dir, args...)
		p.done <- result{out, err}
	}()
	return p
}

// maxInfoCalls bounds the `mise tasks info` processes running at once.
const maxInfoCalls = 8

// withParams adds the usage spec to the tasks that have one. `tasks ls` carries
// the raw usage of a task and the path of a task file, which is where a #USAGE
// line lives; only those tasks cost a `mise tasks info` call, run side by side.
func (r *Reader) withParams(ctx context.Context, env []string, dir string, listed []listedTask) (map[string]tooling.Task, error) {
	params := make([][]tooling.Param, len(listed))
	errs := make([]error, len(listed))
	var wg sync.WaitGroup
	slots := make(chan struct{}, maxInfoCalls)
	for i, l := range listed {
		if !l.needsInfo() {
			continue
		}
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wg.Done() }()
			info, err := r.call(ctx, env, dir, "tasks", "info", l.Raw, "--json")
			if err == nil {
				params[i], err = DecodeParams(info)
			}
			if err != nil {
				errs[i] = fmt.Errorf("mise tasks info %s: %w", l.Raw, err)
			}
		}()
	}
	wg.Wait()
	tasks := make(map[string]tooling.Task, len(listed))
	for i, l := range listed {
		l.Task.Params = params[i]
		tasks[l.Task.Name] = l.Task
	}
	return tasks, errors.Join(errs...)
}

// dirs are the spellings of a folder mise may print: as given and with symbolic links resolved.
func dirs(abs string) []string {
	dirs := []string{abs}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		dirs = append(dirs, real)
	}
	return dirs
}

var untrustedConfig = regexp.MustCompile(`Config files in (.+?) are not trusted`)

// untrusted is the configuration mise says it does not trust (it may be a parent's, which
// `mise trust` must name), the folder when mise does not say.
func untrusted(stderr, dir string) string {
	if m := untrustedConfig.FindStringSubmatch(stderr); m != nil {
		return m[1]
	}
	return dir
}

// withoutYes is the environment without MISE_YES: with it mise would record the
// trust it is asked for. An inherited MISE_TRUSTED_CONFIG_PATHS is the user's own choice and stays.
func withoutYes(environ []string) []string {
	return slices.DeleteFunc(slices.Clone(environ), func(kv string) bool { return strings.HasPrefix(kv, "MISE_YES=") })
}

// call runs `mise <args>` in dir and returns its standard output.
func (r *Reader) call(parent context.Context, env []string, dir string, args ...string) ([]byte, error) {
	path, err := exec.LookPath("mise")
	if err != nil {
		return nil, errors.New("mise not found in PATH")
	}
	ctx, cancel := context.WithTimeout(parent, r.timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...) //nolint:gosec // G204: fixed read-only subcommands
	var out, errOut bytes.Buffer
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = dir, env, &out, &errOut
	// mise has children (exec() templates, git): the whole process group is killed when the bound is
	// reached, and the pipes are not waited for beyond a short delay.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = r.waitDelay
	if err := cmd.Run(); err != nil {
		if strings.Contains(errOut.String(), "not trusted") {
			return nil, fmt.Errorf("mise does not trust %s: read its configuration, then run mise trust", untrusted(errOut.String(), dir))
		}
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
			if underAny(e.Source.Path, dirs) && !globalConfig(e.Source.Path, dirs) {
				tools = append(tools, tooling.Tool{Name: name, Requested: e.Requested, Resolved: e.Version, Installed: e.Installed, Source: relativeTo(e.Source.Path, dirs)})
			}
		}
	}
	slices.SortFunc(tools, func(a, b tooling.Tool) int { return strings.Compare(a.Name, b.Name) })
	return tools, nil
}

// globalConfig tells whether source is the config.toml at the root of the folder, or
// a drop-in of its conf.d. mise reads them only when the folder is named mise, as
// ~/.config/mise is: that is the user's global configuration (this very repository
// holds its template, conf.d/harness.toml included), not a configuration of the repository.
func globalConfig(source string, dirs []string) bool {
	source = filepath.Clean(source)
	return slices.ContainsFunc(dirs, func(dir string) bool {
		dropIn := filepath.Dir(source) == filepath.Join(dir, "conf.d") && filepath.Ext(source) == ".toml"
		return source == filepath.Join(dir, "config.toml") || dropIn
	})
}

func underAny(file string, dirs []string) bool {
	return slices.ContainsFunc(dirs, func(dir string) bool { return strings.HasPrefix(file, dir+string(filepath.Separator)) })
}

// listedTask is a task of `mise tasks ls`: what the audit judges, the name mise
// knows it by, and whether its usage spec has to be asked for.
type listedTask struct {
	Task   tooling.Task
	Raw    string
	Usage  string // the raw usage of a task of a configuration file
	Script string // the task file, absolute, when the task is one: its usage lives in its #USAGE lines
}

// needsInfo tells whether the usage spec of the task has to be asked for: it has
// a usage, or a task file that declares one.
func (l listedTask) needsInfo() bool {
	return strings.TrimSpace(l.Usage) != "" || l.Script != "" && declaresUsage(l.Script)
}

// declaresUsage tells whether a task file holds a USAGE line; a file that cannot
// be read is asked about anyway.
func declaresUsage(file string) bool {
	data, err := os.ReadFile(file) //nolint:gosec // G304: a task file of the repository the audit judges
	return err != nil || strings.Contains(string(data), "USAGE")
}

// monorepoPrefix is what mise puts before a task name in a monorepo: `//orders:check`, `//:check`.
var monorepoPrefix = regexp.MustCompile(`^//[^:]*:`)

// localName is a task reference as the folder's own configuration writes it.
func localName(ref string) string { return monorepoPrefix.ReplaceAllString(ref, "") }

func localNames(refs []string) []string {
	var names []string
	for _, ref := range refs {
		names = append(names, localName(ref))
	}
	return names
}

// decodeTasks reads `mise tasks ls --json --hidden`. A task counts for the
// folder when its own configuration defines it, or includes it: the tasks of
// the user's global configuration and of a configuration of a parent folder
// (a monorepo root for a service) are dropped. Names lose their monorepo prefix.
func decodeTasks(data []byte, dirs []string) ([]listedTask, error) {
	var raw []struct {
		Name        string            `json:"name"`
		Description string            `json:"description"`
		Global      bool              `json:"global"`
		Source      string            `json:"source"`
		File        *string           `json:"file"`
		Usage       string            `json:"usage"`
		Sources     []string          `json:"sources"`
		Depends     []string          `json:"depends"`
		DependsPost []string          `json:"depends_post"`
		Run         []json.RawMessage `json:"run"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("mise tasks ls --json: %w", err)
	}
	var tasks []listedTask
	for _, r := range raw {
		if r.Global || !ownedBy(r.Source, dirs) {
			continue
		}
		runs, commands, err := runEntries(r.Run)
		if err != nil {
			return nil, fmt.Errorf("mise tasks ls --json: task %s: %w", r.Name, err)
		}
		tasks = append(tasks, listedTask{
			Task: tooling.Task{
				Name: localName(r.Name), Description: r.Description,
				Depends: localNames(r.Depends), DependsPost: localNames(r.DependsPost), Runs: localNames(runs),
				Commands: commands, Sources: r.Sources, File: relativeFile(r.File, dirs), Source: relativeTo(r.Source, dirs),
			},
			Raw:    r.Name,
			Usage:  r.Usage,
			Script: scriptPath(r.File),
		})
	}
	return tasks, nil
}

var miseTaskDirs = []string{"mise-tasks", ".mise-tasks", ".mise/tasks", "mise/tasks", ".config/mise/tasks"}

// ownedBy tells whether a task defined in source belongs to the folder: it is
// defined under it, or in a file its configuration includes (`../shared/tasks.toml`,
// a cached `git::` include). What a configuration of a parent folder defines does not.
func ownedBy(source string, dirs []string) bool {
	source = filepath.Clean(source)
	if globalConfig(source, dirs) {
		return false
	}
	if underAny(source, dirs) {
		return true
	}
	for _, dir := range dirs {
		for parent := filepath.Dir(dir); ; parent = filepath.Dir(parent) {
			if configOf(parent, source) {
				return false
			}
			if parent == filepath.Dir(parent) {
				break
			}
		}
	}
	return true
}

// configOf tells whether source is a configuration file or a task file of the folder dir.
func configOf(dir, source string) bool {
	rel, err := filepath.Rel(dir, source)
	if err != nil {
		return false
	}
	rel = filepath.ToSlash(rel)
	for _, tasks := range miseTaskDirs {
		if strings.HasPrefix(rel, tasks+"/") {
			return true
		}
	}
	return slices.Contains(tooling.MiseConfigPaths(), rel)
}

// relativeFile is the task file relative to the folder, "" when there is none or it lies outside.
func relativeFile(file *string, dirs []string) string {
	if file == nil {
		return ""
	}
	if !filepath.IsAbs(*file) {
		return filepath.ToSlash(filepath.Clean(*file)) // `file = "x.sh"` of a configuration file reads from the folder
	}
	return relativeTo(*file, dirs)
}

// relativeTo is the path of a file relative to the folder, "" when it lies outside.
func relativeTo(file string, dirs []string) string {
	clean := filepath.Clean(file)
	for _, dir := range dirs {
		if rel, ok := strings.CutPrefix(clean, dir+string(filepath.Separator)); ok {
			return filepath.ToSlash(rel)
		}
	}
	return ""
}

func scriptPath(file *string) string {
	if file == nil {
		return ""
	}
	return *file
}

// runEntries are the tasks named by the items of a `run` list, and whether one
// item is a command: strings are commands, objects carry `task` or `tasks`.
func runEntries(items []json.RawMessage) (names []string, commands bool, err error) {
	for _, item := range items {
		var script string
		if json.Unmarshal(item, &script) == nil {
			commands = true
			continue
		}
		var entry struct {
			Task  string   `json:"task"`
			Tasks []string `json:"tasks"`
		}
		if err := json.Unmarshal(item, &entry); err != nil {
			return nil, false, fmt.Errorf("run entry %s: %w", item, err)
		}
		if entry.Task != "" {
			names = append(names, entry.Task)
		}
		names = append(names, entry.Tasks...)
	}
	return names, commands, nil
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

// trustedPaths is the variable mise reads for the configurations it holds as trusted.
const trustedPaths = "MISE_TRUSTED_CONFIG_PATHS"

// ForSnapshot is a reader that holds dir, the snapshot of the repository root, as trusted if mise
// already holds root as trusted: for this reader only, the trust list of the user is never written.
func (r *Reader) ForSnapshot(root, dir string) *Reader {
	if !r.trusts(root) {
		return r
	}
	snap := *r
	snap.environ = withTrusted(r.environ, dir)
	return &snap
}

// trusts reports whether mise holds the configuration of root as trusted. It only reads the trust list.
func (r *Reader) trusts(root string) bool {
	cmd := exec.CommandContext(context.Background(), "mise", "trust", "--show") //nolint:gosec // G204: fixed read-only subcommand
	var out bytes.Buffer
	cmd.Dir, cmd.Stdout, cmd.Env = root, &out, withoutYes(r.environ)
	if cmd.Run() != nil {
		return false
	}
	text := out.String()
	return strings.Contains(text, ": trusted") && !strings.Contains(text, ": untrusted")
}

// withTrusted is the environment with dir added to the trusted paths, the value the user chose kept.
func withTrusted(environ []string, dir string) []string {
	out := slices.Clone(environ)
	for i, kv := range out {
		if previous, ok := strings.CutPrefix(kv, trustedPaths+"="); ok {
			if previous != "" {
				dir = previous + ":" + dir
			}
			out[i] = trustedPaths + "=" + dir
			return out
		}
	}
	return append(out, trustedPaths+"="+dir)
}
