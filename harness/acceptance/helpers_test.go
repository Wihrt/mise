// Package acceptance holds the acceptance tests of the harness binary. They are
// black-box tests: each one runs the compiled binary on a throwaway git
// repository and reads its standard output and its exit code. A test named
// Test<ID>_... proves the criterion <ID> of the "Critères d'acceptation" section of the spec.
package acceptance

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
	"strconv"
	"strings"
	"testing"
)

// harness is the binary under test: $HARNESS, else built from ../cmd/harness.
var harness string

// qg is the validations binary under test: $QG, else built from ../cmd/qg next to harness.
var qg string

// binDir is the temporary folder of what the tests build or install once, removed at the end.
var binDir string

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	// Inside a git hook, git exports the repository it runs in: the tests work on their own repositories.
	if out, err := exec.CommandContext(context.Background(), "git", "rev-parse", "--local-env-vars").Output(); err == nil {
		for _, name := range strings.Fields(string(out)) {
			_ = os.Unsetenv(name)
		}
	}
	dir, err := os.MkdirTemp("", "harness-bin-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = os.RemoveAll(dir) }()
	binDir = dir
	harness, qg = os.Getenv("HARNESS"), os.Getenv("QG")
	if harness == "" || qg == "" {
		// Both binaries are built into the same folder, so that one PATH entry holds them side by side.
		for _, b := range []struct {
			name   string
			target *string
		}{{"harness", &harness}, {"qg", &qg}} {
			if *b.target != "" {
				continue
			}
			*b.target = filepath.Join(dir, b.name)
			if out, err := exec.CommandContext(context.Background(), "go", "build", "-o", *b.target, "../cmd/"+b.name).CombinedOutput(); err != nil { //nolint:gosec // G204: fixed command, temporary output path
				fmt.Fprintf(os.Stderr, "go build %s: %v\n%s", b.name, err, out)
				return 1
			}
		}
	}
	return m.Run()
}

// files maps a path in the repository to its content.
type files = map[string]string

func merge(all ...files) files {
	res := files{}
	for _, f := range all {
		maps.Copy(res, f)
	}
	return res
}

// repo is a throwaway git repository with, next to it, a directory of mutants.
type repo struct {
	t       *testing.T
	dir     string
	parent  string
	mutants string
	// wiring holds the wiring files of the first commit; nil means a hook citing `mise run test`.
	wiring files
	// reports are the coverage report paths of covRepo, sorted.
	reports []string
}

func newRepo(t *testing.T) *repo {
	t.Helper()
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("MISE_TRUSTED_CONFIG_PATHS", parent)
	t.Setenv("MISE_YES", "1")
	// A suite of the real pass runs these tests: what a pass or a CI exports to its suites must not reach the fixtures.
	for _, name := range []string{"CHECK_REPORT_DIR", "CHECK_JUNIT", "CHECK_QG", "GITHUB_ACTIONS", "GITHUB_STEP_SUMMARY", "GITLAB_CI"} {
		t.Setenv(name, "")
	}
	r := &repo{t: t, dir: filepath.Join(parent, "repo"), parent: parent, mutants: filepath.Join(parent, "mutants")}
	mkdir(t, r.dir)
	r.sh("git", "init", "-q", "-b", "main")
	return r
}

func mkdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	mkdir(t, filepath.Dir(path))
	mode := os.FileMode(0o600)
	if strings.Contains(path, "/mise-tasks/") {
		mode = 0o700 // a task file must be executable
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil { //nolint:gosec // G306: a task file is a script
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path) //nolint:gosec // G304: a file of the test's own temporary directory
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// inheritedEnv is the caller's environment without FABRO_CONFIG: Fabro hands that variable to the commands of its nodes,
// and a test that mounts its own server must not talk to the server of the run it runs in.
func inheritedEnv() []string {
	return slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "FABRO_CONFIG=") })
}

