package quality

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/app/check"
	"github.com/Wihrt/mise/harness/internal/app/gate"
	"github.com/Wihrt/mise/harness/internal/domain/evidence"
	"github.com/Wihrt/mise/harness/internal/domain/rules"
)

// fakeGit answers the commands of a pass over a clean tree; a test changes one field.
type fakeGit struct {
	head, status, index string
	// listed are the commits of the range.
	listed       string
	listFails    bool
	missing      bool // no git on the machine
	noBase       bool
	ancestorCode int
	// notIgnored are the paths git check-ignore does not match.
	notIgnored []string
}

func (g *fakeGit) Run(_ string, args ...string) (int, string) {
	if g.missing {
		return 127, ""
	}
	switch {
	case args[0] == "rev-parse" && args[len(args)-1] == "--show-toplevel":
		return 0, "/repo\n"
	case args[0] == "merge-base":
		return g.ancestorCode, "merge-sha\n"
	case args[0] == "rev-list":
		if g.listFails {
			return 128, ""
		}
		return 0, g.listed
	case args[0] == "rev-parse" && strings.HasPrefix(args[len(args)-1], "HEAD"):
		return 0, g.head + "\n"
	case args[0] == "rev-parse":
		if g.noBase {
			return 128, ""
		}
		return 0, "base-sha\n"
	case args[0] == "status":
		return 0, g.status
	case args[0] == "check-ignore":
		if slices.Contains(g.notIgnored, args[len(args)-1]) {
			return 1, ""
		}
		return 0, ""
	case args[0] == "ls-files":
		return 0, g.index
	}
	return 1, ""
}

type call struct {
	args []string
	env  map[string]string
}

// fakeMise records the calls; play stands for what a `mise run` of the suites does.
type fakeMise struct {
	env    map[string]string
	noMise error
	// configs and taskFiles are what mise loads, by the folder asked.
	configs, taskFiles map[string][]string
	// declared are the files mise still lists when told to ignore them: those of _.file.
	declared   []string
	envSources map[string]map[string][]string
	secrets    []string
	// prints is what every run writes.
	prints string
	// outs are the writers the runs were given.
	outs    []io.Writer
	calls   []call
	environ map[string]string
	play    func(dir string, args []string) int
}

func (m *fakeMise) Env(context.Context, string) (map[string]string, error) { return m.env, m.noMise }

func (m *fakeMise) Configs(_ context.Context, dir string, ignored []string) ([]string, error) {
	var listed []string
	for _, f := range m.configs[dir] {
		if !slices.Contains(ignored, f) || slices.Contains(m.declared, f) {
			listed = append(listed, f)
		}
	}
	return listed, m.noMise
}

func (m *fakeMise) TaskFiles(_ context.Context, dir string) ([]string, error) {
	return m.taskFiles[dir], nil
}

func (m *fakeMise) EnvSources(_ context.Context, dir string) (map[string][]string, error) {
	return m.envSources[dir], nil
}

func (m *fakeMise) Redacted(context.Context, string) ([]string, error) { return m.secrets, nil }

func (m *fakeMise) Run(_ context.Context, _ string, args []string, out io.Writer) (int, error) {
	m.outs = append(m.outs, out)
	_, _ = io.WriteString(out, m.prints)
	env := map[string]string{}
	for k, v := range m.environ {
		env[k] = v
	}
	m.calls = append(m.calls, call{args: args, env: env})
	if m.play != nil {
		return m.play(m.environ["CHECK_REPORT_DIR"], args), nil
	}
	return 0, nil
}

func (m *fakeMise) ran(word string) bool {
	return slices.ContainsFunc(m.calls, func(c call) bool { return slices.Contains(c.args, word) })
}

type fixture struct {
	t       *testing.T
	git     *fakeGit
	mise    *fakeMise
	deps    Deps
	out     bytes.Buffer
	repo    string
	files   *memFiles
	changes []rules.Change
}

