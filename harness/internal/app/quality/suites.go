package quality

import (
	"bytes"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Wihrt/mise/harness/internal/app/check"
	"github.com/Wihrt/mise/harness/internal/domain/checkreport"
	"github.com/Wihrt/mise/harness/internal/domain/rules"
	"github.com/Wihrt/mise/harness/internal/domain/testreport"
)

const (
	// defaultReports is the report folder when CHECK_REPORT_DIR is not set, where a CI takes it from.
	defaultReports = ".tdd/check-report"
	// marker is the file that says a folder is the pass's own.
	marker = ".check-report"
	// logName is the output of the suites, in the report folder.
	logName = "check.log"
	// maxVerdictBytes and maxJUnitBytes are the largest files read.
	maxVerdictBytes = 64
	maxJUnitBytes   = 20 << 20
)

// suiteRun is the one `mise run` of the suites of a pass, played when the first of them is judged.
type suiteRun struct {
	pass   *pass
	played bool
	code   int
	parsed checkreport.Report
	tests  testreport.Set
	// problem is why the suites did not run, or why their report says nothing.
	problem *Verdict
}

// report is the file mise writes the report of the suites to.
func (s *suiteRun) report() string { return filepath.Join(s.pass.scratch, "report.json") }

// freshFolder empties the report folder of the reports and verdicts of an earlier pass, and exports it to the suites.
// The default folder is the pass's own; another one is only emptied when it is empty or a pass marked it.
func (s *suiteRun) freshFolder() error {
	p := s.pass
	if p.owned {
		if err := p.Files.RemoveAll(p.reports); err != nil {
			return err
		}
	} else if err := s.clear(p.reports); err != nil {
		return err
	}
	if err := p.Files.Put(filepath.Join(p.reports, marker), ""); err != nil {
		return err
	}
	return p.export(map[string]string{"CHECK_REPORT_DIR": p.reports})
}

// clear removes what a pass wrote in a folder the user named.
func (s *suiteRun) clear(dir string) error {
	names, err := s.pass.Files.Names(dir)
	if err != nil {
		return err
	}
	if len(names) > 0 && !slices.Contains(names, marker) {
		return fmt.Errorf("%s holds files this pass did not write (give CHECK_REPORT_DIR an empty or new folder)", dir)
	}
	for _, name := range names {
		if name == logName || strings.HasSuffix(name, ".xml") || strings.HasSuffix(name, ".verdict") {
			if err := s.pass.Files.RemoveAll(filepath.Join(dir, name)); err != nil {
				return err
			}
		}
	}
	return nil
}

// play runs the suites once, in a fresh report folder, and reads what mise and they wrote.
func (s *suiteRun) play() {
	if s.played {
		return
	}
	s.played = true
	p := s.pass
	if err := s.freshFolder(); err != nil {
		v := broken("no report folder: %v", err)
		s.problem = &v
		return
	}
	args := []string{"--jobs", "1", "--force", "--continue-on-error", "--report-file", s.report()}
	for i, t := range p.tasks {
		if i > 0 {
			args = append(args, ":::")
		}
		args = append(args, t)
	}
	var log bytes.Buffer
	code, err := p.mise(p.Context, io.MultiWriter(p.Out, &log), args...)
	if err != nil {
		v := broken("mise run: %v", err)
		s.problem = &v
		return
	}
	s.code = code
	s.read(log.String())
}

// read reads the report of mise and the JUnit files of the suites, and keeps the log for the summary.
func (s *suiteRun) read(log string) {
	p := s.pass
	if err := p.Files.Put(filepath.Join(p.reports, logName), p.mask(log)); err != nil {
		p.say("warning: cannot write the log of the suites: %v", err)
	}
	data, err := p.Files.Read(s.report())
	if err == nil {
		s.parsed, err = checkreport.Parse(data)
	}
	if err != nil {
		p.say("ERROR: no report of the suites: %s", rules.Escape(err.Error()))
		return
	}
	names := make([]string, 0, len(s.parsed.Tasks))
	for _, t := range s.parsed.Tasks {
		names = append(names, t.Name)
	}
	s.tests = testreport.Load(p.Files, p.reports, names, maxJUnitBytes)
}

