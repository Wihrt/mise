// Package quality is the one gate of a merge request: it plays every control in order, judges each, and answers PASS,
// FAIL or nothing to conclude. It reaches git, mise and the file system through the ports below.
package quality

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Wihrt/mise/harness/internal/app/check"
	"github.com/Wihrt/mise/harness/internal/app/gate"
	"github.com/Wihrt/mise/harness/internal/app/local"
	"github.com/Wihrt/mise/harness/internal/app/revision"
	"github.com/Wihrt/mise/harness/internal/domain/evidence"
	"github.com/Wihrt/mise/harness/internal/domain/rules"
)

// State is what a control said. The zero value is NoVerdict: a control that says nothing never passes.
type State int

// The states.
const (
	NoVerdict State = iota
	Pass
	Fail
)

func (s State) String() string {
	return [...]string{"NO VERDICT", "PASS", "FAIL"}[s]
}

// Verdict is the outcome of a control: its state and the lines it prints.
type Verdict struct {
	State State
	Lines []string
	// Broken says that the gate cannot conclude (git failed, a panic): it stops, and its exit code is 2.
	Broken bool
}

// Control is one check of the gate.
type Control struct {
	Name string
	Run  func() Verdict
}

// Git runs git in a directory and returns its exit code and standard output.
type Git interface {
	Run(dir string, args ...string) (code int, stdout string)
}

// Mise reads what mise loads and resolves for a folder, and runs `mise run` there, both streams copied to out.
type Mise interface {
	// Configs are the configuration files mise loads, those of _.file included, when told to ignore the ignored paths:
	// a configuration leaves the list with what it declares, a file a configuration kept loads with _.file stays.
	Configs(ctx context.Context, dir string, ignored []string) ([]string, error)
	// TaskFiles are the files the tasks come from.
	TaskFiles(ctx context.Context, dir string) ([]string, error)
	// EnvSources are the variables each file sets, the scripts of _.source included.
	EnvSources(ctx context.Context, dir string) (map[string][]string, error)
	// Redacted are the values mise is told to hide.
	Redacted(ctx context.Context, dir string) ([]string, error)
	Env(ctx context.Context, dir string) (map[string]string, error)
	Run(ctx context.Context, dir string, args []string, out io.Writer) (int, error)
}

// Files is the file system of the pass.
type Files interface {
	IsCharDevice(path string) bool
	Resolve(path string) string
	Exists(path string) bool
	// Names are the entries of a folder, none when it does not exist.
	Names(dir string) ([]string, error)
	RemoveAll(path string) error
	Put(path, content string) error
	Append(path, content string) error
	// TempDir creates a new empty folder.
	TempDir() (string, error)
	List(dir string) ([]string, error)
	ReadLimited(path string, max int64) (string, error)
	Read(path string) (string, error)
}

// Deps are what the gate is built over.
type Deps struct {
	// Context ends the pass when the process is interrupted; nil means never.
	Context context.Context
	Git     Git
	Mise    Mise
	Files   Files
	Out     io.Writer
	Getenv  func(string) string
	Setenv  func(name, value string) error
	// Rules lists the changes to the rules between two revisions.
	Rules func(repo, base, head string) ([]rules.Change, error)
	// Criteria are the violations of the registry and the number of planned criteria.
	Criteria func(repo, head string) (violations []string, planned int, err error)
	// Tests judges what the suites proved.
	Tests func(gate.TestsOptions) ([]evidence.Finding, error)
	// Exceptions are the [exceptions.tests] of the stack.toml of the commit.
	Exceptions func(repo, head string) (evidence.Exceptions, error)
	// Summarize renders the report of the suites; it never changes the verdict.
	Summarize func(check.SummaryOptions)
	// Gates are more controls on what head changes since base, both SHAs: those of static execute nothing of the
	// repository and are played before anything that does, those of late after the tests gate. nil: none.
	Gates func(base, head string) (static, late []Control)
}

// Options are the arguments of one pass. Without Tasks, they are those of CHECK_TASKS.
type Options struct {
	Repo, Base string
	Tasks      []string
}

// Service is the gate.
type Service struct{ Deps }

// New builds the gate.
func New(d Deps) *Service {
	if d.Context == nil {
		d.Context = context.Background()
	}
	return &Service{Deps: d}
}