// reportFile is the value of --report-file.
func reportFile(args []string) string { return args[slices.Index(args, "--report-file")+1] }

const junit = `<testsuite><testcase name="T1"/></testsuite>`

// green is what honest suites write.
func green(files *memFiles) func(string, []string) int {
	return func(dir string, args []string) int {
		if !slices.Contains(args, "--report-file") {
			return 0
		}
		files.files[reportFile(args)] = `{"version":1,"status":"passed","tasks":[{"name":"test:a","status":"passed"},{"name":"mutation:a","status":"passed"}]}`
		files.files[filepath.Join(dir, "test-a.xml")] = junit
		files.files[filepath.Join(dir, "mutation-a.verdict")] = "PASS\n"
		return 0
	}
}

func newPass(t *testing.T) *fixture {
	t.Helper()
	p := &fixture{t: t, git: &fakeGit{head: "h1", listed: "c1\nc2\nc3\n"}, repo: "/repo", files: &memFiles{files: map[string]string{}}}
	environ := map[string]string{}
	p.mise = &fakeMise{env: map[string]string{"CHECK_TASKS": "test:a mutation:a"}, environ: environ, play: green(p.files)}
	p.deps = Deps{
		Git: p.git, Mise: p.mise, Files: p.files, Out: &p.out,
		Getenv:     func(k string) string { return environ[k] },
		Setenv:     func(k, v string) error { environ[k] = v; return nil },
		Rules:      func(string, string, string) ([]rules.Change, error) { return p.changes, nil },
		Criteria:   func(string, string) ([]string, int, error) { return nil, 0, nil },
		Exceptions: func(string, string) (evidence.Exceptions, error) { return nil, nil },
		Tests:      func(gate.TestsOptions) ([]evidence.Finding, error) { return nil, nil },
		Summarize:  func(check.SummaryOptions) {},
	}
	return p
}

func (p *fixture) run() (int, string) {
	p.out.Reset()
	code := New(p.deps).Run(Options{Repo: p.repo, Base: "main"})
	return code, p.out.String()
}

func lastLine(out string) string {
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	return lines[len(lines)-1]
}

func want(t *testing.T, code int, out string, wantCode int, lines ...string) {
	t.Helper()
	verdict := "PASS"
	if wantCode != 0 {
		verdict = "FAIL"
	}
	if code != wantCode || lastLine(out) != verdict {
		t.Errorf("exit %d, last line %q; want %d, %s:\n%s", code, lastLine(out), wantCode, verdict, out)
	}
	for _, l := range lines {
		if !strings.Contains(out, l) {
			t.Errorf("output lacks %q:\n%s", l, out)
		}
	}
}

// after are controls played with the gates that need what the suites wrote.
func after(controls []Control) func(string, string) ([]Control, []Control) {
	return func(string, string) ([]Control, []Control) { return nil, controls }
}

func red() Verdict { return Verdict{State: Fail} }

func TestRunPassesAndNamesEveryControl(t *testing.T) {
	p := newPass(t)
	code, out := p.run()
	want(t, code, out, 0, "PASS rules", "PASS lint", "PASS criteria", "PASS test:a", "PASS mutation:a", "PASS tests gate", "PASS unchanged tree")
	if got := p.mise.calls[0].args; !slices.Equal(got, []string{"--force", "lint"}) {
		t.Errorf("first mise run %q", got)
	}
	suites := p.mise.calls[1]
	if got := suites.args[:5]; !slices.Equal(got, []string{"--jobs", "1", "--force", "--continue-on-error", "--report-file"}) {
		t.Errorf("suites run with %q", got)
	}
	if got := suites.args[6:]; !slices.Equal(got, []string{"test:a", ":::", "mutation:a"}) {
		t.Errorf("tasks %q", got)
	}
	if len(p.mise.calls) != 2 {
		t.Errorf("%d mise runs", len(p.mise.calls))
	}
	if suites.env["CHECK_BASE"] != "merge-sha" || suites.env["CHECK_LEVEL"] != "" || suites.env["CHECK_REPORT_DIR"] != filepath.Join(p.repo, ".tdd/check-report") {
		t.Errorf("environment of the suites: %v", suites.env)
	}
}

