package check

import (
	"bytes"
	"cmp"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Wihrt/mise/harness/internal/domain/proof"
)

const sha = "0123456789abcdef0123456789abcdef01234567"

// fakeGit answers the status per call: first the one before the run, then the next ones.
type fakeGit struct {
	head     string
	statuses []string
	calls    int
	// top is the answer to --show-toplevel; empty means the directory asked.
	top string
	// notGit makes every command fail, as in a directory outside git.
	notGit bool
	// statusFails makes git status exit non-zero, as with an unreadable index.
	statusFails bool
	// okStatuses is the number of status calls answered before statusFails applies.
	okStatuses int
}

func (g *fakeGit) Run(dir string, args ...string) (int, string) {
	if g.notGit {
		return 128, ""
	}
	if args[1] == "--show-toplevel" {
		return 0, cmp.Or(g.top, dir) + "\n"
	}
	if args[0] == "rev-parse" {
		return 0, g.head + "\n"
	}
	if g.statusFails && g.calls >= g.okStatuses {
		return 128, ""
	}
	out := g.statuses[min(g.calls, len(g.statuses)-1)]
	g.calls++
	return 0, out
}

type fakeTasks struct {
	code   int
	output string
	calls  []string
}

func (t *fakeTasks) Stream(dir, task string, args []string, out io.Writer) int {
	t.calls = append(t.calls, dir+" "+task+" "+strings.Join(args, ","))
	_, _ = io.WriteString(out, t.output)
	return t.code
}

type fakeFiles struct {
	files   map[string]string
	putErr  error
	readErr error
	// devices are the paths that are character devices.
	devices map[string]bool
}

func (f *fakeFiles) Read(path string) (string, error) { return f.files[path], f.readErr }
func (f *fakeFiles) IsFile(path string) bool          { _, ok := f.files[path]; return ok }
func (f *fakeFiles) IsCharDevice(path string) bool    { return f.devices[path] }
func (f *fakeFiles) Put(path, content string) error {
	if f.putErr != nil {
		return f.putErr
	}
	f.files[path] = content
	return nil
}

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func clock() func() time.Time {
	t := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	return func() time.Time { t = t.Add(time.Minute); return t }
}

func TestRunDirtyTreeRunsNothingAndWritesNoProof(t *testing.T) {
	g, tasks, files, out := &fakeGit{head: sha, statuses: []string{" M a\n?? b\n"}}, &fakeTasks{}, &fakeFiles{files: map[string]string{}}, &bytes.Buffer{}
	code := NewRunner(g, tasks, files, files, out, env(nil), clock()).Run(Options{Repo: "r"})
	if code != 1 || out.String() != "DIRTY 2 files\nFAIL\n" || len(tasks.calls) != 0 || len(files.files) != 0 {
		t.Errorf("exit %d, out %q, calls %v, files %v", code, out, tasks.calls, files.files)
	}
}

func TestRunCleanTreeWritesTheProof(t *testing.T) {
	g := &fakeGit{head: sha, statuses: []string{"", ""}}
	tasks := &fakeTasks{code: 3, output: "step\nlast line\n\n"}
	files, out := &fakeFiles{files: map[string]string{}}, &bytes.Buffer{}
	code := NewRunner(g, tasks, files, files, out, env(map[string]string{"CHECK_BASE": "main"}), clock()).Run(Options{Repo: "r", Args: []string{"-x", "y"}})
	if code != 3 {
		t.Errorf("exit %d, want the exit code of check", code)
	}
	if len(tasks.calls) != 1 || tasks.calls[0] != "r check -x,y" {
		t.Errorf("calls %v", tasks.calls)
	}
	if got := out.String(); got != "step\nlast line\n\nPROOF 0123456 exit=3\n" {
		t.Errorf("output %q: the task output is copied, then the PROOF line", got)
	}
	if files.files["r/.tdd/check.log"] != "step\nlast line\n\n" {
		t.Errorf("log %q", files.files["r/.tdd/check.log"])
	}
	p, err := proof.Parse(files.files["r/.tdd/check-proof.json"])
	if err != nil {
		t.Fatal(err)
	}
	want := proof.Proof{
		SHA: sha, CleanBefore: true, CleanAfter: true, ExitCode: 3, LastLine: "last line", MutationBase: "main",
		StartedAt: time.Date(2026, 1, 1, 0, 1, 0, 0, time.UTC), FinishedAt: time.Date(2026, 1, 1, 0, 2, 0, 0, time.UTC),
	}
	if p != want {
		t.Errorf("proof %+v, want %+v", p, want)
	}
}