// pass is one run of the gate.
type pass struct {
	*Service
	// base, head and ancestor, their merge base, are the SHAs settled before anything runs.
	repo, base, head, ancestor string
	// judged are the commits of base..head, as listed before anything ran.
	judged string
	tasks  []string
	// scratch holds the report of mise; reports is the folder of the suites, the pass's own when the caller names none.
	scratch, reports string
	owned            bool
	suites           *suiteRun
	// announced are the untracked env files already named; hidden replaces the values mise redacts.
	announced map[string]bool
	hidden    *strings.Replacer
}

// result is a control that was planned and what it said.
type result struct {
	name    string
	verdict Verdict
}

func (s *Service) say(format string, a ...any) { _, _ = fmt.Fprintf(s.Out, format+"\n", a...) }

// Run plays the gate and returns its exit code: 0 PASS, 1 FAIL, 2 nothing to conclude. The last line is PASS or FAIL.
func (s *Service) Run(o Options) (code int) {
	defer func() {
		if cause := recover(); cause != nil {
			s.say("\n%s\nFAIL", strings.Join(broken("panic: %v", cause).Lines, "\n"))
			code = 2
		}
	}()
	p, err := s.prepare(o)
	if err != nil {
		s.say("ERROR: %s\nFAIL", rules.Escape(err.Error()))
		return 2
	}
	defer func() { _ = s.Files.RemoveAll(p.scratch) }()
	results := p.playAll(p.controls())
	// What the suites started is stopped whatever happened before, then the tree is looked at once more.
	if down := s.Getenv("CHECK_DOWN"); down != "" {
		results = append(results, p.play(Control{Name: "down (" + down + ")", Run: p.down(down)}))
	}
	results = append(results, p.play(Control{Name: "unchanged tree", Run: p.unchanged}))
	return p.conclude(results)
}

// prepare checks, before anything runs, that the pass can conclude.
func (s *Service) prepare(o Options) (*pass, error) {
	p := &pass{Service: s, repo: s.Files.Resolve(o.Repo), announced: map[string]bool{}, hidden: strings.NewReplacer()}
	var err error
	if p.base, err = revision.Commit(s.Git, p.repo, o.Base); err != nil {
		return nil, err
	}
	if p.head, err = p.tree(); err != nil {
		return nil, err
	}
	commits, err := p.ranged()
	if err != nil {
		return nil, err
	}
	if err := p.environment(); err != nil {
		return nil, err
	}
	if p.tasks, err = s.tasks(o.Tasks); err != nil {
		return nil, err
	}
	if err := p.gateFiles(); err != nil {
		return nil, err
	}
	if p.scratch, err = s.Files.TempDir(); err != nil {
		return nil, err
	}
	p.suites = &suiteRun{pass: p}
	// A range that holds nothing shows: every control of one passes.
	s.say("BASE %s HEAD %s COMMITS %s", p.base, p.head, commits)
	return p, nil
}

// ranged settles the merge base of the pass and counts the commits judged.
func (p *pass) ranged() (string, error) {
	code, ancestor := p.Git.Run(p.repo, "merge-base", p.base, p.head)
	if code != 0 {
		return "", fmt.Errorf("%s and HEAD have no common ancestor (git merge-base exit %d)", p.base, code)
	}
	p.ancestor = strings.TrimSpace(ancestor)
	commits, err := p.commits()
	p.judged = commits
	return strconv.Itoa(len(strings.Fields(commits))), err
}

// commits lists the range base..head as git reads it now.
func (p *pass) commits() (string, error) {
	code, list := p.Git.Run(p.repo, "rev-list", p.base+".."+p.head)
	if code != 0 {
		return "", fmt.Errorf("git rev-list failed with exit %d", code)
	}
	return list, nil
}

// tree is the commit of HEAD, and an error when what the pass would read is not that commit.
func (p *pass) tree() (string, error) {
	code, head := p.Git.Run(p.repo, "rev-parse", "--verify", "HEAD")
	if code != 0 {
		return "", errors.New("git rev-parse HEAD failed")
	}
	var modified strings.Builder
	status, err := local.NewDirty(p.Git, p.Files, &modified).Run(p.repo)
	if err != nil {
		return "", err
	}
	if status != 0 {
		return "", fmt.Errorf("the working tree is modified, commit first: %s", strings.Join(strings.Split(strings.TrimSpace(modified.String()), "\n"), ", "))
	}
	top, tracked, err := p.index()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(head), p.configuration(top, tracked)
}