func TestRunNamesEveryFailedControl(t *testing.T) {
	p := newPass(t)
	p.deps.Gates = after([]Control{{Name: "one", Run: red}, {Name: "two", Run: red}, {Name: "three", Run: func() Verdict { return Verdict{State: Pass} }}})
	code, out := p.run()
	want(t, code, out, 1, "FAIL one", "FAIL two", "PASS three")
}

func TestRunNoVerdictFails(t *testing.T) {
	p := newPass(t)
	p.deps.Gates = after([]Control{{Name: "silent", Run: func() Verdict { return Verdict{} }}})
	code, out := p.run()
	want(t, code, out, 1, "NO VERDICT silent")
}

func TestRunAPanicIsNeverAPass(t *testing.T) {
	p := newPass(t)
	p.deps.Gates = after([]Control{{Name: "boom", Run: func() Verdict { panic("kaboom") }}})
	code, out := p.run()
	want(t, code, out, 2, "NO VERDICT boom", "kaboom")
}

func TestRunAControlThatCannotConcludeStopsTheGate(t *testing.T) {
	p := newPass(t)
	p.deps.Rules = func(string, string, string) ([]rules.Change, error) { return nil, errors.New("git diff failed") }
	code, out := p.run()
	want(t, code, out, 2, "git diff failed", "NO VERDICT rules", "NO VERDICT lint")
	if len(p.mise.calls) != 0 {
		t.Errorf("mise ran after a git failure: %v", p.mise.calls)
	}
}

func TestRunPreconditions(t *testing.T) {
	cases := map[string]struct {
		break_ func(*fixture)
		says   string
	}{
		"unknown base":   {func(p *fixture) { p.git.noBase = true }, "main is not a commit"},
		"modified tree":  {func(p *fixture) { p.git.status = "?? new.txt\n" }, "new.txt"},
		"hidden edit":    {func(p *fixture) { p.git.index = "h a.txt\x00" }, "a.txt"},
		"no task":        {func(p *fixture) { p.mise.env = nil }, "CHECK_TASKS is empty"},
		"option as task": {func(p *fixture) { p.mise.env = map[string]string{"CHECK_TASKS": "--dry-run test:a"} }, "--dry-run"},
		"no mise":        {func(p *fixture) { p.mise.noMise = errors.New("mise not found in PATH") }, "mise not found"},
		"no git":         {func(p *fixture) { p.git.missing = true }, "git"},
		"bad CHECK_ENV":  {func(p *fixture) { p.mise.env["CHECK_ENV"] = "A=1 B" }, "'B' has no '='"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			p := newPass(t)
			c.break_(p)
			code, out := p.run()
			want(t, code, out, 2, c.says)
			if len(p.mise.calls) != 0 {
				t.Errorf("mise ran: %v", p.mise.calls)
			}
		})
	}
}

func TestRunRulesDoNotFail(t *testing.T) {
	p := newPass(t)
	p.changes = []rules.Change{{Kind: rules.ControlFile, Subject: ".golangci.yml"}}
	summary := filepath.Join(p.repo, "summary.md")
	p.mise.environ["GITHUB_STEP_SUMMARY"] = summary
	code, out := p.run()
	want(t, code, out, 0, "RULE FILE .golangci.yml", "approval required on GitHub")
	text := p.files.files[summary]
	for _, l := range []string{"## La règle a changé", "- RULE FILE .golangci.yml", "## qg run", "- PASS lint"} {
		if !strings.Contains(text, l) {
			t.Errorf("job summary lacks %q:\n%s", l, text)
		}
	}
}