func TestRunRecordsATreeLeftDirty(t *testing.T) {
	g, files := &fakeGit{head: sha, statuses: []string{"", " M a\n"}}, &fakeFiles{files: map[string]string{}}
	NewRunner(g, &fakeTasks{}, files, files, io.Discard, env(nil), clock()).Run(Options{Repo: "r"})
	p, _ := proof.Parse(files.files["r/.tdd/check-proof.json"])
	if !p.CleanBefore || p.CleanAfter || p.MutationBase != "" {
		t.Errorf("proof %+v", p)
	}
}

func TestRunReportsAProofThatCannotBeWritten(t *testing.T) {
	for _, tt := range []struct{ name, failOn string }{{"log", "check.log"}, {"proof", "check-proof.json"}} {
		files, out := &fakeFiles{files: map[string]string{}, putErr: errors.New("disk full")}, &bytes.Buffer{}
		if tt.failOn == "check-proof.json" {
			files = &fakeFiles{files: map[string]string{}}
		}
		g := &fakeGit{head: sha, statuses: []string{""}}
		r := NewRunner(g, &fakeTasks{}, &failingOn{files, tt.failOn}, &failingOn{files, tt.failOn}, out, env(nil), clock())
		if code := r.Run(Options{Repo: "r"}); code != 2 || out.String() != "ERROR: disk full\nFAIL\n" {
			t.Errorf("%s: exit %d, out %q", tt.name, code, out)
		}
	}
}

// failingOn refuses to write the files whose path ends with suffix.
type failingOn struct {
	*fakeFiles
	suffix string
}

func (f *failingOn) Put(path, content string) error {
	if strings.HasSuffix(path, f.suffix) {
		return errors.New("disk full")
	}
	return f.fakeFiles.Put(path, content)
}

func stored(p proof.Proof) *fakeFiles {
	return &fakeFiles{files: map[string]string{"r/.tdd/check-proof.json": proof.Encode(p)}}
}

func verify(g Git, f *fakeFiles, base string) (int, string) {
	out := &bytes.Buffer{}
	code := NewVerifier(g, f, f, out).Verify("r", base)
	return code, out.String()
}

func TestVerifyPassesAValidProofAndShowsItsLastLine(t *testing.T) {
	p := proof.Proof{SHA: sha, CleanBefore: true, CleanAfter: true, LastLine: "all green", MutationBase: "main"}
	code, out := verify(&fakeGit{head: sha, statuses: []string{""}}, stored(p), "main")
	if code != 0 || out != "check: all green\nPASS\n" {
		t.Errorf("exit %d, out %q", code, out)
	}
}

func TestVerifyListsEveryReason(t *testing.T) {
	p := proof.Proof{SHA: strings.Repeat("f", 40), CleanBefore: true, CleanAfter: true, ExitCode: 1, LastLine: "boom"}
	code, out := verify(&fakeGit{head: sha, statuses: []string{" M a\n"}}, stored(p), "dev")
	want := "check: boom\nSTALE proof for fffffff, HEAD is 0123456\nDIRTY\nCHECK FAILED exit=1\nBASE , want dev\nFAIL\n"
	if code != 1 || out != want {
		t.Errorf("exit %d, out %q, want %q", code, out, want)
	}
}

func TestVerifyMissingProof(t *testing.T) {
	code, out := verify(&fakeGit{head: sha, statuses: []string{""}}, &fakeFiles{files: map[string]string{}}, "")
	if code != 1 || out != "MISSING .tdd/check-proof.json\nFAIL\n" {
		t.Errorf("exit %d, out %q", code, out)
	}
}