// top is the root of the repository.
func (p *pass) top() (string, error) {
	code, top := p.Git.Run(p.repo, "rev-parse", "--show-toplevel")
	if code != 0 {
		return "", errors.New("git rev-parse --show-toplevel failed")
	}
	return strings.TrimSpace(top), nil
}

// index is the root of the repository and the files git tracks there. It refuses those whose changes git status is told
// not to see: assume-unchanged (a lower case letter), and skip-worktree (S) when the file is there.
func (p *pass) index() (string, map[string]bool, error) {
	code, index := p.Git.Run(p.repo, "ls-files", "-v", "-z", "--full-name", ":/")
	if code != 0 {
		return "", nil, errors.New("git ls-files failed")
	}
	top, err := p.top()
	if err != nil {
		return "", nil, err
	}
	tracked := map[string]bool{}
	for _, entry := range strings.Split(index, "\x00") {
		tag, file, ok := strings.Cut(entry, " ")
		if ok && (tag != strings.ToUpper(tag) || tag == "S" && p.Files.Exists(filepath.Join(top, file))) {
			return "", nil, fmt.Errorf("git is told not to see the changes of %s (git update-index)", file)
		}
		tracked[file] = true
	}
	return top, tracked, nil
}

// configuration refuses a mise configuration, task file or script of the repository that git does not track: it would
// change what the gate runs, and no merge request shows it. An env file a configuration git knows, or one outside the
// repository, loads with _.file is admitted and named: secrets are not committed. The .tdd folder counts too: the red
// proof runs under it.
func (p *pass) configuration(top string, tracked map[string]bool) error {
	dirs := []string{p.repo}
	if scratch := filepath.Join(p.repo, ".tdd"); p.Files.Exists(scratch) {
		dirs = append(dirs, scratch)
	}
	// Every configuration is judged before the tasks and the environment are asked for, which reads them.
	envFiles := map[string]bool{}
	for _, dir := range dirs {
		if err := p.untrackedConfigs(dir, top, tracked, envFiles); err != nil {
			return err
		}
	}
	for _, dir := range dirs {
		if err := p.taskFiles(dir, top, tracked); err != nil {
			return err
		}
	}
	for _, dir := range dirs {
		if err := p.envSources(dir, top, tracked, envFiles); err != nil {
			return err
		}
	}
	p.announce(top, envFiles)
	return nil
}

// untrackedConfigs adds to envFiles the files of the repository git does not track that are there through _.file alone:
// those mise still lists when told to ignore every untracked file. The others are configurations of their own, or
// declared by one.
func (p *pass) untrackedConfigs(dir, top string, tracked, envFiles map[string]bool) error {
	listed, err := p.Mise.Configs(p.Context, dir, nil)
	if err != nil {
		return err
	}
	var untracked []string
	for _, file := range listed {
		if p.trackedFile(top, tracked, file) != nil {
			untracked = append(untracked, file)
		}
	}
	if len(untracked) == 0 {
		return nil
	}
	kept, err := p.Mise.Configs(p.Context, dir, untracked)
	if err != nil {
		return err
	}
	for _, file := range untracked {
		if !slices.Contains(kept, file) {
			return p.trackedFile(top, tracked, file)
		}
		envFiles[file] = true
	}
	return nil
}

func (p *pass) taskFiles(dir, top string, tracked map[string]bool) error {
	files, err := p.Mise.TaskFiles(p.Context, dir)
	if err != nil {
		return err
	}
	for _, file := range files {
		if err := p.trackedFile(top, tracked, file); err != nil {
			return err
		}
	}
	return nil
}

// envSources refuses an untracked script that sets variables, and an env file that sets one of the gate's own.
func (p *pass) envSources(dir, top string, tracked, envFiles map[string]bool) error {
	sources, err := p.Mise.EnvSources(p.Context, dir)
	if err != nil {
		return err
	}
	for _, file := range slices.Sorted(maps.Keys(sources)) {
		refusal := p.trackedFile(top, tracked, file)
		if refusal == nil {
			continue
		}
		if !envFiles[file] {
			return refusal
		}
		if i := slices.IndexFunc(sources[file], changesTheGate); i >= 0 {
			return fmt.Errorf("%s is not tracked by git and sets %s, which changes the gate itself: set it in a configuration git tracks, or not at all", p.shown(top, file), sources[file][i])
		}
	}
	return nil
}