// run runs a command in dir and returns its exit code and its standard output.
func run(t *testing.T, dir string, env []string, name string, args ...string) (int, string) {
	t.Helper()
	code, out, _ := runBoth(t, dir, env, name, args...)
	return code, out
}

// runBoth runs a command in dir and returns its exit code, its standard output
// and its standard error.
func runBoth(t *testing.T, dir string, env []string, name string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), name, args...) //nolint:gosec // G204: the tests choose the command
	var out, errOut bytes.Buffer
	cmd.Dir, cmd.Stdout, cmd.Stderr, cmd.Env = dir, &out, &errOut, append(inheritedEnv(), env...)
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0, out.String(), errOut.String()
	case errors.As(err, &exit):
		return exit.ExitCode(), out.String(), errOut.String()
	default:
		t.Fatalf("%s %v: %v", name, args, err)
		return 0, "", ""
	}
}

// sh runs a command in the repository, which must succeed, and returns its trimmed output.
func (r *repo) sh(name string, args ...string) string {
	r.t.Helper()
	code, out := run(r.t, r.dir, nil, name, args...)
	if code != 0 {
		r.t.Fatalf("%s %v: exit %d\n%s", name, args, code, out)
	}
	return strings.TrimSpace(out)
}

func (r *repo) write(name, content string) {
	r.t.Helper()
	write(r.t, filepath.Join(r.dir, name), content)
}

// commit writes the files and commits everything. The first commit also
// carries the wiring files: by default a commit hook citing `mise run test`.
func (r *repo) commit(f files, msg string) string {
	r.t.Helper()
	if code, _ := run(r.t, r.dir, nil, "git", "rev-parse", "--verify", "-q", "HEAD"); code != 0 {
		wiring := r.wiring
		if wiring == nil {
			wiring = files{".pre-commit-config.yaml": precommit("test")}
		}
		f = merge(wiring, f)
	}
	for name, content := range f {
		r.write(name, content)
	}
	r.sh("git", "add", "-A")
	r.sh("git", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--no-verify", "-m", msg)
	return r.sh("git", "rev-parse", "HEAD")
}

// gate runs `qg gate <args> --repo <repo>`.
func (r *repo) gate(args ...string) (int, string) {
	r.t.Helper()
	return run(r.t, r.dir, nil, qg, append(append([]string{"gate"}, args...), "--repo", r.dir)...)
}

type miseOpts struct {
	checkRC      int
	tools        string
	task         string // default "test"
	checkDepends string
	// testDepends adds the aggregate `[tasks.test] depends = ["test:*"]` (for a task such as test:render).
	testDepends bool
}

func miseToml(o miseOpts) string {
	if o.task == "" {
		o.task = "test"
	}
	s := fmt.Sprintf("[tools]\n%s\n[tasks.%q]\nrun = \"sh run_test.sh\"\n", o.tools, o.task)
	if o.testDepends {
		s += "[tasks.test]\ndepends = [\"test:*\"]\n"
	}
	s += "[tasks.check]\n"
	if o.checkDepends != "" {
		s += fmt.Sprintf("depends = [%q]\n", o.checkDepends)
	}
	return s + fmt.Sprintf("run = \"exit %d\"\n", o.checkRC)
}

// precommit is a .pre-commit-config.yaml whose local hooks cite `mise run <task>` for each task.
func precommit(tasks ...string) string {
	hooks := ""
	for i, task := range tasks {
		hooks += fmt.Sprintf("      - id: h%d\n        name: h%d\n        entry: mise run %s\n        language: system\n        pass_filenames: false\n", i, i, task)
	}
	return "repos:\n  - repo: local\n    hooks:\n" + hooks
}

var ()

func lines(out string) []string {
	if out == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(out, "\n"), "\n")
}

// last is the last line of the output: PASS or FAIL.
func last(out string) string {
	l := lines(out)
	if len(l) == 0 {
		return ""
	}
	return l[len(l)-1]
}

// with fails the test unless the output contains every string.
func with(t *testing.T, out string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(out, w) {
			t.Errorf("output lacks %q:\n%s", w, out)
		}
	}
}