func TestRunARaisedToolAsksNoApproval(t *testing.T) {
	p := newPass(t)
	p.changes = []rules.Change{{Kind: rules.ToolRaised, Subject: "go"}}
	code, out := p.run()
	want(t, code, out, 0, "TOOL RAISED go")
	if strings.Contains(out, "approval required") {
		t.Errorf("approval asked:\n%s", out)
	}
}

func TestDownAlwaysRuns(t *testing.T) {
	cases := map[string]struct {
		break_ func(*fixture)
		code   int
	}{
		"green":       {func(*fixture) {}, 0},
		"red control": {func(p *fixture) { p.deps.Gates = after([]Control{{Name: "x", Run: red}}) }, 1},
		"cannot conclude": {func(p *fixture) {
			p.deps.Rules = func(string, string, string) ([]rules.Change, error) { return nil, errors.New("boom") }
		}, 2},
		"panic": {func(p *fixture) { p.deps.Gates = after([]Control{{Name: "x", Run: func() Verdict { panic("x") }}}) }, 2},
		"down fails": {func(p *fixture) {
			honest := p.mise.play
			p.mise.play = func(dir string, args []string) int {
				if slices.Contains(args, "stack:down") {
					return 1
				}
				return honest(dir, args)
			}
		}, 1},
		"interrupted": {func(p *fixture) {
			ctx, cancel := context.WithCancel(context.Background())
			p.deps.Context = ctx
			p.deps.Gates = after([]Control{{Name: "x", Run: func() Verdict { cancel(); return Verdict{State: Pass} }}})
		}, 2},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			p := newPass(t)
			p.mise.env["CHECK_DOWN"] = "stack:down"
			c.break_(p)
			code, out := p.run()
			want(t, code, out, c.code, "down (stack:down)")
			if !p.mise.ran("stack:down") {
				t.Errorf("CHECK_DOWN did not run:\n%s", out)
			}
		})
	}
}

func TestRunAChangedHeadOrTreeHasNoVerdict(t *testing.T) {
	for name, change := range map[string]func(*fakeGit){
		"head": func(g *fakeGit) { g.head = "h2" },
		"tree": func(g *fakeGit) { g.status = " M a.txt\n" },
	} {
		t.Run(name, func(t *testing.T) {
			p := newPass(t)
			p.deps.Gates = after([]Control{{Name: "writes", Run: func() Verdict { change(p.git); return Verdict{State: Pass} }}})
			code, out := p.run()
			want(t, code, out, 2, "changed during the pass", "NO VERDICT unchanged tree")
		})
	}
}

func TestRunEnvironmentProcessThenCheckEnv(t *testing.T) {
	p := newPass(t)
	p.mise.env = map[string]string{"CHECK_TASKS": "other", "CHECK_ENV": "A=1 B=x=y", "CHECK_DOWN": "d", "PATH": "/nowhere"}
	p.mise.environ["CHECK_TASKS"] = "test:a mutation:a"
	code, out := p.run()
	want(t, code, out, 0)
	env := p.mise.calls[1].env
	if env["A"] != "1" || env["B"] != "x=y" || env["CHECK_DOWN"] != "d" || env["CHECK_TASKS"] != "test:a mutation:a" || env["PATH"] != "" {
		t.Errorf("environment: %v", env)
	}
}

func TestRunRefusesAHiddenFileThatIsThere(t *testing.T) {
	cases := map[string]struct {
		index string
		code  int
	}{
		"tracked, on disk":           {"H a.txt\x00", 0},
		"skip-worktree, on disk":     {"S a.txt\x00", 2},
		"skip-worktree, not on disk": {"S gone.txt\x00", 0},
		"assume-unchanged, gone":     {"h gone.txt\x00", 2},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			p := newPass(t)
			p.git.index = c.index
			p.files.files["/repo/a.txt"] = "x"
			code, out := p.run()
			want(t, code, out, c.code)
		})
	}
}

