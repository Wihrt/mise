package gate

import (
	"path"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"

	apprules "github.com/Wihrt/mise/harness/internal/app/rules"
	"github.com/Wihrt/mise/harness/internal/domain/checkreport"
	"github.com/Wihrt/mise/harness/internal/domain/coverage"
	"github.com/Wihrt/mise/harness/internal/domain/evidence"
	"github.com/Wihrt/mise/harness/internal/domain/rules"
	"github.com/Wihrt/mise/harness/internal/domain/testreport"
)

// maxReportBytes is the largest JUnit file read; a larger one counts as no report.
const maxReportBytes = 20 << 20

// TestsOptions are the arguments of one tests gate run.
type TestsOptions struct {
	Repo    string
	Report  string // the report of the pass, as `mise run --report-file` wrote it
	Reports string // the folder of the JUnit files of the pass; empty: none
	Level   string // normal or full
	// Base is the git revision the commits of the merge request start from; empty: none.
	Base       string
	CheckTasks []string // CHECK_TASKS: the tasks of the pass
	// Summary is the file of the job summary of GitHub Actions (GITHUB_STEP_SUMMARY); empty outside it.
	Summary string
}

// Tests judges what the pass proves and returns the exit code: 0 PASS, 1 FAIL, 2 usage or environment error.
func (g *Gate) Tests(o TestsOptions) int {
	r := &run{g: g}
	findings, rules, err := r.judgeAll(o)
	if err != nil {
		r.out("ERROR: " + err.Error())
		r.out("FAIL")
		return 2
	}
	for _, f := range rules {
		r.out(f.Line())
	}
	pass := true
	var blocking, characterized []evidence.Finding
	for _, f := range findings {
		r.out(f.Line())
		if f.Kind == evidence.Characterization {
			characterized = append(characterized, f)
		}
		if f.Blocking() {
			pass = false
			blocking = append(blocking, f)
		}
	}
	r.summarize(o.Summary, rules, characterized, blocking)
	if pass {
		r.out("PASS")
		return 0
	}
	r.out("FAIL")
	return 1
}

// JudgeTests judges what the pass proves, the exceptions of the repository applied; nothing is printed.
func (g *Gate) JudgeTests(o TestsOptions) ([]evidence.Finding, error) {
	return (&run{g: g}).judgeTests(o)
}

// TestExceptions reads the [exceptions.tests] of the stack.toml of the repository.
func (g *Gate) TestExceptions(repo string) (evidence.Exceptions, error) {
	return (&run{g: g}).testExceptions(repo)
}

// judgeAll are the findings of the pass and the changes it makes to its own rule.
func (r *run) judgeAll(o TestsOptions) (findings, rules []evidence.Finding, err error) {
	if findings, err = r.judgeTests(o); err != nil {
		return nil, nil, err
	}
	rules, err = r.ruleChanges(o)
	return findings, rules, err
}

func (r *run) judgeTests(o TestsOptions) ([]evidence.Finding, error) {
	data, err := r.g.files.Read(o.Report)
	if err != nil {
		return nil, failf("cannot read the report %s: %v", o.Report, err)
	}
	report, err := checkreport.Parse(data)
	if err != nil {
		return nil, failf("%s: %v", o.Report, err)
	}
	tasks := make([]string, 0, len(report.Tasks))
	for _, t := range report.Tasks {
		tasks = append(tasks, t.Name)
	}
	tests := testreport.Load(r.g.files, o.Reports, tasks, maxReportBytes)
	exceptions, err := r.testExceptions(o.Repo)
	if err != nil {
		return nil, err
	}
	full := o.Level == "full"
	suites := evidence.TestSuites(o.CheckTasks)
	findings := evidence.Suites(report, tests, suites, full)
	if full {
		findings = append(findings, evidence.Skips(tests, suites)...)
	}
	commits, err := r.history(o)
	if err != nil {
		return nil, err
	}
	findings = append(findings, evidence.Acceptance(commits)...)
	if full {
		criteria, err := r.criteria(o, commits, tests)
		if err != nil {
			return nil, err
		}
		findings = append(findings, criteria...)
		passedAt, err := r.replay(o, commits)
		if err != nil {
			return nil, err
		}
		findings = append(findings, evidence.RedProof(commits, passedAt)...)
	}
	return evidence.Excuse(findings, exceptions, full), nil
}

// testExceptions reads the [exceptions.tests] table of the stack.toml of the repository.
func (r *run) testExceptions(repo string) (evidence.Exceptions, error) {
	exceptions, err := r.declared(repo)
	return exceptions.Tests, err
}

// declared are the exceptions the gates of this package read.
type declared struct {
	Tests map[string]string `toml:"tests"`
	// Bodies are keyed `<file> <function>`.
	Bodies map[string]string `toml:"bodies"`
	// Complexity is keyed `<file> <function> cyclomatic=<n> cognitive=<n>`.
	Complexity map[string]string `toml:"complexity"`
}

// declared reads the [exceptions] tables of the stack.toml at the root of the repository, and nothing else of the file:
// the gate does not judge the rest of the declaration. No file, no exception.
func (r *run) declared(repo string) (declared, error) {
	file := path.Join(repo, "stack.toml")
	if !r.g.files.IsFile(file) {
		return declared{}, nil
	}
	data, err := r.g.files.Read(file)
	if err != nil {
		return declared{}, failf("cannot read %s: %v", file, err)
	}
	var stack struct {
		Exceptions declared `toml:"exceptions"`
	}
	if err := toml.Unmarshal([]byte(data), &stack); err != nil {
		return declared{}, failf("%s: %v", file, err)
	}
	return stack.Exceptions, nil
}