// without fails the test when the output contains one of the strings.
func without(t *testing.T, out string, bans ...string) {
	t.Helper()
	for _, b := range bans {
		if strings.Contains(out, b) {
			t.Errorf("output contains %q:\n%s", b, out)
		}
	}
}

// ends fails the test unless the exit code and the last line are the expected ones.
func ends(t *testing.T, code int, out string, wantCode int, wantLast string) {
	t.Helper()
	if code != wantCode || last(out) != wantLast {
		t.Errorf("exit %d, last line %q; want %d, %q:\n%s", code, last(out), wantCode, wantLast, out)
	}
}

// covRepo is a repository for `qg gate coverage`: it commits f, a mise
// task `test`, `.gitignore` and, per report (key = path in the repo, value =
// content), a tracked .txt fixture that the task copies to that path. A report
// with an empty content is not written by the task. The task then exits rc.
func covRepo(t *testing.T, f, reports files, rc int) *repo {
	t.Helper()
	r := newRepo(t)
	r.reports = slices.Sorted(maps.Keys(reports))
	script := ""
	fixtures := files{}
	for i, path := range r.reports {
		if reports[path] == "" {
			continue
		}
		fixture := fmt.Sprintf("covfixtures/report%d.txt", i)
		fixtures[fixture] = reports[path]
		script += fmt.Sprintf("mkdir -p %q\ncp %s %s\n", filepath.Dir(path), fixture, path)
	}
	r.commit(merge(f, fixtures, files{
		"mise.toml":   miseToml(miseOpts{}),
		".gitignore":  ".tdd\n",
		"run_test.sh": script + fmt.Sprintf("exit %d\n", rc),
	}), "coverage repo")
	return r
}

// coverage runs `qg gate coverage` on the task `test` with one --coverage
// option per report of covRepo, in sorted order, then the extra arguments.
func (r *repo) coverage(extra ...string) (int, string) {
	r.t.Helper()
	args := []string{"coverage", "--task", "test"}
	for _, path := range r.reports {
		args = append(args, "--coverage", path)
	}
	return r.gate(append(args, extra...)...)
}

// gitRepo creates a throwaway git repository holding f, all committed, and returns its directory.
func gitRepo(t *testing.T, f files) string {
	t.Helper()
	r := newRepo(t)
	r.wiring = files{}
	r.commit(f, "fixture")
	return r.dir
}

// tooling runs `qg local tooling --repo <dir>` and returns the exit code and the
// standard output followed by the standard error.
func tooling(t *testing.T, dir string) (int, string) {
	t.Helper()
	code, out, errOut := runBoth(t, dir, nil, qg, "local", "tooling", "--repo", dir)
	return code, out + errOut
}

// hasLine reports whether a line of the output starts with prefix and contains every word.
func hasLine(out, prefix string, words ...string) bool {
	for _, l := range lines(out) {
		if strings.HasPrefix(l, prefix) && containsAll(l, words) {
			return true
		}
	}
	return false
}

func containsAll(s string, words []string) bool {
	for _, w := range words {
		if !strings.Contains(s, w) {
			return false
		}
	}
	return true
}

// miseTask renders a [tasks."name"] table; an empty description renders none.
func miseTask(name, description, body string) string {
	key := name
	if strings.Contains(name, ":") {
		key = strconv.Quote(name)
	}
	s := "[tasks." + key + "]\n"
	if description != "" {
		s += fmt.Sprintf("description = %q\n", description)
	}
	return s + body + "\n"
}

