package check

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

const failedReport = `{"version":1,"status":"failed","duration_ms":5000,"tasks":[
{"name":"a","status":"passed","exit_code":0,"duration_ms":400},
{"name":"up","status":"passed","exit_code":0,"duration_ms":10},
{"name":"b","status":"failed","exit_code":3,"duration_ms":4000}]}`

// memFiles is a file system of one report and the files appended to.
type memFiles struct {
	files     map[string]string
	appendErr error
}

func (m *memFiles) Read(path string) (string, error) {
	if c, ok := m.files[path]; ok {
		return c, nil
	}
	return "", errors.New("open " + path + ": no such file")
}

func (m *memFiles) Append(path, content string) error {
	if m.appendErr != nil {
		return m.appendErr
	}
	m.files[path] += content
	return nil
}

func summarize(files *memFiles, env map[string]string, report string) (code int, out, errOut string) {
	var o, e bytes.Buffer
	code = NewSummarizer(files, &o, &e, func(k string) string { return env[k] }).Summarize(SummaryOptions{Report: report, Level: "full"})
	return code, o.String(), e.String()
}

func TestSummarizePrintsTheTableAndNothingElseByDefault(t *testing.T) {
	files := &memFiles{files: map[string]string{"r.json": failedReport}}
	code, out, errOut := summarize(files, map[string]string{"CHECK_TASKS": "a b"}, "r.json")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if !strings.Contains(out, "failed") || !strings.Contains(out, "up") || !strings.Contains(out, "(dependency)") || strings.Contains(out, "::error") {
		t.Errorf("stdout:\n%s", out)
	}
	if len(files.files) != 1 {
		t.Errorf("wrote a file without GITHUB_STEP_SUMMARY: %v", files.files)
	}
}

func TestSummarizeAppendsMarkdownToTheStepSummary(t *testing.T) {
	files := &memFiles{files: map[string]string{"r.json": failedReport, "step.md": "before\n"}}
	code, _, errOut := summarize(files, map[string]string{"GITHUB_STEP_SUMMARY": "step.md"}, "r.json")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	got := files.files["step.md"]
	if !strings.HasPrefix(got, "before\n") || !strings.Contains(got, "### check full") || !strings.Contains(got, "| b | failed | 4.0s |") {
		t.Errorf("step summary:\n%s", got)
	}
}

func TestSummarizeAnnotatesFailuresOnlyUnderGitHubActions(t *testing.T) {
	for env, want := range map[string]bool{"true": true, "false": false, "": false, "TRUE": false} {
		files := &memFiles{files: map[string]string{"r.json": failedReport}}
		_, out, _ := summarize(files, map[string]string{"GITHUB_ACTIONS": env}, "r.json")
		if got := strings.Contains(out, "::error title=check full::b failed (exit 3, 4.0s)\n"); got != want {
			t.Errorf("GITHUB_ACTIONS=%q: annotation %v, want %v\n%s", env, got, want, out)
		}
	}
}

func TestSummarizeRefusesAnUnreadableReport(t *testing.T) {
	for name, content := range map[string]string{"malformed": "{nope", "no tasks": `{"version":1,"status":"passed"}`} {
		files := &memFiles{files: map[string]string{"r.json": content}}
		code, out, errOut := summarize(files, nil, "r.json")
		if code != 2 || out != "" || !strings.Contains(errOut, "harness check summary: r.json: ") {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", name, code, out, errOut)
		}
	}
	code, out, errOut := summarize(&memFiles{files: map[string]string{}}, nil, "missing.json")
	if code != 2 || out != "" || !strings.Contains(errOut, "missing.json") {
		t.Errorf("missing: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestSummarizeKeepsTheTableWhenTheStepSummaryCannotBeWritten(t *testing.T) {
	files := &memFiles{files: map[string]string{"r.json": failedReport}, appendErr: errors.New("disk full")}
	code, out, errOut := summarize(files, map[string]string{"GITHUB_STEP_SUMMARY": "step.md"}, "r.json")
	if code != 1 || !strings.Contains(out, "failed") || !strings.Contains(errOut, "disk full") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}
