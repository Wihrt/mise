package tooling

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// Param is an argument (Kind "arg") or an option (Kind "flag") of a task's usage
// spec. Env is the variable it is bound to, empty when it is bound to none.
type Param struct {
	Kind string
	Name string
	Env  string
}

// Task is a mise task as the resolved configuration describes it.
type Task struct {
	Name        string
	Description string
	Depends     []string // raw patterns, `*` and `**` jokers included
	DependsPost []string
	Runs        []string // the tasks named by the entries of `run`
	Commands    bool     // `run` holds a command string
	File        string   // the task file, relative to the folder, when the task is a file under it
	Source      string   // the file that defines the task, relative to the folder; "" when it lies outside
	Body        string   // the content of the task file, read for the rows that look at what a task runs
	Params      []Param
	Sources     []string // the files whose change makes the task run again, as mise resolves them; empty when it declares none
}

// Tool is a tool of [tools] with the version the configuration asks for and the one it resolved to.
type Tool struct {
	Name      string
	Requested string
	Resolved  string
	Installed bool
	Source    string // the configuration file that asks for it, relative to the folder; "" when it lies outside
}

// MiseConfig is what mise resolves for a folder.
type MiseConfig struct {
	Tools []Tool
	Tasks map[string]Task
	Docs  string // the task documentation mise generates
	// CheckTasks are the tasks the levels of `check` run, read from CHECK_TASKS.
	CheckTasks []string
	// CheckTasksSource is the configuration file that sets CHECK_TASKS, relative to the folder; "" when it lies outside.
	CheckTasksSource string
}

// Hook is a prek hook: the repository it comes from ("builtin", "meta", "local" or a URL) with the revision it
// is pinned to (an upstream repository only), its id and its entry, the git stages it runs in (empty: the
// default ones) and what decides which files it runs on.
type Hook struct {
	Repo      string
	ID        string
	Entry     string
	Stages    []string
	Rev       string
	Selection Selection
}

// gitStages are the stages that run by themselves; `manual` and anything else only on request.
var gitStages = []string{
	"pre-commit", "pre-merge-commit", "pre-push", "prepare-commit-msg", "commit-msg",
	"post-checkout", "post-commit", "post-merge", "post-rewrite", "pre-rebase", "commit", "push", "merge-commit",
}

// Runs reports a hook that git or `prek run` triggers: it has no stage, or one of the git stages.
// A hook that is manual only (or has only unknown stages) does not reach what it runs.
func (h Hook) Runs() bool {
	return len(h.Stages) == 0 || slices.ContainsFunc(h.Stages, func(st string) bool { return slices.Contains(gitStages, st) })
}

// Lints reports a hook that `mise run lint` and `check lite` run: one of the pre-commit stage, the default stage
// included. A pre-push hook does not count as coverage, because neither `quality-gate` nor CI runs it.
func (h Hook) Lints() bool {
	return len(h.Stages) == 0 || slices.ContainsFunc(h.Stages, func(st string) bool { return st == "pre-commit" || st == "commit" })
}

const miseRunPrefix = "mise run "

// The files the socle looks for at the root of a folder.
var (
	miseFiles = []string{"mise.toml", ".config/mise.toml", ".mise.toml"}
	// miseConfigPaths are all the places mise reads a configuration of a folder from, longest first.
	miseConfigPaths = []string{
		".config/mise/config.toml", ".config/mise.toml", ".mise.local.toml", "mise/config.toml",
		"mise.local.toml", ".mise.toml", "mise.toml",
	}
	prekFiles    = []string{"prek.toml", ".pre-commit-config.yaml", ".pre-commit-config.yml"}
	legacyFiles  = []string{"Makefile", "Taskfile.yml", "Taskfile.yaml", "justfile"}
	renovateFile = []string{
		"renovate.json", "renovate.json5", ".renovaterc", ".renovaterc.json",
		".github/renovate.json", ".github/renovate.json5", ".gitlab/renovate.json", ".gitlab/renovate.json5",
	}
	requiredTasks = []string{"setup", "lint", "test", "check"}
	adrRecord     = regexp.MustCompile(`^\d{4}-[^/]+\.md$`)
)

// MiseFiles are the names under which a mise configuration is looked for at the root.
func MiseFiles() []string { return slices.Clone(miseFiles) }

// MiseConfigPaths are the paths, relative to a folder, at which mise reads a
// configuration of that folder; the audit and the adapter share this list.
func MiseConfigPaths() []string { return slices.Clone(miseConfigPaths) }