// tooledRepo builds a throwaway git repository that satisfies every row of the
// socle table and every need its profile requires, everything committed:
//   - "go": tools = ["go"], needs unit, architecture, acceptance, mutation.
//     The architecture need is served by a task that only a prek local hook runs;
//     the others are suites of CHECK_TASKS; one task takes an argument.
//   - "chart": tools = ["helm"], needs unit, architecture, sast and mutation.
//   - "none": no code, no package, socle only.
//
// Every task that runs a command is an executable file under mise-tasks/; mise.toml holds
// the tools and the tasks that compose others. It returns the repository directory.
func tooledRepo(t *testing.T, profile string) string {
	t.Helper()
	f := tooledFiles(t, profile)
	r := newRepo(t)
	r.wiring = files{}
	for name, content := range f {
		r.write(name, content)
	}
	regenDocs(t, r.dir)
	r.commit(files{}, "tooled "+profile)
	return r.dir
}

// fileTask is the content of a task file of mise-tasks/: a description, optional usage lines and a trivial command.
func fileTask(description, usage string) string {
	return "#!/usr/bin/env bash\n#MISE description=" + strconv.Quote(description) + "\n" + usage + "true\n"
}

// checkSetup makes check depend on setup, as the socle requires.
const checkSetup = "depends = [\"setup\"]\n"

// goMiseTools are the mise tools the go entry requires; gremlins is written as the repo would, with its backend.
const goMiseTools = "go = \"1.22.0\"\ngotestsum = \"1.12.0\"\ngolangci-lint = \"2.0.0\"\n\"github:go-gremlins/gremlins\" = \"0.5.0\"\n"

// helmMiseTools are the mise tools the helm entry requires.
const helmMiseTools = "helm = \"3.16.0\"\nkubeconform = \"0.6.7\"\ntrivy = \"0.58.0\"\n" +
	"helm-mutation-test = \"0.1.0\"\nhelm-schema = \"0.10.0\"\nhelm-docs = \"1.14.2\"\n" +
	"\"github:Wihrt/mise\" = \"0.1.0\"\n"

// helmSetup is the setup task of a chart repository: it installs the helm-unittest plugin, idempotently.
const helmSetup = "#!/usr/bin/env bash\n#MISE description=\"Install the environment\"\nset -euo pipefail\n" +
	"helm plugin list | grep -q helm-unittest || helm plugin install https://github.com/helm-unittest/helm-unittest\n"

// ciWorkflow is a GitHub workflow with one step that runs the gate of a feature.
const ciWorkflow = "name: ci\non: [push]\njobs:\n  check:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: actions/checkout@v4\n      - run: mise run check full\n"

// shellTask is the task file that runs shellcheck and shfmt on the task files.
const shellTask = "#!/usr/bin/env bash\n#MISE description=\"Lint the task files\"\nshellcheck mise-tasks/*/* mise-tasks/*\nshfmt -d mise-tasks\n"