func changesTheGate(name string) bool {
	return name == "PATH" || strings.HasPrefix(name, "CHECK_") || strings.HasPrefix(name, "MISE_")
}

// announce names once each untracked env file the pass reads; neither its variables nor their values.
func (p *pass) announce(top string, envFiles map[string]bool) {
	for _, file := range slices.Sorted(maps.Keys(envFiles)) {
		if !p.announced[file] && p.Files.Exists(file) {
			p.announced[file] = true
			p.say("UNTRACKED ENV %s", rules.Escape(p.shown(top, file)))
		}
	}
}

// shown is the name of a file the way a line gives it: from the root of the repository when it lies there.
func (p *pass) shown(top, file string) string {
	if name, inside := within(top, file); inside {
		return name
	}
	return file
}

// trackedFile refuses a file of the repository that git does not track, under the name mise gives it or the one its
// symbolic links lead to. A file outside the repository, or fetched from elsewhere, is not the repository's.
func (p *pass) trackedFile(top string, tracked map[string]bool, file string) error {
	if strings.Contains(file, "://") || strings.HasPrefix(file, "git::") {
		return nil
	}
	if !filepath.IsAbs(file) {
		file = filepath.Join(p.repo, file)
	}
	refuse := func(name string) error {
		return fmt.Errorf("%s is not tracked by git: mise loads it and no merge request shows it (commit it or remove it)", name)
	}
	// The name may go through a tracked symbolic link: the link is what git knows of it.
	if name, inside := within(top, file); inside {
		known := false
		for n := name; n != "." && !known; n = filepath.Dir(n) {
			known = tracked[n]
		}
		if !known {
			return refuse(name)
		}
	}
	if name, inside := within(top, p.Files.Resolve(file)); inside && !tracked[name] {
		return refuse(name)
	}
	return nil
}

// within is the path of file relative to the folder, and whether it lies under it.
func within(folder, file string) (string, bool) {
	name, err := filepath.Rel(folder, file)
	return name, err == nil && name != ".." && !strings.HasPrefix(name, "../")
}

// gateFiles settles where the pass writes, and refuses a place of the repository git does not ignore: the pass would
// end modifying the tree it judges.
func (p *pass) gateFiles() error {
	p.reports = p.Getenv("CHECK_REPORT_DIR")
	p.owned = p.reports == ""
	if p.owned {
		p.reports = defaultReports
	}
	p.reports = p.absolute(p.reports)
	written := []string{filepath.Join(p.reports, marker)}
	if junit := p.Getenv("CHECK_JUNIT"); junit != "" {
		junit = p.absolute(junit)
		if err := p.export(map[string]string{"CHECK_JUNIT": junit}); err != nil {
			return err
		}
		written = append(written, junit)
	}
	top, err := p.top()
	if err != nil {
		return err
	}
	for _, file := range written {
		if _, inside := within(top, file); !inside {
			continue
		}
		if code, _ := p.Git.Run(p.repo, "check-ignore", "-q", "--", file); code != 0 {
			return fmt.Errorf("git does not ignore %s, which the gate writes: add .tdd/ to .gitignore (or ignore the folder you name)", file)
		}
	}
	return nil
}

// absolute reads a path from the repository.
func (p *pass) absolute(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(p.repo, path)
}

// environment exports what mise-tasks/check had from mise: the CHECK_* variables mise resolves for the repository
// that the process does not set, the pairs of CHECK_ENV over them, then the merge base of the pass.
func (p *pass) environment() error {
	resolved, err := p.Mise.Env(p.Context, p.repo)
	if err != nil {
		return err
	}
	if err := p.redactions(); err != nil {
		return err
	}
	set := map[string]string{}
	for name, value := range resolved {
		if strings.HasPrefix(name, "CHECK_") && p.Getenv(name) == "" {
			set[name] = value
		}
	}
	if err := p.export(set); err != nil {
		return err
	}
	pairs := map[string]string{}
	for _, pair := range strings.Fields(p.Getenv("CHECK_ENV")) {
		name, value, ok := strings.Cut(pair, "=")
		if !ok {
			return fmt.Errorf("CHECK_ENV entry '%s' has no '=': write NAME=value", pair)
		}
		pairs[name] = value
	}
	if err := p.export(pairs); err != nil {
		return err
	}
	return p.export(map[string]string{"CHECK_BASE": p.ancestor})
}

