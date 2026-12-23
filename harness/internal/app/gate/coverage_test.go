package gate

import (
	"bytes"
	"strings"
	"testing"
)

type trackedGit struct{ listed string }

func (g trackedGit) Run(_ string, args ...string) (int, string) {
	if args[0] == "ls-files" {
		return 0, g.listed
	}
	return 0, ""
}

type reportTask struct{ files fakeFiles }

func (t reportTask) RunWith(string, string, []string, int) (TaskResult, error) {
	return TaskResult{}, nil
}

func (t reportTask) Run(string, string, int) (TaskResult, error) {
	t.files["/r/py.lcov"] = "SF:app/a.py\nDA:1,0\nend_of_record\nSF:.venv/lib/b.py\nDA:1,0\nend_of_record\n"
	return TaskResult{}, nil
}

func TestFindingsIgnoreUntrackedFiles(t *testing.T) {
	files := fakeFiles{"/r/app/a.py": "x = 1\n"}
	var out bytes.Buffer
	New(trackedGit{listed: "app/a.py\n"}, files, reportTask{files}, &out).
		Run(Options{Task: "test", Repo: "/r", Coverage: []string{"py.lcov"}, Timeout: 5})
	got := out.String()
	if !strings.Contains(got, "UNCOVERED app/a.py:1-1") || strings.Contains(got, ".venv") {
		t.Errorf("output %q: want the tracked file judged, the untracked one ignored", got)
	}
}

type stubVerifier struct {
	ok      bool
	reasons string
}

func (v stubVerifier) Verify(string) (bool, string) { return v.ok, v.reasons }

type neverTask struct{ t *testing.T }

func (n neverTask) RunWith(string, string, []string, int) (TaskResult, error) {
	n.t.Fatal("task run")
	return TaskResult{}, nil
}

func (n neverTask) Run(string, string, int) (TaskResult, error) {
	n.t.Error("the task ran")
	return TaskResult{}, nil
}

func TestReuseCheckReadsTheExistingReportWithoutRunningTheTask(t *testing.T) {
	files := fakeFiles{"/r/app/a.py": "x = 1\n", "/r/py.lcov": "SF:app/a.py\nDA:1,0\nend_of_record\n"}
	var out bytes.Buffer
	code := New(trackedGit{listed: "app/a.py\n"}, files, neverTask{t}, &out).WithVerifier(stubVerifier{ok: true}).
		Run(Options{Task: "test", Repo: "/r", Coverage: []string{"py.lcov"}, ReuseCheck: true})
	got := out.String()
	if code != 1 || !strings.Contains(got, "UNCOVERED app/a.py:1-1") {
		t.Errorf("exit %d, output %q: want the existing report judged", code, got)
	}
	if !files.IsFile("/r/py.lcov") {
		t.Error("the existing report was removed")
	}
}

func TestReuseCheckRefusesAnInvalidProof(t *testing.T) {
	var out bytes.Buffer
	code := New(trackedGit{}, fakeFiles{}, neverTask{t}, &out).WithVerifier(stubVerifier{reasons: "stale"}).
		Run(Options{Task: "test", Repo: "/r", Coverage: []string{"py.lcov"}, ReuseCheck: true})
	if want := "ERROR: no valid check proof: stale\nFAIL\n"; code != 2 || out.String() != want {
		t.Errorf("exit %d, output %q, want 2 and %q", code, out.String(), want)
	}
}