// tooledFiles is the content of tooledRepo for a profile, without MISE.md (regenDocs writes it).
func tooledFiles(t *testing.T, profile string) files {
	t.Helper()
	var stack, hook, tools string
	f := files{}
	var tasks string
	setup := fileTask("Install the environment", "")
	// A suite declares the sources that make the levels of `check` run it.
	suite := func(description, usage string) string {
		return fileTask(description, "#MISE sources=[\"**/*\"]\n"+usage)
	}
	var checkTasks string
	f["mise-tasks/check"] = fileTask("The levels of check", "#MISE depends=[\"setup\"]\n#USAGE arg \"[level]\" env=\"CHECK_LEVEL\"\n#USAGE flag \"--plan\" env=\"CHECK_PLAN\"\n")
	lint := fileTask("Run the prek hooks", "")
	switch profile {
	case "go":
		f["go.mod"] = "module example.com/x\n\ngo 1.22\n"
		f["mise-tasks/setup"] = setup
		f["mise-tasks/lint/_default"] = lint
		f["mise-tasks/lint/go"] = fileTask("Layer rules of the Go code", "")
		f["mise-tasks/test/unit"] = suite("Unit tests", "")
		f["mise-tasks/test/acceptance"] = suite("Acceptance tests", "#USAGE arg \"[environment]\" env=\"TEST_ENV\"\n#USAGE flag \"--region <region>\" env=\"TEST_REGION\"\n")
		f["mise-tasks/mutation"] = suite("Mutation tests", "")
		tasks = miseTask("test", "Run the tests", `run = [{ task = "test:unit" }]`)
		checkTasks = "test:unit test:acceptance mutation"
		stack = "[project]\ntools = [\"go\"]\nlayout = \"single\"\n\n" +
			"[tests.go.unit]\ntask = \"test:unit\"\n\n[tests.go.architecture]\ntask = \"lint:go\"\n\n" +
			"[tests.go.acceptance]\ntask = \"test:acceptance\"\n\n[tests.go.mutation]\ntask = \"mutation\"\n"
		hook = "lint:go"
		tools = goMiseTools
	case "chart":
		f["chart/Chart.yaml"] = "apiVersion: v2\nname: x\nversion: 0.1.0\n"
		f["mise-tasks/setup"] = setup
		f["mise-tasks/lint/_default"] = lint
		f["mise-tasks/test/unit"] = suite("Chart unit tests", "")
		f["mise-tasks/mutation"] = suite("Chart mutation tests", "")
		f["mise-tasks/test/architecture"] = suite("Chart architecture checks", "")
		f["mise-tasks/test/sast"] = suite("Chart static security analysis", "")
		tasks = miseTask("test", "Run the tests", `run = [{ task = "test:unit" }, { task = "test:architecture" }, { task = "test:sast" }]`)
		checkTasks = "test:unit test:architecture test:sast mutation"
		stack = "[project]\ntools = [\"helm\"]\nlayout = \"single\"\n\n" +
			"[tests.helm.unit]\ntask = \"test:unit\"\n\n[tests.helm.architecture]\ntask = \"test:architecture\"\n\n" +
			"[tests.helm.sast]\ntask = \"test:sast\"\n\n[tests.helm.mutation]\ntask = \"mutation\"\n"
		hook = "lint"
		tools = helmMiseTools
		f["mise-tasks/setup"] = helmSetup
	case "none":
		f["mise-tasks/setup"] = setup
		f["mise-tasks/lint/_default"] = lint
		f["mise-tasks/test"] = suite("Run the tests", "")
		checkTasks = "test"
		stack = "[project]\ntools = []\nlayout = \"single\"\n"
		hook = "lint"
	default:
		t.Fatalf("unknown profile %q", profile)
	}
	f["mise-tasks/lint/shell"] = shellTask
	f[".github/workflows/ci.yml"] = ciWorkflow
	mise := "[tools]\njq = \"1.8.2\"\nprek = \"0.5.10\"\nshellcheck = \"0.11.0\"\nshfmt = \"3.14.1\"\n" + tools + "\n[env]\nCHECK_TASKS = " + strconv.Quote(checkTasks) + "\n\n" + tasks
	hooks := "repos:\n" +
		"  - repo: builtin\n    hooks:\n      - id: trailing-whitespace\n" +
		"  - repo: https://github.com/renovatebot/pre-commit-hooks\n    rev: 45.5.0\n    hooks:\n      - id: renovate-config-validator\n" +
		"  - repo: local\n    hooks:\n      - id: mise-" + strings.ReplaceAll(hook, ":", "-") + "\n        name: mise " + hook +
		"\n        entry: mise run " + hook + "\n        language: system\n        pass_filenames: false\n" +
		"      - id: mise-lint-shell\n        name: mise lint:shell\n        entry: mise run lint:shell\n        language: system\n        files: ^mise-tasks/\n        pass_filenames: false\n"
	// .adr-dir sits at the root, as adr-tools writes it; a copy under docs/adr
	// answers the other reading of "docs/adr/ avec .adr-dir".
	return merge(f, files{
		"mise.toml":                         mise,
		"stack.toml":                        stack,
		".pre-commit-config.yaml":           hooks,
		"renovate.json":                     "{\n  \"extends\": [\"config:recommended\"]\n}\n",
		".adr-dir":                          "docs/adr\n",
		"docs/adr/.adr-dir":                 "docs/adr\n",
		"docs/adr/0001-record-decisions.md": "# 1. Record architecture decisions\n",
		"docs/README.md":                    "# The application\n",
	})
}

