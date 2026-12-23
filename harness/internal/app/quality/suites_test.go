package quality

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"
)

// suites runs a pass whose suites write report, and the files of the report folder; the mise run exits code.
func suites(t *testing.T, code int, report string, written map[string]string) (int, string) {
	t.Helper()
	p := newPass(t)
	p.mise.play = func(dir string, args []string) int {
		if !slices.Contains(args, "--report-file") {
			return 0
		}
		if report != "" {
			p.files.files[reportFile(args)] = report
		}
		for name, content := range written {
			p.files.files[filepath.Join(dir, name)] = content
		}
		return code
	}
	return p.run()
}

func task(name, status string) string { return `{"name":"` + name + `","status":"` + status + `"}` }

func reportOf(tasks ...string) string {
	text := `{"version":1,"status":"passed","tasks":[`
	for i, t := range tasks {
		if i > 0 {
			text += ","
		}
		text += t
	}
	return text + `]}`
}

const junitFailed = `<testsuite><testcase name="T1"><failure message="no"/></testcase></testsuite>`

func TestSuiteVerdicts(t *testing.T) {
	passed := reportOf(task("test:a", "passed"), task("mutation:a", "passed"))
	green := map[string]string{"test-a.xml": junit, "mutation-a.verdict": "PASS\n"}
	with := func(name, content string) map[string]string {
		m := map[string]string{}
		for k, v := range green {
			m[k] = v
		}
		if content == "" {
			delete(m, name)
		} else {
			m[name] = content
		}
		return m
	}
	cases := map[string]struct {
		code   int
		report string
		files  map[string]string
		exit   int
		line   string
	}{
		"green":                 {0, passed, green, 0, "PASS mutation:a"},
		"no verdict file":       {0, passed, with("mutation-a.verdict", ""), 1, "NO VERDICT mutation:a"},
		"garbage verdict":       {0, passed, with("mutation-a.verdict", "PASSED\n"), 1, "NO VERDICT mutation:a"},
		"verdict FAIL, exit 0":  {0, passed, with("mutation-a.verdict", "FAIL\n"), 1, "FAIL mutation:a"},
		"verdict FAIL on tests": {0, passed, with("test-a.verdict", "FAIL\n"), 1, "FAIL test:a"},
		"failed task":           {1, reportOf(task("test:a", "passed"), task("mutation:a", "failed")), green, 1, "FAIL mutation:a"},
		"skipped task":          {0, reportOf(task("test:a", "passed"), task("mutation:a", "skipped")), green, 1, "NO VERDICT mutation:a"},
		"suite not in report":   {0, reportOf(task("test:a", "passed")), green, 1, "NO VERDICT mutation:a"},
		"no JUnit":              {0, passed, with("test-a.xml", ""), 1, "NO VERDICT test:a"},
		"unreadable JUnit":      {0, passed, with("test-a.xml", "<nope"), 1, "NO VERDICT test:a"},
		"failed test, exit 0":   {0, passed, with("test-a.xml", junitFailed), 1, "FAIL test:a"},
		"failed dependency":     {1, reportOf(task("dep", "failed"), task("test:a", "passed"), task("mutation:a", "passed")), green, 1, "FAIL mise run"},
		"mise failed, unsaid":   {1, passed, green, 1, "FAIL mise run"},
		"no report":             {0, "", green, 1, "NO VERDICT test:a"},
		"unreadable report":     {0, "{", green, 1, "NO VERDICT mutation:a"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			code, out := suites(t, c.code, c.report, c.files)
			want(t, code, out, c.exit, c.line)
		})
	}
}

func TestAVerdictOfAnEarlierPassDoesNotCount(t *testing.T) {
	for name, dir := range map[string]string{"default folder": "", "named folder": "reports"} {
		t.Run(name, func(t *testing.T) {
			p := newPass(t)
			p.mise.environ["CHECK_REPORT_DIR"] = dir
			code, out := p.run()
			want(t, code, out, 0)
			p.mise.play = func(_ string, args []string) int {
				if !slices.Contains(args, "--report-file") {
					return 0
				}
				p.files.files[reportFile(args)] = reportOf(task("test:a", "passed"), task("mutation:a", "passed"))
				return 0
			}
			code, out = p.run()
			want(t, code, out, 1, "NO VERDICT test:a", "NO VERDICT mutation:a")
		})
	}
}

func TestAFolderThatIsNotOfThePassIsLeftAlone(t *testing.T) {
	p := newPass(t)
	kept := filepath.Join(p.repo, "src", "pom.xml")
	p.files.files[kept] = "<x/>"
	p.mise.environ["CHECK_REPORT_DIR"] = "src"
	code, out := p.run()
	want(t, code, out, 2, "holds files this pass did not write")
	if !p.files.Exists(kept) || p.mise.ran("test:a") {
		t.Errorf("pom.xml kept: %v, suites ran: %v", p.files.Exists(kept), p.mise.ran("test:a"))
	}
}

func TestANamedFolderKeepsWhatIsNotAReport(t *testing.T) {
	p := newPass(t)
	p.mise.environ["CHECK_REPORT_DIR"] = "/reports"
	for _, name := range []string{marker, "notes.txt", "old.xml", "old.verdict", logName} {
		p.files.files["/reports/"+name] = "old"
	}
	code, out := p.run()
	want(t, code, out, 0)
	names, _ := p.files.Names("/reports")
	if want := []string{marker, logName, "mutation-a.verdict", "notes.txt", "test-a.xml"}; !slices.Equal(names, want) {
		t.Errorf("folder %v, want %v", names, want)
	}
	if p.files.files["/reports/"+logName] == "old" {
		t.Error("the log of the earlier pass is kept")
	}
}

func TestCheckJUnitIsRelativeToTheRepository(t *testing.T) {
	for given, exported := range map[string]string{"": "", "out/check.xml": "/repo/out/check.xml", "/ci/check.xml": "/ci/check.xml"} {
		p := newPass(t)
		p.mise.environ["CHECK_JUNIT"] = given
		p.run()
		if got := p.mise.environ["CHECK_JUNIT"]; got != exported {
			t.Errorf("CHECK_JUNIT %q: %q, want %q", given, got, exported)
		}
	}
}

func TestRunWhenTheEnvironmentCannotBeSet(t *testing.T) {
	for _, name := range []string{"CHECK_DOWN", "A", "CHECK_BASE", "CHECK_TASKS", "CHECK_JUNIT", "CHECK_REPORT_DIR"} {
		p := newPass(t)
		p.mise.env["CHECK_DOWN"], p.mise.env["CHECK_ENV"] = "d", "A=1"
		p.mise.environ["CHECK_JUNIT"] = "j.xml"
		set := p.deps.Setenv
		p.deps.Setenv = func(k, v string) error {
			if k == name {
				return errors.New("refused")
			}
			return set(k, v)
		}
		code, out := p.run()
		want(t, code, out, 2, "refused")
		if p.mise.ran("test:a") {
			t.Errorf("%s: the suites ran", name)
		}
	}
}