// PrekFiles are the names under which a prek configuration is looked for at the root, in prek's order.
func PrekFiles() []string { return slices.Clone(prekFiles) }

// verdict makes the line of a requirement from what is wrong with it.
func verdict(requirement string, problems []string) Line {
	if len(problems) == 0 {
		return Line{Kind: OK, Requirement: requirement}
	}
	return Line{Kind: Missing, Requirement: requirement, Detail: strings.Join(problems, "; ")}
}

// notTracked is the detail of a row whose file is on the disk but not tracked by git,
// or the fallback when there is no such file.
func notTracked(untracked []string, fallback string) string {
	if len(untracked) == 0 {
		return fallback
	}
	parts := make([]string, len(untracked))
	for i, f := range untracked {
		parts[i] = f + " is not tracked by git"
	}
	return strings.Join(parts, "; ")
}

// MiseToml: a mise configuration is tracked, with the tasks setup, lint, test and check.
// untracked are the mise configuration files that are on the disk only.
func MiseToml(present bool, untracked []string, tasks map[string]Task) Line {
	if !present {
		return verdict("mise.toml", []string{notTracked(untracked, "none of mise.toml, .config/mise.toml, .mise.toml")})
	}
	var absent []string
	for _, name := range requiredTasks {
		if _, ok := tasks[name]; !ok {
			absent = append(absent, name)
		}
	}
	if len(absent) == 0 {
		return verdict("mise.toml", nil)
	}
	return verdict("mise.toml", []string{"no task " + strings.Join(absent, ", ")})
}

// exact is a version no tool update can move: the configuration asks for what
// it resolved to. A tool mise has not installed resolves to what is asked
// whatever it is (`24` stays `24`), so it must at least read as major.minor.patch.
func exact(t Tool) bool {
	if t.Requested == "" || t.Requested != t.Resolved || t.Requested == "latest" || strings.ContainsAny(t.Requested, "^~<>=*| ") {
		return false
	}
	return t.Installed || strings.Count(t.Requested, ".") >= 2
}

// Tools: every tool of [tools] has an exact version.
func Tools(tools []Tool) Line {
	var loose []string
	for _, t := range tools {
		if !exact(t) {
			loose = append(loose, t.Name+` = "`+t.Requested+`"`)
		}
	}
	slices.Sort(loose)
	if len(loose) == 0 {
		return verdict("tools", nil)
	}
	return verdict("tools", []string{"not pinned to an exact version: " + strings.Join(loose, ", ")})
}