// monorepoTooled builds a throwaway git repository holding a monorepo of the services in the shape of the templates:
// a root made of templates/monorepo.toml (its own `test`, `mutation` and `check`, no CHECK_TASKS) that declares them
// in config_roots, and each service a tooled "go" repository of its own, in its folder, whose `check` composes
// lint, test and mutation as it did before the levels. A service listed in without loses the stack.toml entry of
// that need (for instance "mutation"). It returns the repository directory.
func monorepoTooled(t *testing.T, services []string, without map[string]string) string {
	t.Helper()
	f := tooledFiles(t, "none")
	roots := make([]string, len(services))
	for i, s := range services {
		roots[i] = strconv.Quote(s)
	}
	root := strings.Replace(monoTemplate(t, "monorepo.toml"), `["<service>"]`, "["+strings.Join(roots, ", ")+"]", 1)
	f["mise.toml"] = strings.Replace(root, "[tools]\njq = \"1.8.2\"\nprek = \"0.6.1\"\n", "[tools]\njq = \"1.8.2\"\nprek = \"0.6.1\"\nshellcheck = \"0.11.0\"\nshfmt = \"3.14.1\"\n", 1)
	delete(f, "mise-tasks/check") // the root `check` and `test` are the tasks of monorepo.toml
	delete(f, "mise-tasks/test")
	f["stack.toml"] = strings.Replace(f["stack.toml"], `layout = "single"`, `layout = "monorepo"`, 1)
	for _, s := range services {
		for name, content := range tooledFiles(t, "go") {
			switch {
			case name == "mise-tasks/check":
				continue
			case name == "mise.toml":
				content = serviceMise(content)
			case name == "stack.toml" && without[s] != "":
				content = strings.Replace(content, "[tests.go."+without[s]+"]\ntask = \""+without[s]+"\"\n", "", 1)
			}
			f[s+"/"+name] = content
		}
	}
	r := newRepo(t)
	r.wiring = files{}
	for name, content := range f {
		r.write(name, content)
	}
	for _, s := range services {
		regenDocs(t, filepath.Join(r.dir, s))
	}
	regenDocs(t, r.dir)
	r.commit(files{}, "tooled monorepo")
	return r.dir
}

// serviceMise gives the mise.toml of a tooled repository the shape a monorepo service has: no CHECK_TASKS, and a
// `check` that composes lint, test and mutation.
func serviceMise(mise string) string {
	mise = regexp.MustCompile(`(?m)^\[env\]\nCHECK_TASKS = .*\n\n`).ReplaceAllString(mise, "")
	return mise + miseTask("check", "The gate of a feature", checkSetup+"run = [\n  { tasks = [\"lint\", \"test\"] },\n  { tasks = [\"mutation\", \"test:acceptance\"] },\n]")
}

// regenDocs writes MISE.md, the task documentation mise generates for the repository.
func regenDocs(t *testing.T, dir string) {
	t.Helper()
	code, out, errOut := runBoth(t, dir, []string{"MISE_TRUSTED_CONFIG_PATHS=" + dir, "MISE_YES=1"}, "mise", "generate", "task-docs")
	if code != 0 {
		t.Fatalf("mise generate task-docs: exit %d\n%s%s", code, out, errOut)
	}
	write(t, filepath.Join(dir, "MISE.md"), out)
}