func TestVerifyUnreadableProof(t *testing.T) {
	bad := &fakeFiles{files: map[string]string{"r/.tdd/check-proof.json": "{nope"}}
	if code, out := verify(&fakeGit{head: sha, statuses: []string{""}}, bad, ""); code != 2 || !strings.HasPrefix(out, "ERROR: .tdd/check-proof.json: ") || !strings.HasSuffix(out, "\nFAIL\n") {
		t.Errorf("invalid JSON: exit %d, out %q", code, out)
	}
	unreadable := &fakeFiles{files: map[string]string{"r/.tdd/check-proof.json": "{}"}, readErr: errors.New("denied")}
	if code, out := verify(&fakeGit{head: sha, statuses: []string{""}}, unreadable, ""); code != 2 || out != "ERROR: .tdd/check-proof.json: denied\nFAIL\n" {
		t.Errorf("unreadable: exit %d, out %q", code, out)
	}
}

func TestRunOutsideGitIsAnErrorAndRunsNothing(t *testing.T) {
	tasks, out := &fakeTasks{}, &bytes.Buffer{}
	r := NewRunner(&fakeGit{notGit: true}, tasks, &fakeFiles{files: map[string]string{}}, &fakeFiles{files: map[string]string{}}, out, env(nil), clock())
	if code := r.Run(Options{Repo: "r"}); code != 2 || out.String() != "ERROR: r is not a git repository with a commit\nFAIL\n" || len(tasks.calls) != 0 {
		t.Errorf("exit %d, out %q, calls %v", code, out, tasks.calls)
	}
}

func TestVerifyOutsideGitIsAnError(t *testing.T) {
	code, out := verify(&fakeGit{notGit: true}, &fakeFiles{files: map[string]string{}}, "")
	if code != 2 || out != "ERROR: r is not in a git repository\nFAIL\n" {
		t.Errorf("exit %d, out %q", code, out)
	}
}

func TestVerifyReadsTheProofAtTheToplevel(t *testing.T) {
	p := proof.Proof{SHA: sha, CleanBefore: true, CleanAfter: true, LastLine: "all green"}
	files := &fakeFiles{files: map[string]string{"root/.tdd/check-proof.json": proof.Encode(p)}}
	code, out := verify(&fakeGit{head: sha, statuses: []string{""}, top: "root"}, files, "")
	if code != 0 || out != "check: all green\nPASS\n" {
		t.Errorf("exit %d, out %q", code, out)
	}
}

func TestRunTreeWithOnlyDecoysIsClean(t *testing.T) {
	g := &fakeGit{head: sha, statuses: []string{"?? .mcp.json\n"}}
	files := &fakeFiles{files: map[string]string{}, devices: map[string]bool{"r/.mcp.json": true}}
	out := &bytes.Buffer{}
	if code := NewRunner(g, &fakeTasks{}, files, files, out, env(nil), clock()).Run(Options{Repo: "r"}); code != 0 {
		t.Fatalf("exit %d, out %q", code, out)
	}
}

func TestRunFailingStatusIsAnErrorAndRunsNothing(t *testing.T) {
	tasks, out := &fakeTasks{}, &bytes.Buffer{}
	files := &fakeFiles{files: map[string]string{}}
	r := NewRunner(&fakeGit{head: sha, statusFails: true}, tasks, files, files, out, env(nil), clock())
	if code := r.Run(Options{Repo: "r"}); code != 2 || out.String() != "ERROR: git status failed in r\nFAIL\n" || len(tasks.calls) != 0 {
		t.Errorf("exit %d, out %q, calls %v", code, out, tasks.calls)
	}
}

func TestVerifyFailingStatusIsAnError(t *testing.T) {
	p := proof.Proof{SHA: sha, CleanBefore: true, CleanAfter: true, LastLine: "all green"}
	code, out := verify(&fakeGit{head: sha, statusFails: true}, stored(p), "")
	if code != 2 || out != "ERROR: git status failed in r\nFAIL\n" {
		t.Errorf("exit %d, out %q", code, out)
	}
}

func TestRunRecordsATreeWhoseStatusFailsAfterTheRun(t *testing.T) {
	g := &fakeGit{head: sha, statuses: []string{""}, statusFails: true, okStatuses: 1}
	files := &fakeFiles{files: map[string]string{}}
	NewRunner(g, &fakeTasks{}, files, files, io.Discard, env(nil), clock()).Run(Options{Repo: "r"})
	p, err := proof.Parse(files.files["r/.tdd/check-proof.json"])
	if err != nil || p.CleanAfter {
		t.Errorf("proof %+v, err %v: a failing status is not a clean tree", p, err)
	}
}