func TestRunPrintsThePlannedCriteria(t *testing.T) {
	p := newPass(t)
	if _, out := p.run(); strings.Contains(out, "PLANNED") {
		t.Errorf("nothing is planned:\n%s", out)
	}
	p.deps.Criteria = func(string, string) ([]string, int, error) { return []string{"MISSING DEM-001"}, 2, nil }
	code, out := p.run()
	want(t, code, out, 1, "MISSING DEM-001", "PLANNED 2", "FAIL criteria")
}

func TestRunJobSummaryOfTheTestsGate(t *testing.T) {
	p := newPass(t)
	p.mise.environ["GITHUB_STEP_SUMMARY"] = "/summary.md"
	if _, out := p.run(); strings.Contains(out, "warning:") {
		t.Errorf("a warning on a pass that writes all it has:\n%s", out)
	}
	text := p.files.files["/summary.md"]
	for _, title := range []string{"La règle a changé", "Caractérisation", "La porte des tests"} {
		if strings.Contains(text, title) {
			t.Errorf("an empty section %q:\n%s", title, text)
		}
	}
	p.deps.Tests = func(gate.TestsOptions) ([]evidence.Finding, error) {
		return []evidence.Finding{{Kind: evidence.Characterization, Subject: "DEM-001"}, {Kind: evidence.NoTests, Subject: "test:a"}}, nil
	}
	p.files.files["/summary.md"] = ""
	code, out := p.run()
	want(t, code, out, 1, "CHARACTERIZATION DEM-001", "NO TESTS test:a", "FAIL tests gate")
	text = p.files.files["/summary.md"]
	for _, l := range []string{"## Caractérisation\n\n- CHARACTERIZATION DEM-001\n", "## La porte des tests\n\n- NO TESTS test:a\n"} {
		if !strings.Contains(text, l) {
			t.Errorf("job summary lacks %q:\n%s", l, text)
		}
	}
}

func TestRunWithoutAJobSummaryWritesNone(t *testing.T) {
	p := newPass(t)
	p.run()
	if _, ok := p.files.files[""]; ok {
		t.Error("a summary with no file")
	}
}

func TestRunWarnsWhenItCannotWriteTheJobSummaryOrTheLog(t *testing.T) {
	p := newPass(t)
	p.mise.environ["GITHUB_STEP_SUMMARY"] = "/summary.md"
	p.files.readOnly = []string{"/summary.md", "/repo/.tdd/check-report/check.log"}
	code, out := p.run()
	want(t, code, out, 0, "warning: cannot write the job summary", "warning: cannot write the log of the suites")
}

func TestRunSummarizesTheSuitesThatRan(t *testing.T) {
	p := newPass(t)
	var got []check.SummaryOptions
	p.deps.Summarize = func(o check.SummaryOptions) { got = append(got, o) }
	p.run()
	if len(got) != 1 || got[0].ReportsDir != "/repo/.tdd/check-report" || got[0].Title != "quality-gate" || got[0].Log != "/repo/.tdd/check-report/check.log" {
		t.Errorf("summaries %+v", got)
	}
	got = nil
	p.deps.Rules = func(string, string, string) ([]rules.Change, error) { return nil, errors.New("boom") }
	p.run()
	p.deps.Rules = func(string, string, string) ([]rules.Change, error) { return nil, nil }
	p.mise.environ["CHECK_REPORT_DIR"] = "src"
	p.files.files["/repo/src/pom.xml"] = "x"
	p.run()
	if len(got) != 0 {
		t.Errorf("suites that did not run are summarized: %+v", got)
	}
}

func TestRunAPanicOutsideAControlEndsInFail(t *testing.T) {
	p := newPass(t)
	p.deps.Summarize = func(check.SummaryOptions) { panic("kaboom") }
	code, out := p.run()
	want(t, code, out, 2, "kaboom")
}