// redactions learns the values mise is told to hide. mise hides them in the output of the tasks, not in the reports of
// the suites, which the pass quotes.
func (p *pass) redactions() error {
	values, err := p.Mise.Redacted(p.Context, p.repo)
	if err != nil {
		return err
	}
	// The longest first: a value may hold another one.
	slices.SortFunc(values, func(a, b string) int { return len(b) - len(a) })
	var pairs []string
	for _, v := range values {
		if v != "" {
			pairs = append(pairs, v, "[redacted]")
		}
	}
	p.hidden = strings.NewReplacer(pairs...)
	return nil
}

// mask replaces the redacted values of s.
func (p *pass) mask(s string) string { return p.hidden.Replace(s) }

func (s *Service) export(values map[string]string) error {
	for name, value := range values {
		if err := s.Setenv(name, value); err != nil {
			return fmt.Errorf("cannot set %s: %w", name, err)
		}
	}
	return nil
}

// tasks are the suites of the pass: at least one, and none that mise would read as an option.
func (s *Service) tasks(given []string) ([]string, error) {
	if given == nil {
		given = strings.Fields(s.Getenv("CHECK_TASKS"))
	}
	if len(given) == 0 {
		return nil, errors.New("CHECK_TASKS is empty: name the tasks of the gate in mise.toml")
	}
	for _, t := range given {
		if strings.HasPrefix(t, "-") || t == ":::" {
			return nil, fmt.Errorf("CHECK_TASKS: %s is not a task name", t)
		}
	}
	return given, s.export(map[string]string{"CHECK_TASKS": strings.Join(given, " ")})
}

// controls are those planned for the pass, in order: the rules and the gates that execute nothing of the repository,
// then the lint, the registry, the suites and the gates that need what those wrote.
func (p *pass) controls() []Control {
	var static, late []Control
	if p.Gates != nil {
		static, late = p.Gates(p.base, p.head)
	}
	controls := append([]Control{{Name: "rules", Run: p.rules}}, static...)
	controls = append(controls, Control{Name: "lint", Run: p.lint}, Control{Name: "criteria", Run: p.criteria})
	for _, t := range p.tasks {
		controls = append(controls, Control{Name: t, Run: func() Verdict { return p.suites.judge(t) }})
	}
	controls = append(controls, Control{Name: "mise run", Run: p.suites.rest}, Control{Name: "tests gate", Run: p.testsGate})
	return append(controls, late...)
}

// playAll plays the controls until one cannot conclude; those left have no verdict.
func (p *pass) playAll(controls []Control) []result {
	results := make([]result, len(controls))
	stopped := false
	for i, c := range controls {
		results[i] = result{name: c.Name}
		if !stopped {
			results[i] = p.play(c)
			stopped = results[i].verdict.Broken
		}
	}
	return results
}

// play runs one control and prints its lines. A control that panics, or during which the pass was interrupted, has no
// verdict.
func (p *pass) play(c Control) (r result) {
	r.name = c.Name
	defer func() {
		if cause := recover(); cause != nil {
			r.verdict = broken("panic: %v", cause)
		}
		for _, l := range r.verdict.Lines {
			p.say("%s", p.mask(l))
		}
	}()
	r.verdict = c.Run()
	if p.Context.Err() != nil {
		r.verdict = broken("interrupted")
	}
	return r
}

func broken(format string, a ...any) Verdict {
	return Verdict{Broken: true, Lines: []string{"ERROR: " + rules.Escape(fmt.Sprintf(format, a...))}}
}

func passed(ok bool, lines ...string) Verdict {
	if ok {
		return Verdict{State: Pass, Lines: lines}
	}
	return Verdict{State: Fail, Lines: lines}
}

// rules shows what the merge request changes to the rules. It does not fail the pass: the approval is asked on GitHub.
func (p *pass) rules() Verdict {
	changes, err := p.Rules(p.repo, p.base, p.head)
	if err != nil {
		return broken("rules: %v", err)
	}
	var lines []string
	for _, c := range changes {
		lines = append(lines, c.Line())
	}
	p.jobSummary("La règle a changé", lines)
	if slices.ContainsFunc(changes, rules.Change.NeedsApproval) {
		lines = append(lines, "approval required on GitHub")
	}
	return Verdict{State: Pass, Lines: lines}
}