// sortedNames are the task names in a stable order.
func sortedNames(tasks map[string]Task) []string {
	names := make([]string, 0, len(tasks))
	for name := range tasks {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// undescribed is the problem of the tasks that have no description, if any.
func undescribed(tasks map[string]Task) []string {
	var bare []string
	for _, name := range sortedNames(tasks) {
		if strings.TrimSpace(tasks[name].Description) == "" {
			bare = append(bare, name)
		}
	}
	if len(bare) == 0 {
		return nil
	}
	return []string{"no description: " + strings.Join(bare, ", ")}
}

// TaskDocs: every task has a description, and MISE.md is what mise generates.
func TaskDocs(tasks map[string]Task, generated, doc string, docPresent bool, untracked []string) Line {
	problems := undescribed(tasks)
	if !docPresent {
		problems = append(problems, notTracked(untracked, "MISE.md is absent: mise generate task-docs"))
	} else if doc != generated {
		problems = append(problems, "MISE.md is not what mise generate task-docs prints")
	}
	return verdict("tasks", problems)
}

// TaskFiles: a task that runs a command is a file under mise-tasks/ (mise.toml
// keeps the tools and the tasks that compose others), and the task files of the
// folder are tracked by git.
func TaskFiles(tasks map[string]Task, tracked []string) Line {
	var problems []string
	for _, name := range sortedNames(tasks) {
		t := tasks[name]
		if t.Commands && t.File == "" {
			problems = append(problems, name+": move it to mise-tasks/"+strings.ReplaceAll(name, ":", "/"))
		}
		if t.File != "" && !slices.Contains(tracked, t.File) {
			problems = append(problems, t.File+" is not tracked by git")
		}
	}
	return verdict("task files", problems)
}

// TaskArgs: every argument and option of a usage spec is bound to an environment variable.
func TaskArgs(tasks map[string]Task) Line {
	var problems []string
	for _, name := range sortedNames(tasks) {
		var unbound []string
		for _, p := range tasks[name].Params {
			if p.Env == "" {
				unbound = append(unbound, p.Kind+" "+p.Name)
			}
		}
		if len(unbound) > 0 {
			problems = append(problems, "task "+name+": no env= on "+strings.Join(unbound, ", "))
		}
	}
	return verdict("arguments", problems)
}

// Check: the check task takes the level as an argument and the plan as a flag, each bound to
// the variable the levels read, so that `mise run check normal --plan` and CHECK_LEVEL agree.
func Check(tasks map[string]Task) Line {
	var problems []string
	if !bound(tasks["check"], "arg", "CHECK_LEVEL") {
		problems = append(problems, "no argument with env CHECK_LEVEL")
	}
	if !bound(tasks["check"], "flag", "CHECK_PLAN") {
		problems = append(problems, "no flag with env CHECK_PLAN")
	}
	return verdict("check", problems)
}

func bound(t Task, kind, env string) bool {
	return slices.ContainsFunc(t.Params, func(p Param) bool { return p.Kind == kind && p.Env == env })
}

// CheckTasks: CHECK_TASKS names suites the diff can choose between, so each one exists, declares the
// sources that make it run, and does the work itself: a task that only composes others would hide
// which of them the diff touches.
func CheckTasks(names []string, tasks map[string]Task) Line {
	if len(names) == 0 {
		return verdict("check tasks", []string{"CHECK_TASKS is empty"})
	}
	var problems []string
	for _, name := range names {
		if problem := suiteProblem(name, tasks); problem != "" {
			problems = append(problems, problem)
		}
	}
	return verdict("check tasks", problems)
}

// suiteProblem is what is wrong with a task of CHECK_TASKS, "" when nothing is.
func suiteProblem(name string, tasks map[string]Task) string {
	t, ok := tasks[name]
	if !ok {
		return name + " does not exist"
	}
	if len(t.Sources) == 0 {
		return name + " declares no sources"
	}
	if composes(t) {
		return name + " composes other tasks: name the tasks it runs"
	}
	return ""
}

// composes tells whether a task only runs other tasks. A task file runs its own script, whatever it depends on.
func composes(t Task) bool {
	return !t.Commands && t.File == "" && (len(t.Runs) > 0 || len(t.Depends) > 0)
}

// ADR: .adr-dir names a directory that tracks at least one decision record (NNNN-*.md).
func ADR(adrDir string, present bool, untracked, tracked []string) Line {
	if !present {
		return verdict("adr", []string{notTracked(untracked, ".adr-dir is absent")})
	}
	dir := path.Clean(strings.TrimSpace(adrDir))
	if dir == "." || strings.HasPrefix(dir, "/") {
		return verdict("adr", []string{".adr-dir does not name a directory of the repository"})
	}
	for _, f := range tracked {
		rest, ok := strings.CutPrefix(f, dir+"/")
		if ok && adrRecord.MatchString(rest) {
			return verdict("adr", nil)
		}
	}
	return verdict("adr", []string{"no decision record NNNN-*.md tracked in " + dir})
}

// DocsReadme: docs/README.md exists.
func DocsReadme(present bool, untracked []string) Line {
	if !present {
		return verdict("docs/README.md", []string{notTracked(untracked, "absent")})
	}
	return verdict("docs/README.md", nil)
}

// isPrek tells whether a tool name is prek, whatever its backend (prek, aqua:j178/prek, cargo:prek).
func isPrek(name string) bool {
	return name == "prek" || strings.HasSuffix(name, "/prek") || strings.HasSuffix(name, ":prek")
}

// Prek: a configuration prek reads, and prek pinned in [tools].
func Prek(configured bool, untracked []string, tools []Tool) Line {
	var problems []string
	if !configured {
		problems = append(problems, notTracked(untracked, "no .pre-commit-config.yaml, .pre-commit-config.yml or prek.toml"))
	}
	pinned, found := false, false
	for _, t := range tools {
		if isPrek(t.Name) {
			found = true
			pinned = pinned || exact(t)
		}
	}
	switch {
	case !found:
		problems = append(problems, "prek is not in [tools]")
	case !pinned:
		problems = append(problems, "prek is not pinned to an exact version")
	}
	return verdict("prek", problems)
}

// HookTask is the task a local hook runs (`mise run <task>`).
func HookTask(h Hook) (string, bool) {
	if h.Repo != "local" {
		return "", false
	}
	rest, ok := strings.CutPrefix(h.Entry, miseRunPrefix)
	if !ok {
		return "", false
	}
	for _, field := range strings.Fields(rest) {
		if !strings.HasPrefix(field, "-") {
			return field, true
		}
	}
	return "", false
}

// movingRevs are the names of a branch or a channel, not of a fixed revision. A moving major tag such as `v1`
// is accepted: the audit does not know which tags move.
var movingRevs = []string{"main", "master", "head", "develop", "trunk", "latest", "stable"}

// moving reports a revision that names a branch or a channel (`main`, `refs/heads/x`).
func moving(rev string) bool {
	return strings.HasPrefix(rev, "refs/heads/") || slices.Contains(movingRevs, strings.ToLower(rev))
}

// Revisions are the problems of the upstream repositories of the hooks that are not pinned to a fixed
// revision (a tag or a commit), one per repository, so that a run does not change under the repository.
func Revisions(hooks []Hook) []string {
	var problems []string
	seen := map[string]bool{}
	for _, h := range hooks {
		if !h.upstream() || seen[h.Repo] {
			continue
		}
		seen[h.Repo] = true
		if h.Rev == "" {
			problems = append(problems, h.Repo+" has no revision: pin a tag or a commit")
		} else if moving(h.Rev) {
			problems = append(problems, h.Repo+" is pinned to "+h.Rev+", a moving revision: pin a tag or a commit")
		}
	}
	return problems
}

// LocalHooks: every local hook runs a mise task, and every upstream repository is pinned to a fixed revision.
func LocalHooks(hooks []Hook) Line {
	var bad, problems []string
	for _, h := range hooks {
		if _, ok := HookTask(h); h.Repo == "local" && !ok {
			bad = append(bad, h.ID)
		}
	}
	if len(bad) > 0 {
		problems = append(problems, "local hooks whose entry is not `mise run <task>`: "+strings.Join(bad, ", "))
	}
	return verdict("hooks", append(problems, Revisions(hooks)...))
}

func validatesRenovate(h Hook) bool {
	if !h.Runs() {
		return false
	}
	if task, ok := HookTask(h); ok {
		return strings.Contains(h.ID, "renovate") || strings.Contains(task, "renovate")
	}
	return h.Repo != "local" && h.ID == "renovate-config-validator"
}

// Renovate: a Renovate configuration is tracked, and a hook validates it.
func Renovate(tracked, untracked []string, hooks []Hook) Line {
	if !slices.ContainsFunc(tracked, func(f string) bool { return slices.Contains(renovateFile, f) }) {
		return verdict("renovate", []string{notTracked(untracked, "no Renovate configuration file (renovate.json, .github/renovate.json, ...)")})
	}
	if !slices.ContainsFunc(hooks, validatesRenovate) {
		return verdict("renovate", []string{"no prek hook validates the Renovate configuration (renovate-config-validator, or a local `mise run` hook)"})
	}
	return verdict("renovate", nil)
}

// Legacy: no legacy task runner is declared, none is tracked at the root.
func Legacy(d Declaration, tracked []string) Line {
	var problems []string
	if len(d.LegacyTasks) > 0 {
		problems = append(problems, "[legacy] tasks to move into mise.toml: "+strings.Join(d.LegacyTasks, ", "))
	}
	for _, f := range tracked {
		if slices.Contains(legacyFiles, f) {
			problems = append(problems, f+" is tracked")
		}
	}
	return verdict("legacy", problems)
}

// Socle is the lines of the socle after the declaration, in the order of the spec's table.
func Socle(d Declaration, in SocleFacts) []Line {
	un := func(files []string) []string { return filterIn(in.Untracked, files) }
	lines := []Line{
		withProblems(MiseToml(in.MisePresent, un(miseFiles), in.Mise.Tasks), in.Dropped),
		Tools(in.Mise.Tools),
		TaskDocs(in.Mise.Tasks, in.Mise.Docs, in.DocsFile, in.DocsFilePresent, un([]string{"MISE.md"})),
		TaskArgs(in.Mise.Tasks),
		TaskFiles(in.Mise.Tasks, in.Tracked),
	}
	if shell, required := Shell(in.Mise.Tools, in.Mise.Tasks, in.Hooks, in.Tracked, in.PrekPresent); required {
		lines = append(lines, shell)
	}
	// The levels are not wired for a monorepo yet: its `check` keeps the shape it had before them.
	if d.Layout != "monorepo" {
		lines = append(lines, Check(in.Mise.Tasks), CheckTasks(in.Mise.CheckTasks, in.Mise.Tasks))
	}
	return append(lines,
		ADR(in.ADRDir, in.ADRDirPresent, un([]string{".adr-dir"}), in.Tracked),
		DocsReadme(in.DocsReadme, un([]string{"docs/README.md"})),
		Prek(in.PrekPresent, un(prekFiles), in.Mise.Tools),
		LocalHooks(in.Hooks),
		Renovate(in.Tracked, un(renovateFile), in.Hooks),
		Legacy(d, in.Tracked),
	)
}

// OwnSources keeps the tools and tasks whose configuration file git tracks: a
// file on the disk only, or a local one (`mise.local.toml`, never committed by
// nature), does not count. It returns the files it left out, each with why.
func OwnSources(cfg MiseConfig, tracked []string) (MiseConfig, []string) {
	dropped := map[string]string{}
	counts := func(source string) bool {
		if source == "" {
			return true // outside the folder: an include, judged by mise
		}
		if strings.Contains(path.Base(source), ".local.") {
			dropped[source] = source + " is a local configuration: its tools, tasks and CHECK_TASKS do not count"
			return false
		}
		if !slices.Contains(tracked, source) {
			dropped[source] = source + " is not tracked by git: its tools, tasks and CHECK_TASKS do not count"
			return false
		}
		return true
	}
	own := MiseConfig{Docs: cfg.Docs, Tasks: map[string]Task{}}
	// Unlike a tool, CHECK_TASKS set outside the folder (a global or parent configuration) is not the repository's:
	// CI would not see it.
	if cfg.CheckTasksSource != "" && counts(cfg.CheckTasksSource) {
		own.CheckTasks, own.CheckTasksSource = cfg.CheckTasks, cfg.CheckTasksSource
	}
	for _, t := range cfg.Tools {
		if counts(t.Source) {
			own.Tools = append(own.Tools, t)
		}
	}
	for name, t := range cfg.Tasks {
		if counts(t.Source) {
			own.Tasks[name] = t
		}
	}
	reasons := make([]string, 0, len(dropped))
	for _, source := range sortedKeys(setOf(dropped)) {
		reasons = append(reasons, dropped[source])
	}
	return own, reasons
}

func setOf(m map[string]string) map[string]bool {
	set := make(map[string]bool, len(m))
	for k := range m {
		set[k] = true
	}
	return set
}

// ServiceSocle is what a service of a monorepo is judged on besides its needs:
// the mise configuration, the tools, the descriptions, the arguments, the task
// files and the shell row (the service's own task files, its own prek configuration).
// The rest of the socle (MISE.md, adr, docs/README.md, prek, hooks, Renovate,
// legacy runners) belongs to the root: Renovate reads only the root configuration and
// `mise generate task-docs` documents the tasks of the folder it runs in.
func ServiceSocle(in SocleFacts) []Line {
	un := func(files []string) []string { return filterIn(in.Untracked, files) }
	lines := []Line{
		withProblems(MiseToml(in.MisePresent, un(miseFiles), in.Mise.Tasks), in.Dropped),
		Tools(in.Mise.Tools),
		verdict("tasks", undescribed(in.Mise.Tasks)),
		TaskArgs(in.Mise.Tasks),
		TaskFiles(in.Mise.Tasks, in.Tracked),
	}
	lines = append(lines, verdict("hooks", Revisions(in.Hooks)))
	if shell, required := Shell(in.Mise.Tools, in.Mise.Tasks, in.Hooks, in.Tracked, in.PrekPresent); required {
		lines = append(lines, shell)
	}
	return lines
}

// withProblems adds problems to a line, which becomes MISSING if it was OK.
func withProblems(l Line, problems []string) Line {
	if len(problems) == 0 {
		return l
	}
	if l.Kind == OK {
		return verdict(l.Requirement, problems)
	}
	return verdict(l.Requirement, append([]string{l.Detail}, problems...))
}

// filterIn keeps the files of untracked that are among wanted.
func filterIn(untracked, wanted []string) []string {
	var kept []string
	for _, f := range untracked {
		if slices.Contains(wanted, f) {
			kept = append(kept, f)
		}
	}
	return kept
}

// RenovateFiles are the names under which a Renovate configuration is looked for.
func RenovateFiles() []string { return slices.Clone(renovateFile) }

// SocleFacts is everything the socle rows judge.
type SocleFacts struct {
	Mise            MiseConfig
	MisePresent     bool
	DocsFile        string // content of MISE.md
	DocsFilePresent bool
	ADRDir          string // content of .adr-dir
	ADRDirPresent   bool
	DocsReadme      bool
	PrekPresent     bool
	Hooks           []Hook
	Tracked         []string
	Dropped         []string // why configuration files of mise do not count (not tracked, local)
	Untracked       []string // files the rows look for that are on the disk but not tracked by git
}

// Covered are the tasks that run when an entry (the suites of CHECK_TASKS) or a local hook of the pre-commit stage does:
// through depends, depends_post and the task entries of run, transitively.
// A task a script calls is not among them.
func Covered(entries []string, tasks map[string]Task, hooks []Hook) map[string]bool {
	queue := slices.Clone(entries)
	for _, h := range hooks {
		if task, ok := HookTask(h); ok && h.Lints() {
			queue = append(queue, task)
		}
	}
	return reachFrom(queue, tasks)
}

// Entries are the tasks whose run covers the needs of a folder: the suites of CHECK_TASKS, or for a monorepo (its root and
// its services, which the levels do not serve yet) the `check` task, which composes what a pass runs.
func Entries(d Declaration, service bool, checkTasks []string) []string {
	if service || d.Layout == "monorepo" {
		return []string{"check"}
	}
	return checkTasks
}

// reachFrom are the tasks that run when the queued ones do, transitively.
func reachFrom(queue []string, tasks map[string]Task) map[string]bool {
	reached := map[string]bool{}
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		task, ok := tasks[name]
		if !ok || reached[name] {
			continue
		}
		reached[name] = true
		queue = append(queue, expand(task.Depends, tasks)...)
		queue = append(queue, expand(task.DependsPost, tasks)...)
		queue = append(queue, expand(task.Runs, tasks)...)
	}
	return reached
}

// expand turns references (a name, possibly followed by arguments, or a pattern) into task names.
func expand(refs []string, tasks map[string]Task) []string {
	var names []string
	for _, ref := range refs {
		fields := strings.Fields(ref)
		if len(fields) == 0 {
			continue
		}
		pattern := globRegexp(fields[0])
		for _, name := range sortedNames(tasks) {
			if pattern.MatchString(name) {
				names = append(names, name)
			}
		}
	}
	return names
}

// globRegexp reads a task reference as mise does: `*` stands for any characters
// within a `:`-separated segment, `**` for any characters at all.
func globRegexp(pattern string) *regexp.Regexp {
	quoted := regexp.QuoteMeta(pattern)
	quoted = strings.ReplaceAll(quoted, `\*\*`, ".*")
	quoted = strings.ReplaceAll(quoted, `\*`, "[^:]*")
	return regexp.MustCompile("^" + quoted + "$")
}

// UnlistedFolders are the folders of a monorepo that hold a tracked stack.toml
// or mise configuration (mise.toml, .mise.toml, .config/mise.toml,
// mise/config.toml) without being the root or a service of config_roots, or
// under one. Each is a MISSING line: such a folder would otherwise go unaudited.
// A folder with no configuration file is not a service as far as the audit can tell.
func UnlistedFolders(tracked, services []string) []Line {
	seen := map[string]bool{}
	for _, f := range tracked {
		if folder, ok := configFolder(f); ok && folder != "." && !within(folder, services) {
			seen[folder] = true
		}
	}
	var lines []Line
	for _, folder := range sortedKeys(seen) {
		lines = append(lines, Line{Kind: Missing, Requirement: folder + "/config_roots",
			Detail: "folder not listed in config_roots of the root mise.toml"})
	}
	return lines
}

// configFolder is the folder a tracked file configures, when it is a stack.toml or a mise configuration.
func configFolder(file string) (string, bool) {
	if path.Base(file) == "stack.toml" {
		return path.Dir(file), true
	}
	for _, p := range miseConfigPaths {
		if file == p {
			return ".", true
		}
		if folder, ok := strings.CutSuffix(file, "/"+p); ok {
			return folder, true
		}
	}
	return "", false
}

// within reports a folder that is one of the services or under one.
func within(folder string, services []string) bool {
	return slices.ContainsFunc(services, func(s string) bool { return folder == s || strings.HasPrefix(folder, s+"/") })
}

func sortedKeys(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