func TestRunRefusesAMiseConfigurationGitDoesNotTrack(t *testing.T) {
	const tracked = "H mise.toml\x00H mise-tasks/lint\x00H dirs/tasks\x00H shared\x00"
	cases := map[string]struct {
		configs, tasks map[string][]string
		refused        string
	}{
		"tracked and outside": {
			configs: map[string][]string{"/repo": {"/repo/mise.toml", "/home/u/.config/mise/config.toml", "/"}},
			tasks:   map[string][]string{"/repo": {"/repo/mise-tasks/lint", "shared", "https://x/y.sh", "git::https://x/y.sh", "/repo/shared/inside"}},
		},
		"local configuration": {
			configs: map[string][]string{"/repo": {"/repo/mise.toml", "/repo/mise.local.toml"}},
			refused: "mise.local.toml",
		},
		"task file":               {tasks: map[string][]string{"/repo": {"/repo/mise-tasks/sneaky"}}, refused: "mise-tasks/sneaky"},
		"relative task file":      {tasks: map[string][]string{"/repo": {"inc/y.sh"}}, refused: "inc/y.sh"},
		"of the .tdd folder":      {configs: map[string][]string{"/repo/.tdd": {"/repo/.tdd/mise.toml"}}, refused: ".tdd/mise.toml"},
		"task of the .tdd folder": {tasks: map[string][]string{"/repo/.tdd": {"/repo/.tdd/mise-tasks/x"}}, refused: ".tdd/mise-tasks/x"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			p := newPass(t)
			p.git.index = tracked
			p.files.files["/repo/.tdd/x"] = ""
			p.files.files["/repo/shared/inside"] = ""
			p.files.links = map[string]string{"/repo/shared/inside": "/elsewhere/inside"}
			p.mise.configs, p.mise.taskFiles = c.configs, c.tasks
			code, out := p.run()
			if c.refused == "" {
				// "shared" is a tracked symlink: what lies under it is named by it.
				want(t, code, out, 0)
				return
			}
			want(t, code, out, 2, c.refused+" is not tracked by git")
			if len(p.mise.calls) != 0 {
				t.Errorf("mise ran: %v", p.mise.calls)
			}
		})
	}
}

func TestRunRefusesALinkToAnUntrackedFile(t *testing.T) {
	p := newPass(t)
	p.git.index = "H mise.toml\x00"
	p.files.links = map[string]string{"/repo/mise.toml": "/repo/.tdd/real.toml"}
	p.mise.configs = map[string][]string{"/repo": {"/repo/mise.toml"}}
	code, out := p.run()
	want(t, code, out, 2, ".tdd/real.toml is not tracked by git")
}

func TestRunSeesAConfigurationASuiteWrote(t *testing.T) {
	p := newPass(t)
	p.deps.Gates = after([]Control{{Name: "writes", Run: func() Verdict {
		p.mise.configs = map[string][]string{"/repo": {"/repo/mise.local.toml"}}
		return Verdict{State: Pass}
	}}})
	code, out := p.run()
	want(t, code, out, 2, "mise.local.toml is not tracked", "NO VERDICT unchanged tree")
}

func TestRunGivesTheTasksAWriterThatIsNotItsOutput(t *testing.T) {
	p := newPass(t)
	p.mise.env["CHECK_DOWN"] = "stop"
	p.run()
	if len(p.mise.outs) != 3 {
		t.Fatalf("%d runs", len(p.mise.outs))
	}
	for i, out := range p.mise.outs {
		if out == p.deps.Out {
			t.Errorf("run %d writes straight to the output of the gate", i)
		}
	}
}

