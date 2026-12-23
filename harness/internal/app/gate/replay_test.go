package gate

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain/evidence"
)

// replayGit logs every call; the worktree add fails when addCode is not zero.
type replayGit struct {
	calls   []string
	addCode int
}

func (g *replayGit) Run(dir string, args ...string) (int, string) {
	g.calls = append(g.calls, dir+" "+strings.Join(args, " "))
	if args[0] == "worktree" && args[1] == "add" {
		return g.addCode, "no such commit"
	}
	if args[0] == "ls-files" {
		return 0, "docs/x.md\n"
	}
	return 0, ""
}

// replayTasks logs the runs and writes the JUnit file of the task in CHECK_REPORT_DIR, as the suite would.
type replayTasks struct {
	files fakeFiles
	runs  []string
	junit string
	err   error
}

func (t *replayTasks) Run(string, string, int) (TaskResult, error) { return TaskResult{}, nil }

func (t *replayTasks) RunWith(dir, task string, env []string, _ int) (TaskResult, error) {
	t.runs = append(t.runs, dir+" "+task+" "+strings.Join(env, ","))
	if t.err == nil && t.junit != "" {
		t.files[strings.TrimPrefix(env[0], "CHECK_REPORT_DIR=")+"/test-a.xml"] = t.junit
	}
	return TaskResult{}, t.err
}

const aaaaaaa = "aaaaaaaaaaaa"

var acceptanceA = evidence.Commit{SHA: aaaaaaa, Subject: "test(x): acceptance", Criteria: []string{"ABC-001"}}