// mutate applies fn to the repository and commits the change, so that every file stays tracked.
// A change that modifies nothing fails the test.
func mutate(t *testing.T, dir string, fn func(dir string)) {
	t.Helper()
	fn(dir)
	run1(t, dir, "git", "add", "-A")
	run1(t, dir, "git", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--no-verify", "-m", "variant")
}

// edit replaces the first occurrence of old by repl in a file; an absent old fails the test.
func edit(t *testing.T, dir, name, old, repl string) {
	t.Helper()
	path := filepath.Join(dir, name)
	s := read(t, path)
	if !strings.Contains(s, old) {
		t.Fatalf("%s lacks %q", name, old)
	}
	write(t, path, strings.Replace(s, old, repl, 1))
}

// hollowRoot gives a folder whose task files were removed the tasks the socle asks for as hollow tasks of its
// mise.toml (a description and no command): check keeps its argument and flag, test its sources.
func hollowRoot(t *testing.T, dir string) {
	t.Helper()
	tasks := miseTask("setup", "Hollow setup", "") + miseTask("lint", "Hollow lint", "") +
		miseTask("test", "Hollow test", `sources = ["**/*"]`) +
		miseTask("check", "Hollow check", checkSetup+"usage = '''\narg \"[level]\" env=\"CHECK_LEVEL\"\nflag \"--plan\" env=\"CHECK_PLAN\"\n'''")
	write(t, filepath.Join(dir, "mise.toml"), read(t, filepath.Join(dir, "mise.toml"))+"\n"+tasks)
	regenDocs(t, dir)
}

// editMise edits mise.toml and regenerates MISE.md, so that the documentation stays up to date.
func editMise(t *testing.T, dir, old, repl string) {
	t.Helper()
	edit(t, dir, "mise.toml", old, repl)
	regenDocs(t, dir)
}

// missingLine reports whether a MISSING line contains every word, ignoring case.
func missingLine(out string, words ...string) bool {
	for _, l := range lines(out) {
		if !strings.HasPrefix(l, "MISSING") {
			continue
		}
		low := strings.ToLower(l)
		ok := true
		for _, w := range words {
			ok = ok && strings.Contains(low, strings.ToLower(w))
		}
		if ok {
			return true
		}
	}
	return false
}

// hookRun runs `harness hook <name>` in dir with the JSON on its standard input and returns the exit code,
// the standard output and the standard error.
func hookRun(t *testing.T, dir, name, input string) (int, string, string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), harness, "hook", name) //nolint:gosec // G204: the tests choose the command
	var out, errOut bytes.Buffer
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr = dir, strings.NewReader(input), &out, &errOut
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0, out.String(), errOut.String()
	case errors.As(err, &exit):
		return exit.ExitCode(), out.String(), errOut.String()
	default:
		t.Fatalf("harness hook %s: %v", name, err)
		return 0, "", ""
	}
}

// bashInput is the PreToolUse JSON Claude Code sends a hook for a Bash call.
func bashInput(t *testing.T, cwd, command string) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"hook_event_name": "PreToolUse",
		"tool_name":       "Bash",
		"cwd":             cwd,
		"tool_input":      map[string]string{"command": command},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// decision reads the answer of a PreToolUse hook as the hook tests do: "deny" when the standard output is a JSON
// object whose hookSpecificOutput.permissionDecision is "deny", "allow" when the hook exited 0 otherwise,
// "error" when it exited with a non-zero code.
func decision(code int, out string) string {
	if code != 0 {
		return "error"
	}
	var res struct {
		Output struct {
			Decision string `json:"permissionDecision"`
		} `json:"hookSpecificOutput"`
	}
	if json.Unmarshal([]byte(out), &res) == nil && res.Output.Decision == "deny" {
		return "deny"
	}
	return "allow"
}

// editTask replaces the first occurrence of old by repl in a task file of mise-tasks/ and regenerates MISE.md.
func editTask(t *testing.T, dir, task, old, repl string) {
	t.Helper()
	edit(t, dir, filepath.Join("mise-tasks", task), old, repl)
	regenDocs(t, dir)
}

// requirementLine reports whether a line of the output starts with prefix and contains every word, ignoring case in the words.
func requirementLine(out, prefix string, words ...string) bool {
	for _, l := range lines(out) {
		if !strings.HasPrefix(l, prefix) {
			continue
		}
		low, ok := strings.ToLower(l), true
		for _, w := range words {
			ok = ok && strings.Contains(low, strings.ToLower(w))
		}
		if ok {
			return true
		}
	}
	return false
}