func TestRunRefusesAGateFileGitDoesNotIgnore(t *testing.T) {
	cases := map[string]struct {
		env        map[string]string
		notIgnored string
		code       int
	}{
		"default folder":      {nil, "/repo/.tdd/check-report/.check-report", 2},
		"named folder":        {map[string]string{"CHECK_REPORT_DIR": "out"}, "/repo/out/.check-report", 2},
		"JUnit of the pass":   {map[string]string{"CHECK_JUNIT": "out/check.xml"}, "/repo/out/check.xml", 2},
		"folder outside":      {map[string]string{"CHECK_REPORT_DIR": "/elsewhere"}, "/elsewhere/.check-report", 0},
		"sibling of the repo": {map[string]string{"CHECK_REPORT_DIR": "/repo-reports"}, "/repo-reports/.check-report", 0},
		"JUnit outside":       {map[string]string{"CHECK_JUNIT": "/ci/check.xml"}, "/ci/check.xml", 0},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			p := newPass(t)
			for k, v := range c.env {
				p.mise.environ[k] = v
			}
			p.git.notIgnored = []string{c.notIgnored}
			code, out := p.run()
			if c.code == 0 {
				want(t, code, out, 0)
				return
			}
			want(t, code, out, 2, "add .tdd/ to .gitignore")
			if len(p.mise.calls) != 0 {
				t.Errorf("mise ran: %v", p.mise.calls)
			}
		})
	}
}

func TestRunRefusesAnUntrackedScriptThatSetsTheEnvironment(t *testing.T) {
	p := newPass(t)
	p.git.index = "H mise.toml\x00"
	p.mise.envSources = map[string]map[string][]string{"/repo": {"/repo/mise.toml": {"CHECK_TASKS"}, "/repo/s.sh": {"S"}}}
	code, out := p.run()
	want(t, code, out, 2, "s.sh is not tracked by git")
}

// envFile is a pass whose tracked configuration loads the untracked .env, which sets names.
func envFile(t *testing.T, names ...string) *fixture {
	t.Helper()
	p := newPass(t)
	p.git.index = "H mise.toml\x00"
	p.files.files["/repo/.env"] = "SECRET=hidden"
	p.mise.configs = map[string][]string{"/repo": {"/repo/mise.toml", "/repo/.env", "/repo/absent.env"}}
	p.mise.declared = []string{"/repo/.env", "/repo/absent.env"}
	p.mise.envSources = map[string]map[string][]string{"/repo": {"/repo/.env": names}}
	return p
}

func TestRunAdmitsAnUntrackedEnvFileATrackedConfigurationLoads(t *testing.T) {
	p := envFile(t, "PATHS", "SECRET", "A_CHECK_X")
	code, out := p.run()
	want(t, code, out, 0)
	if strings.Count(out, "UNTRACKED ENV .env\n") != 1 || strings.Contains(out, "absent.env") || strings.Contains(out, "SECRET") {
		t.Errorf("%s", out)
	}
	if strings.Index(out, "UNTRACKED ENV") > strings.Index(out, "qg run:") {
		t.Errorf("not before the controls:\n%s", out)
	}
}

func TestRunRefusesAnEnvFileThatChangesTheGate(t *testing.T) {
	for _, name := range []string{"CHECK_TASKS", "MISE_TASK_SKIP", "PATH"} {
		t.Run(name, func(t *testing.T) {
			p := envFile(t, name, "SECRET")
			code, out := p.run()
			want(t, code, out, 2, ".env is not tracked by git and sets "+name)
			if len(p.mise.calls) != 0 {
				t.Errorf("mise ran: %v", p.mise.calls)
			}
		})
	}
}

func TestRunMasksTheRedactedValues(t *testing.T) {
	p := envFile(t, "SECRET")
	p.mise.secrets = []string{"", "hid", "hidden-value"}
	p.deps.Gates = after([]Control{{Name: "talks", Run: func() Verdict {
		return Verdict{State: Fail, Lines: []string{"saw hidden-value and hid"}}
	}}})
	var mask *strings.Replacer
	p.deps.Summarize = func(o check.SummaryOptions) { mask = o.Mask }
	code, out := p.run()
	want(t, code, out, 1, "saw [redacted] and [redacted]")
	if got := mask.Replace("x hidden-value y"); got != "x [redacted] y" {
		t.Errorf("%q", got)
	}
}

