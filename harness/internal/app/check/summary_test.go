package check

import (
	"bytes"
	"errors"
	"slices"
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

func (m *memFiles) ReadTail(path string, max int64) (string, error) { return m.Read(path) }

func (m *memFiles) ReadLimited(path string, max int64) (string, error) {
	c, err := m.Read(path)
	if err == nil && int64(len(c)) > max {
		err = errors.New("file too large")
	}
	return c, err
}

func (m *memFiles) List(dir string) ([]string, error) {
	var out []string
	for path := range m.files {
		if strings.HasPrefix(path, dir+"/") && strings.HasSuffix(path, ".xml") {
			out = append(out, path)
		}
	}
	slices.Sort(out)
	return out, nil
}

func (m *memFiles) Put(path, content string) error {
	if m.appendErr != nil {
		return m.appendErr
	}
	m.files[path] = content
	return nil
}

func (m *memFiles) Append(path, content string) error {
	if m.appendErr != nil {
		return m.appendErr
	}
	m.files[path] += content
	return nil
}

func summarize(files *memFiles, env map[string]string, report string) (code int, out, errOut string) {
	return summarizeWith(files, env, SummaryOptions{Report: report, Level: "full"})
}

func summarizeWith(files *memFiles, env map[string]string, o SummaryOptions) (code int, out, errOut string) {
	var so, e bytes.Buffer
	code = NewSummarizer(files, &so, &e, func(k string) string { return env[k] }).Summarize(o)
	return code, so.String(), e.String()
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
		if code != 2 || out != "" || !strings.Contains(errOut, "qg check summary: r.json: ") {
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

func TestSummarizeWritesJUnitUnderGitLabCIAtTheDefaultPath(t *testing.T) {
	files := &memFiles{files: map[string]string{"r.json": failedReport}}
	code, _, errOut := summarize(files, map[string]string{"GITLAB_CI": "true"}, "r.json")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if got := files.files[".tdd/check-junit.xml"]; !strings.Contains(got, `<failure message="exit 3">`) {
		t.Errorf("junit file: %q (files %v)", got, files.files)
	}
}

func TestSummarizeWritesNoJUnitOutsideGitLabCIUnlessAskedFor(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		opts SummaryOptions
		path string
	}{
		{"nothing", nil, SummaryOptions{}, ""},
		{"github", map[string]string{"GITHUB_ACTIONS": "true", "GITHUB_STEP_SUMMARY": "s.md"}, SummaryOptions{}, ""},
		{"gitlab false", map[string]string{"GITLAB_CI": "false"}, SummaryOptions{}, ""},
		{"env", map[string]string{"CHECK_JUNIT": "env.xml"}, SummaryOptions{}, "env.xml"},
		{"flag", map[string]string{"CHECK_JUNIT": "env.xml", "GITLAB_CI": "true"}, SummaryOptions{JUnit: "flag.xml"}, "flag.xml"},
		{"gitlab and env", map[string]string{"CHECK_JUNIT": "env.xml", "GITLAB_CI": "true"}, SummaryOptions{}, "env.xml"},
	}
	for _, tt := range tests {
		files := &memFiles{files: map[string]string{"r.json": failedReport}}
		tt.opts.Report, tt.opts.Level = "r.json", "full"
		if code, _, errOut := summarizeWith(files, tt.env, tt.opts); code != 0 {
			t.Fatalf("%s: exit %d, stderr %q", tt.name, code, errOut)
		}
		var written []string
		for path := range files.files {
			if strings.HasSuffix(path, ".xml") {
				written = append(written, path)
			}
		}
		if (tt.path == "") != (len(written) == 0) || (tt.path != "" && (len(written) != 1 || written[0] != tt.path)) {
			t.Errorf("%s: wrote %v, want %q", tt.name, written, tt.path)
		}
	}
}

func TestSummarizeReportsAJUnitFileThatCannotBeWritten(t *testing.T) {
	files := &memFiles{files: map[string]string{"r.json": failedReport}, appendErr: errors.New("read-only")}
	code, out, errOut := summarizeWith(files, nil, SummaryOptions{Report: "r.json", Level: "full", JUnit: "j.xml"})
	if code != 1 || !strings.Contains(out, "failed") || !strings.Contains(errOut, "j.xml: read-only") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

const goJUnit = `<testsuites><testsuite name="p"><testcase classname="pkg" name="TestBad" time="0.012"><failure message="boom">first
second</failure></testcase><testcase classname="pkg" name="TestOk"/></testsuite></testsuites>`

func withReports(extra map[string]string) *memFiles {
	files := map[string]string{"r.json": failedReport, "rep/b.xml": goJUnit, "rep/a.xml": `<testsuite><testcase name="t"/></testsuite>`}
	for k, v := range extra {
		files[k] = v
	}
	return &memFiles{files: files}
}

func TestSummarizeNamesTheSummaryAfterItsTitle(t *testing.T) {
	files := &memFiles{files: map[string]string{"r.json": failedReport}}
	env := map[string]string{"GITHUB_ACTIONS": "true", "GITLAB_CI": "true"}
	code, out, errOut := summarizeWith(files, env, SummaryOptions{Report: "r.json", Level: "full", Title: "quality-gate", ReportsDir: "rep"})
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	for _, want := range []string{"quality-gate total: ", "::error title=quality-gate::b failed"} {
		if !strings.Contains(out, want) {
			t.Errorf("out lacks %q: %q", want, out)
		}
	}
	if got := files.files["rep/check.xml"]; !strings.Contains(got, `<testsuite name="quality-gate"`) || strings.Contains(out, "check full") {
		t.Errorf("junit %q, out %q", got, out)
	}
}

func TestSummarizeAddsTheTestLevelFromTheReportFolder(t *testing.T) {
	files := withReports(map[string]string{"step.md": ""})
	env := map[string]string{"CHECK_TASKS": "a b", "GITHUB_ACTIONS": "true", "GITHUB_STEP_SUMMARY": "step.md"}
	code, out, errOut := summarizeWith(files, env, SummaryOptions{Report: "r.json", Level: "full", ReportsDir: "rep"})
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	for _, want := range []string{"  FAIL pkg › TestBad (12ms)", "      boom", "1 test", "2 tests, 1 failed", "::error title=check full::b › pkg › TestBad failed: boom"} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q:\n%s", want, out)
		}
	}
	if md := files.files["step.md"]; !strings.Contains(md, "#### Failed tests of b") || !strings.Contains(md, "<summary>pkg › TestBad (12ms)</summary>") {
		t.Errorf("step summary:\n%s", md)
	}
}

func TestSummarizeKeepsTheSuiteLevelWithoutAUsableReportFolder(t *testing.T) {
	for name, files := range map[string]*memFiles{"missing": {files: map[string]string{"r.json": failedReport}}, "empty": {files: map[string]string{"r.json": failedReport, "rep/notes.txt": "x"}}} {
		code, out, errOut := summarizeWith(files, nil, SummaryOptions{Report: "r.json", Level: "full", ReportsDir: "rep"})
		if code != 0 || errOut != "" || strings.Contains(out, "no test report") || strings.Contains(out, "FAIL pkg") {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", name, code, out, errOut)
		}
	}
}

func TestSummarizeWarnsOnceAboutAMalformedFileAndKeepsTheOthers(t *testing.T) {
	files := withReports(map[string]string{"rep/bad.xml": "<oops"})
	code, out, _ := summarizeWith(files, nil, SummaryOptions{Report: "r.json", Level: "full", ReportsDir: "rep"})
	if code != 0 || strings.Count(out, "warning: bad.xml: ") != 1 || !strings.Contains(out, "FAIL pkg") {
		t.Errorf("exit %d, stdout:\n%s", code, out)
	}
}

func TestSummarizeSaysWhenAFailedSuiteHasNoReportFile(t *testing.T) {
	files := &memFiles{files: map[string]string{"r.json": failedReport, "rep/a.xml": `<testsuite><testcase name="t"/></testsuite>`}}
	_, out, _ := summarizeWith(files, nil, SummaryOptions{Report: "r.json", Level: "full", ReportsDir: "rep"})
	if !strings.Contains(out, "  no test report: see the log") {
		t.Errorf("stdout:\n%s", out)
	}
}

func TestSummarizeWritesTheSuiteJUnitInTheReportFolder(t *testing.T) {
	files := withReports(nil)
	code, _, _ := summarizeWith(files, map[string]string{"GITLAB_CI": "true"}, SummaryOptions{Report: "r.json", Level: "full", ReportsDir: "rep"})
	if got := files.files["rep/check.xml"]; code != 0 || !strings.Contains(got, `<testsuite name="check full"`) {
		t.Errorf("exit %d, rep/check.xml: %q", code, got)
	}
	if _, ok := files.files[".tdd/check-junit.xml"]; ok {
		t.Error("wrote the default path although the folder is known")
	}
	// The suite-level file is not read back as a test report of the pass that wrote it.
	if strings.Contains(files.files["rep/check.xml"], "TestBad") {
		t.Error("check.xml holds tests")
	}
}

const outputLog = "[a] $ x\na output\n[b] $ y\nline 1\nline 2\nline 3\nFinished in 1ms\nERROR 1 task(s) failed:\n"

func TestSummarizeQuotesTheEndOfTheFailedSuiteOutput(t *testing.T) {
	files := &memFiles{files: map[string]string{"r.json": failedReport, "pass.log": outputLog, "step.md": ""}}
	env := map[string]string{"GITHUB_STEP_SUMMARY": "step.md", "GITLAB_CI": "true"}
	code, out, errOut := summarizeWith(files, env, SummaryOptions{Report: "r.json", Level: "full", Log: "pass.log", Tail: 2})
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if !strings.Contains(out, "  last 2 lines of its output:\n    | line 2\n    | line 3\n") || strings.Contains(out, "a output") || strings.Contains(out, "line 1") {
		t.Errorf("stdout:\n%s", out)
	}
	if md := files.files["step.md"]; !strings.Contains(md, "<details><summary>Output of b (last 2 lines)</summary>") {
		t.Errorf("step summary:\n%s", md)
	}
	if xml := files.files[".tdd/check-junit.xml"]; !strings.Contains(xml, "line 2&#xA;line 3</failure>") {
		t.Errorf("junit:\n%s", xml)
	}
}

func TestSummarizeQuotesThirtyLinesByDefaultAndToleratesAMissingLog(t *testing.T) {
	var b strings.Builder
	b.WriteString("[b] $ y\n")
	for i := range 40 {
		b.WriteString("l" + strings.Repeat("x", i%3) + "\n")
	}
	files := &memFiles{files: map[string]string{"r.json": failedReport, "pass.log": b.String()}}
	_, out, _ := summarizeWith(files, nil, SummaryOptions{Report: "r.json", Level: "full", Log: "pass.log"})
	if !strings.Contains(out, "last 30 lines of its output") {
		t.Errorf("default tail:\n%s", out)
	}
	code, out, errOut := summarizeWith(files, nil, SummaryOptions{Report: "r.json", Level: "full", Log: "absent.log"})
	if code != 0 || errOut != "" || strings.Contains(out, "of its output") {
		t.Errorf("missing log: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

// [RES-029]
func TestSummarizeSkipsAJUnitFileOverTheLimitWithOneWarning(t *testing.T) {
	files := withReports(map[string]string{"rep/b.xml": goJUnit + strings.Repeat(" ", maxReportBytes)})
	code, out, _ := summarizeWith(files, nil, SummaryOptions{Report: "r.json", Level: "full", ReportsDir: "rep"})
	if code != 0 || strings.Count(out, "warning: b.xml: file too large") != 1 || strings.Contains(out, "FAIL pkg") {
		t.Errorf("exit %d, stdout:\n%s", code, out)
	}
	if !strings.Contains(out, "  no test report: see the log") {
		t.Errorf("the suite does not keep its suite-level line:\n%s", out)
	}
}

func TestSummarizeMasksWhatItQuotesFromTheSuites(t *testing.T) {
	files := &memFiles{files: map[string]string{
		"r.json":        failedReport,
		"log":           "[b] the tail says hidden-value\n",
		"dir/b.xml":     `<testsuite name="s"><testcase classname="hidden-value.C" name="t[hidden-value]"><failure message="got hidden-value &amp; more">at hidden-value</failure></testcase></testsuite>`,
		"dir/other.xml": `<testsuite name="s"><testcase classname="c" name="hidden-value"><failure/></testcase></testsuite>`,
	}}
	var out, errOut strings.Builder
	env := map[string]string{"GITHUB_STEP_SUMMARY": "step.md", "GITHUB_ACTIONS": "true", "CHECK_JUNIT": "out.xml"}
	NewSummarizer(files, &out, &errOut, func(k string) string { return env[k] }).Summarize(SummaryOptions{
		Report: "r.json", Level: "full", ReportsDir: "dir", Log: "log",
		Mask: strings.NewReplacer("hidden-value", "[redacted]"),
	})
	all := out.String() + errOut.String() + files.files["step.md"] + files.files["out.xml"]
	if strings.Contains(all, "hidden-value") || !strings.Contains(all, "[redacted]") {
		t.Errorf("%s", all)
	}
}