// verdictName is the file a suite of mutation writes its verdict to.
func verdictName(task string) string { return strings.ReplaceAll(task, ":", "-") + ".verdict" }

// verdictFile is what a suite of mutation wrote as its verdict; "" when it wrote none, or for another suite: a test
// may run a gate that fails on purpose, under the name of its own suite.
func (s *suiteRun) verdictFile(task string) string {
	if !strings.HasPrefix(task, "mutation:") {
		return ""
	}
	text, _ := s.pass.Files.ReadLimited(filepath.Join(s.pass.reports, verdictName(task)), maxVerdictBytes)
	return strings.TrimSpace(text)
}

// silent is a suite without a verdict, and why.
func silent(task, why string) Verdict {
	return Verdict{Lines: []string{rules.Escape(task) + ": no verdict: " + rules.Escape(why)}}
}

// status is what the report of mise says of a task, "" when it does not name it.
func (s *suiteRun) status(task string) string {
	status := ""
	for _, t := range s.parsed.Tasks {
		if t.Name == task {
			status = t.Status
		}
	}
	return status
}

// judge is the verdict of one suite of CHECK_TASKS.
func (s *suiteRun) judge(task string) Verdict {
	s.play()
	if s.problem != nil {
		return *s.problem
	}
	status := s.status(task)
	verdict := s.verdictFile(task)
	switch {
	case status == checkreport.Failed || verdict == "FAIL":
		return Verdict{State: Fail}
	case status == "":
		return silent(task, "not in the report of mise")
	case status != "passed":
		return silent(task, "mise says "+status)
	case strings.HasPrefix(task, "test:"):
		return s.judgeTests(task)
	case strings.HasPrefix(task, "mutation:") && verdict != "PASS":
		return silent(task, "no PASS or FAIL in "+verdictName(task))
	}
	return Verdict{State: Pass}
}

// judgeTests is the verdict of a suite of tests that succeeded: its JUnit has to be there, with no failed test, unless
// an exception of the repository covers the suite.
func (s *suiteRun) judgeTests(task string) Verdict {
	cases, wrote := s.tests.ByTask[task]
	if !wrote {
		return s.excused(task)
	}
	_, failed, _ := testreport.Count(cases)
	return passed(failed == 0)
}

// excused is the verdict of a suite that succeeded without a JUnit file: PASS when [exceptions.tests] names the suite,
// with its reason, else none.
func (s *suiteRun) excused(task string) Verdict {
	exceptions, err := s.pass.Exceptions(s.pass.repo, s.pass.head)
	if err != nil {
		return broken("%v", err)
	}
	reason := strings.TrimSpace(exceptions[task])
	if reason == "" {
		slug := strings.ReplaceAll(task, ":", "-")
		return silent(task, "no JUnit file "+slug+".xml (or "+slug+"-*.xml) that can be read")
	}
	return passed(true, "EXCEPTION "+rules.Escape(task)+" "+rules.Escape(reason))
}

// rest is what fails outside the suites named: a dependency, or mise itself.
func (s *suiteRun) rest() Verdict {
	s.play()
	if s.problem != nil {
		return *s.problem
	}
	var lines []string
	named := false
	for _, t := range s.parsed.Tasks {
		if t.Status != checkreport.Failed {
			continue
		}
		if slices.Contains(s.pass.tasks, t.Name) {
			named = true
			continue
		}
		lines = append(lines, "FAIL "+rules.Escape(t.Name)+" (dependency)")
	}
	if s.code != 0 && !named && len(lines) == 0 {
		lines = append(lines, fmt.Sprintf("mise run exited %d and names no failed task", s.code))
	}
	return passed(len(lines) == 0, lines...)
}

// summarize renders the report of the suites, when they ran.
func (s *suiteRun) summarize() {
	if !s.played || s.problem != nil {
		return
	}
	s.pass.Summarize(check.SummaryOptions{
		Report: s.report(), Title: "quality-gate", ReportsDir: s.pass.reports, Log: filepath.Join(s.pass.reports, logName),
		Mask: s.pass.hidden,
	})
}
