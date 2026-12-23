package gate

import (
	"path"

	"github.com/Wihrt/mise/harness/internal/domain/evidence"
	"github.com/Wihrt/mise/harness/internal/domain/testreport"
)

// replayTimeout is the time, in seconds, a suite replayed at an acceptance commit may take.
const replayTimeout = 1800

// replay checks out each acceptance commit that declares criteria under .tdd/ of the repository, runs the suites of
// the pass there and returns, by SHA of the commit, the names of the tests that passed. The copy is removed after each
// commit, and a copy left by an earlier run before the first.
func (r *run) replay(o TestsOptions, commits []evidence.Commit) (map[string][]string, error) {
	passedAt := map[string][]string{}
	dir := r.g.files.Resolve(o.Repo)
	work := path.Join(dir, ".tdd", "red")
	for _, c := range commits {
		if !evidence.IsAcceptance(c.Subject) || len(c.Criteria) == 0 {
			continue
		}
		names, err := r.replayAt(o, dir, work, c.SHA)
		if err != nil {
			return nil, err
		}
		passedAt[c.SHA] = names
	}
	return passedAt, nil
}

func (r *run) replayAt(o TestsOptions, dir, work, sha string) ([]string, error) {
	r.removeCopy(dir, work)
	if code, out := r.g.git.Run(dir, "worktree", "add", "--detach", work, sha); code != 0 {
		return nil, failf("cannot check out %s under .tdd: %s", sha, out)
	}
	defer r.removeCopy(dir, work)
	reports := path.Join(work, ".reports")
	if err := r.g.files.MkdirAll(reports); err != nil {
		return nil, failf("cannot create %s: %v", reports, err)
	}
	suites := evidence.TestSuites(o.CheckTasks)
	// The reports are read from the copy; an old commit writes neither the JUnit file nor the job summary of this pass.
	env := []string{"CHECK_REPORT_DIR=" + reports, "CHECK_JUNIT=", "GITHUB_STEP_SUMMARY="}
	for _, suite := range suites {
		if _, err := r.g.tasks.RunWith(work, suite, env, replayTimeout); err != nil {
			return nil, failf("cannot run %s at %s: %v", suite, sha, err)
		}
	}
	var names []string
	set := testreport.Load(r.g.files, reports, suites, maxReportBytes)
	for _, cases := range set.ByTask {
		names = append(names, passed(cases)...)
	}
	return append(names, passed(set.Other)...), nil
}

func passed(cases []testreport.Case) []string {
	var names []string
	for _, c := range cases {
		if c.Status == testreport.Passed {
			names = append(names, c.Name)
		}
	}
	return names
}

// removeCopy deletes the copy and its record in git.
func (r *run) removeCopy(dir, work string) {
	r.g.git.Run(dir, "worktree", "remove", "--force", work)
}