// The job summary and the log of the suites are files qg writes: a redacted value stays redacted there.
func TestRunMasksTheRedactedValuesInTheFilesItWrites(t *testing.T) {
	p := envFile(t, "SECRET")
	p.mise.secrets = []string{"hidden-value"}
	p.mise.prints = "printed hidden-value\n"
	p.mise.environ["GITHUB_STEP_SUMMARY"] = "/ci/step.md"
	p.deps.Tests = func(gate.TestsOptions) ([]evidence.Finding, error) {
		return []evidence.Finding{
			{Kind: evidence.Characterization, Subject: "c_hidden-value"},
			{Kind: evidence.Skipped, Subject: "Test_hidden-value"},
		}, nil
	}
	p.deps.Rules = func(string, string, string) ([]rules.Change, error) {
		return []rules.Change{{Kind: "changed", Subject: "hidden-value.toml"}}, nil
	}
	p.run()
	for _, file := range []string{"/ci/step.md", "/repo/.tdd/check-report/check.log"} {
		if got := p.files.files[file]; strings.Contains(got, "hidden-value") || !strings.Contains(got, "[redacted]") {
			t.Errorf("%s:\n%s", file, got)
		}
	}
}

// TestRunFreezesTheCommits: base, merge base and head are settled before anything runs, and nothing gets a ref name.
func TestRunFreezesTheCommits(t *testing.T) {
	p := newPass(t)
	var seen []string
	said := func(name string) Control {
		return Control{Name: name, Run: func() Verdict { return Verdict{State: Pass} }}
	}
	p.deps.Rules = func(_, base, head string) ([]rules.Change, error) {
		seen = append(seen, "rules "+base+" "+head)
		return nil, nil
	}
	p.deps.Criteria = func(_, head string) ([]string, int, error) {
		seen = append(seen, "criteria "+head)
		return nil, 0, nil
	}
	p.deps.Tests = func(o gate.TestsOptions) ([]evidence.Finding, error) {
		seen = append(seen, "tests "+o.Base+" "+o.Head)
		return nil, nil
	}
	p.deps.Gates = func(base, head string) ([]Control, []Control) {
		seen = append(seen, "gates "+base+" "+head)
		return []Control{said("static")}, []Control{said("late")}
	}
	code, out := p.run()
	want(t, code, out, 0, "BASE base-sha HEAD h1 COMMITS 3",
		"PASS rules\nPASS static\nPASS lint\nPASS criteria\nPASS test:a\nPASS mutation:a\nPASS mise run\nPASS tests gate\nPASS late\n")
	for _, w := range []string{"rules base-sha h1", "criteria h1", "tests base-sha h1", "gates base-sha h1"} {
		if !slices.Contains(seen, w) {
			t.Errorf("%q not in %q", w, seen)
		}
	}
	// The suites mutate what changed since the common ancestor, as the gates judge it.
	if got := p.mise.calls[1].env["CHECK_BASE"]; got != "merge-sha" {
		t.Errorf("CHECK_BASE=%q", got)
	}

	p = newPass(t)
	p.git.ancestorCode = 1
	code, out = p.run()
	want(t, code, out, 2, "no common ancestor")
}

// A test that cuts or grafts the history changes the range: the pass read another than the one it announced.
func TestRunRefusesAChangedRange(t *testing.T) {
	for name, rewrite := range map[string]func(*fixture){
		"cut":  func(p *fixture) { p.git.listed = "c1\n" },
		"gone": func(p *fixture) { p.git.listFails = true },
	} {
		p := newPass(t)
		p.deps.Gates = after([]Control{{Name: "cut", Run: func() Verdict { rewrite(p); return Verdict{State: Pass} }}})
		code, out := p.run()
		if code != 2 || !strings.Contains(out, "COMMITS 3") || !strings.Contains(out, "NO VERDICT unchanged tree") && !strings.Contains(out, "base..HEAD") {
			t.Errorf("%s: exit %d\n%s", name, code, out)
		}
	}
}