// mise runs `mise run`, printing what it prints.
func (p *pass) mise(ctx context.Context, out io.Writer, args ...string) (int, error) {
	p.say("$ mise run %s", strings.Join(args, " "))
	// Never a file: the task gets a pipe, so a process it leaves behind writes nothing once the run is over.
	return p.Mise.Run(ctx, p.repo, args, struct{ io.Writer }{out})
}

// task is a control that is one mise task.
func (p *pass) task(ctx context.Context, name string) Verdict {
	code, err := p.mise(ctx, p.Out, "--force", name)
	if err != nil {
		return broken("mise run %s: %v", name, err)
	}
	return passed(code == 0)
}

func (p *pass) lint() Verdict { return p.task(p.Context, "lint") }

// down stops what the suites started, even after an interruption.
func (p *pass) down(name string) func() Verdict {
	return func() Verdict { return p.task(context.WithoutCancel(p.Context), name) }
}

func (p *pass) criteria() Verdict {
	violations, planned, err := p.Criteria(p.repo, p.head)
	if err != nil {
		return broken("criteria: %v", err)
	}
	lines := slices.Clone(violations)
	if planned > 0 {
		lines = append(lines, fmt.Sprintf("PLANNED %d", planned))
	}
	return passed(len(violations) == 0, lines...)
}

// testsGate judges what the suites proved, and the red of the acceptance commits.
func (p *pass) testsGate() Verdict {
	findings, err := p.Tests(gate.TestsOptions{
		Repo: p.repo, Report: p.suites.report(), Reports: p.reports, Level: "full", Base: p.base, Head: p.head,
		CheckTasks: p.tasks, Summary: p.Getenv("GITHUB_STEP_SUMMARY"),
	})
	if err != nil {
		return broken("tests gate: %v", err)
	}
	var lines, blocking, characterized []string
	for _, f := range findings {
		lines = append(lines, f.Line())
		if f.Kind == evidence.Characterization {
			characterized = append(characterized, f.Line())
		}
		if f.Blocking() {
			blocking = append(blocking, f.Line())
		}
	}
	p.jobSummary("Caractérisation", characterized)
	p.jobSummary("La porte des tests", blocking)
	return passed(len(blocking) == 0, lines...)
}

// unchanged says whether the commit judged is still the one on the disk.
func (p *pass) unchanged() Verdict {
	head, err := p.tree()
	if err != nil {
		return broken("HEAD or the working tree changed during the pass: %v", err)
	}
	if head != p.head {
		return broken("HEAD changed during the pass: %s, was %s", head, p.head)
	}
	// A history cut or grafted during the pass gives the gates another range than the one announced.
	switch commits, err := p.commits(); {
	case err != nil:
		return broken("the history changed during the pass: %v", err)
	case commits != p.judged:
		return broken("the history changed during the pass: base..HEAD no longer lists the same commits")
	}
	return Verdict{State: Pass}
}

// jobSummary adds a section to the job summary of GitHub Actions, when there is one and something to say. It masks
// what it writes, so that no caller has to.
func (p *pass) jobSummary(title string, lines []string) {
	file := p.Getenv("GITHUB_STEP_SUMMARY")
	if file == "" || len(lines) == 0 {
		return
	}
	if err := p.Files.Append(file, p.mask("\n## "+title+"\n\n- "+strings.Join(lines, "\n- ")+"\n")); err != nil {
		p.say("warning: cannot write the job summary: %v", err)
	}
}

// conclude prints the summary of the suites, then every control with its state, then the verdict.
func (p *pass) conclude(results []result) int {
	p.say("")
	p.suites.summarize()
	code := 0
	lines := make([]string, 0, len(results))
	for _, r := range results {
		lines = append(lines, r.verdict.State.String()+" "+rules.Escape(r.name))
		if r.verdict.State != Pass {
			code = max(code, 1)
		}
		if r.verdict.Broken {
			code = 2
		}
	}
	p.jobSummary("qg run", lines)
	p.say("\nqg run:\n%s", strings.Join(lines, "\n"))
	if code == 0 {
		p.say("PASS")
		return 0
	}
	p.say("FAIL")
	return code
}