// history reads the commits of Base..HEAD, oldest first, with the files each touches. No base: none; a base git does
// not know is an error.
func (r *run) history(o TestsOptions) ([]evidence.Commit, error) {
	if o.Base == "" {
		return nil, nil
	}
	dir := r.g.files.Resolve(o.Repo)
	code, log := r.g.git.Run(dir, "log", "--no-merges", "--reverse", "--name-only", "--format=%x1e%H%x1f%B%x1f", o.Base+"..HEAD")
	if code != 0 {
		return nil, failf("git log %s..HEAD failed with exit %d", o.Base, code)
	}
	var commits []evidence.Commit
	for _, rec := range strings.Split(log, "\x1e")[1:] {
		sha, rest, _ := strings.Cut(rec, "\x1f")
		msg, files, _ := strings.Cut(rest, "\x1f")
		subject, _, _ := strings.Cut(msg, "\n")
		commits = append(commits, evidence.Commit{SHA: sha, Subject: subject, Criteria: evidence.ParseCriteria(msg), Characterization: evidence.ParseCharacterization(msg), Files: strings.Split(strings.TrimSpace(files), "\n")})
	}
	return commits, nil
}

// criteria judges the criteria the commits declare against the specs the repository tracks.
func (r *run) criteria(o TestsOptions, commits []evidence.Commit, tests testreport.Set) ([]evidence.Finding, error) {
	if o.Base == "" {
		return nil, nil
	}
	dir := r.g.files.Resolve(o.Repo)
	var known []string
	code, listed := r.g.git.Run(dir, "ls-files", "*.md")
	if code != 0 {
		return nil, failf("git ls-files failed with exit %d", code)
	}
	for _, f := range strings.Fields(listed) {
		if md, err := r.g.files.Read(path.Join(o.Repo, f)); err == nil {
			known = append(known, evidence.SpecIDs(md)...)
		}
	}
	produced, err := r.produced(o, dir)
	if err != nil {
		return nil, err
	}
	waived, err := r.waived(o, dir)
	if err != nil {
		return nil, err
	}
	return evidence.Criteria(commits, known, tests, produced, waived), nil
}

// produced names the files Base...HEAD adds production code to.
func (r *run) produced(o TestsOptions, dir string) ([]string, error) {
	added, err := apprules.New(r.g.git).Added(dir, o.Base, "HEAD", rules.Exemptible)
	if err != nil {
		return nil, failf("cannot read the lines %s...HEAD adds: %v", o.Base, err)
	}
	var files []string
	for _, f := range added {
		// A link gives its file whatever the path it holds reads like.
		if f.Link && !coverage.IsTestPath(f.Path) || evidence.AddsProduction(f.Path, f.Before, f.After, f.Lines) {
			files = append(files, rules.Escape(f.Path))
		}
	}
	return files, nil
}

// waived says whether a commit of Base..HEAD declares the absence of criterion. Git refuses a NUL in a message, so no
// message can pass for another.
func (r *run) waived(o TestsOptions, dir string) (bool, error) {
	code, log := r.g.git.Run(dir, "log", "--no-merges", "--no-show-signature", "-z", "--format=%B", o.Base+"..HEAD")
	if code != 0 {
		return false, failf("git log %s..HEAD failed with exit %d", o.Base, code)
	}
	return slices.ContainsFunc(strings.Split(log, "\x00"), func(message string) bool {
		return len(evidence.ParseWaiver(message)) > 0
	}), nil
}

// ruleChanges shows what Base..HEAD changes to the rule of the pass. No base: none; a git that fails is an error.
func (r *run) ruleChanges(o TestsOptions) ([]evidence.Finding, error) {
	if o.Base == "" {
		return nil, nil
	}
	dir := r.g.files.Resolve(o.Repo)
	code, diff := r.g.git.Run(dir, "diff", "--name-status", o.Base+"...HEAD")
	if code != 0 {
		return nil, failf("git diff %s...HEAD failed with exit %d", o.Base, code)
	}
	var changes []evidence.FileChange
	for _, line := range strings.Split(diff, "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) < 2 {
			continue
		}
		file := fields[len(fields)-1]
		_, before := r.g.git.Run(dir, "show", o.Base+":"+file)
		_, after := r.g.git.Run(dir, "show", "HEAD:"+file)
		changes = append(changes, evidence.FileChange{Path: file, Deleted: strings.HasPrefix(fields[0], "D"), Before: before, After: after})
	}
	return evidence.RuleChanges(changes), nil
}

// summarize appends the rule changes and the blocking lines to the job summary. No summary file, or nothing to say:
// nothing.
func (r *run) summarize(summary string, rules, characterized, blocking []evidence.Finding) {
	if summary == "" || (len(rules) == 0 && len(characterized) == 0 && len(blocking) == 0) {
		return
	}
	text, _ := r.g.files.Read(summary)
	text += section("La règle a changé", rules) + section("Caractérisation", characterized) + section("La porte des tests", blocking)
	_ = r.g.files.Write(summary, text)
}

func section(title string, findings []evidence.Finding) string {
	if len(findings) == 0 {
		return ""
	}
	text := "\n## " + title + "\n\n"
	for _, f := range findings {
		text += "- " + f.Line() + "\n"
	}
	return text
}