func TestReplayRunsTheSuitesAtTheAcceptanceCommitAndReadsTheirReports(t *testing.T) {
	files := fakeFiles{}
	git := &replayGit{}
	tasks := &replayTasks{files: files, junit: `<testsuite><testcase name="TestABC001_x"/><testcase name="TestABC002_y"><failure/></testcase></testsuite>`}
	r := &run{g: New(git, files, tasks, &bytes.Buffer{})}
	other := evidence.Commit{SHA: "bbbbbbbbbbbb", Subject: "test(x): acceptance"}
	got, err := r.replay(TestsOptions{Repo: "/r", CheckTasks: []string{"lint", "test:a"}}, []evidence.Commit{acceptanceA, other, {SHA: "cccccccccccc", Subject: "feat(x): y", Criteria: []string{"ABC-001"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || len(got[aaaaaaa]) != 1 || got[aaaaaaa][0] != "TestABC001_x" {
		t.Errorf("passed tests %v", got)
	}
	wantRuns := "/r/.tdd/red test:a CHECK_REPORT_DIR=/r/.tdd/red/.reports,CHECK_JUNIT=,GITHUB_STEP_SUMMARY="
	if len(tasks.runs) != 1 || tasks.runs[0] != wantRuns {
		t.Errorf("runs %v, want [%s]", tasks.runs, wantRuns)
	}
	want := []string{
		"/r worktree remove --force /r/.tdd/red",
		"/r worktree add --detach /r/.tdd/red " + aaaaaaa,
		"/r worktree remove --force /r/.tdd/red",
	}
	if strings.Join(git.calls, "\n") != strings.Join(want, "\n") {
		t.Errorf("git calls\n%s\nwant\n%s", strings.Join(git.calls, "\n"), strings.Join(want, "\n"))
	}
}

func TestReplayKeepsTheTestsThatPassedInTheReportsOfNoSuite(t *testing.T) {
	files := fakeFiles{}
	tasks := &replayTasks{files: files}
	files["/r/.tdd/red/.reports/other.xml"] = `<testsuite><testcase name="TestABC001_z"/></testsuite>`
	r := &run{g: New(&replayGit{}, files, tasks, &bytes.Buffer{})}
	got, err := r.replay(TestsOptions{Repo: "/r", CheckTasks: []string{"test:a"}}, []evidence.Commit{acceptanceA})
	if err != nil || len(got[aaaaaaa]) != 1 {
		t.Errorf("got %v, %v", got, err)
	}
}

func fullRed(base string) (TestsOptions, fakeFiles) {
	o := fullOptions()
	o.Base, o.Repo = base, "/r"
	return o, fakeFiles{"r.json": passedReport, "d/test-a.xml": junitOne}
}

// neverGit refuses the commands that read a history or check out a commit.
type neverGit struct{ t *testing.T }

func (g neverGit) Run(_ string, args ...string) (int, string) {
	if args[0] == "log" || args[0] == "worktree" {
		g.t.Errorf("git %v", args)
	}
	return 0, ""
}

func TestReplaySkippedWithoutBase(t *testing.T) {
	o, files := fullRed("")
	var out bytes.Buffer
	if code := New(committing{neverGit{t}, files}, files, neverTask{t}, &out).Tests(o); code != 0 || out.String() != "PASS\n" {
		t.Errorf("exit %d, output %q", code, out.String())
	}
}

func TestReplayNothingAtLevelNormal(t *testing.T) {
	o, files := fullRed("main")
	o.Level = "normal"
	g := &logGit{}
	var out bytes.Buffer
	New(committing{g, files}, files, neverTask{t}, &out).Tests(o)
	for _, args := range g.args {
		if args[0] == "worktree" {
			t.Errorf("git %v at level normal", args)
		}
	}
}

// acceptanceGit answers git log with one acceptance commit of ABC-001 and, when characterized, its Caracterisation line.
type acceptanceGit struct {
	*replayGit
	message string
}

func (g acceptanceGit) Run(dir string, args ...string) (int, string) {
	if args[0] == "log" {
		return 0, "\x1eaaaaaaaaaaaa\x1f" + g.message + "\x1f\n\nfile\n"
	}
	return g.replayGit.Run(dir, args...)
}

func redOutput(message, junit string, summary string) (int, string, fakeFiles) {
	o, files := fullRed("main")
	files["d/test-a.xml"] = `<testsuite><testcase name="TestABC001_x"/></testsuite>`
	files["/r/docs/x.md"] = specMD
	o.Summary = summary
	tasks := &replayTasks{files: files, junit: junit}
	var out bytes.Buffer
	code := New(committing{acceptanceGit{&replayGit{}, message}, files}, files, tasks, &out).Tests(o)
	return code, out.String(), files
}

const acceptancePlain = "test(x): acceptance\n\nCriteres: ABC-001"

func TestReplayWorktreeError(t *testing.T) {
	o, files := fullRed("main")
	files["/r/docs/x.md"] = specMD
	var out bytes.Buffer
	g := acceptanceGit{&replayGit{addCode: 128}, acceptancePlain}
	code := New(committing{g, files}, files, &replayTasks{files: files}, &out).Tests(o)
	if want := "ERROR: cannot check out " + aaaaaaa + " under .tdd: no such commit\nFAIL\n"; code != 2 || out.String() != want {
		t.Errorf("exit %d, output %q", code, out.String())
	}
}

func TestReplayErrorOfTheTask(t *testing.T) {
	o, files := fullRed("main")
	var out bytes.Buffer
	tasks := &replayTasks{files: files, err: errors.New("no mise")}
	code := New(committing{acceptanceGit{&replayGit{}, acceptancePlain}, files}, files, tasks, &out).Tests(o)
	if want := "ERROR: cannot run test:a at " + aaaaaaa + ": no mise\nFAIL\n"; code != 2 || out.String() != want {
		t.Errorf("exit %d, output %q", code, out.String())
	}
}

func TestTestsProvesTheRedAtTheAcceptanceCommit(t *testing.T) {
	code, out, _ := redOutput(acceptancePlain, "", "")
	if code != 0 || !strings.Contains(out, "RED ABC-001 aaaaaaa\n") {
		t.Errorf("exit %d, output %q", code, out)
	}
	code, out, _ = redOutput(acceptancePlain, `<testsuite><testcase name="TestABC001_x"/></testsuite>`, "")
	if code != 1 || !strings.Contains(out, "NOT RED ABC-001 aaaaaaa\n") {
		t.Errorf("exit %d, output %q", code, out)
	}
}

func TestTestsShowsACharacterizationInTheJobSummary(t *testing.T) {
	message := acceptancePlain + "\nCaracterisation: ABC-001"
	code, out, files := redOutput(message, `<testsuite><testcase name="TestABC001_x"/></testsuite>`, "sum.md")
	if code != 0 || !strings.Contains(out, "CHARACTERIZATION ABC-001 aaaaaaa\n") {
		t.Errorf("exit %d, output %q", code, out)
	}
	if want := "\n## Caractérisation\n\n- CHARACTERIZATION ABC-001 aaaaaaa\n"; files["sum.md"] != want {
		t.Errorf("summary %q, want %q", files["sum.md"], want)
	}
}
