package evidence

import (
	"strings"

	"github.com/Wihrt/mise/harness/internal/domain/checkreport"
	"github.com/Wihrt/mise/harness/internal/domain/testreport"
)

// testPrefix starts the name of every suite of tests.
const testPrefix = "test:"

// TestSuites are the tasks of CHECK_TASKS that are suites of tests: the ones named test:*.
func TestSuites(checkTasks []string) []string {
	var out []string
	for _, t := range checkTasks {
		if strings.HasPrefix(t, testPrefix) {
			out = append(out, t)
		}
	}
	return out
}

// ran says whether a task of the report played: it passed or failed.
func ran(t checkreport.Task) bool { return t.Status == "passed" || t.Status == checkreport.Failed }

// Suites judges the suites of tests of a pass. A suite that did not run is NOT RUN, but only in full: a normal pass
// runs the suites the diff touches. A suite that ran has to have written a JUnit file (NO REPORT, a file that cannot be
// read counts as none) holding at least one test (NO TESTS).
func Suites(report checkreport.Report, tests testreport.Set, suites []string, full bool) []Finding {
	var out []Finding
	for _, suite := range suites {
		task, scheduled := checkreport.Task{}, false
		for _, t := range report.Tasks {
			if t.Name == suite {
				task, scheduled = t, true
			}
		}
		switch cases, wrote := tests.ByTask[suite]; {
		case !scheduled || !ran(task):
			if full {
				out = append(out, Finding{Kind: NotRun, Subject: suite})
			}
		case !wrote:
			out = append(out, Finding{Kind: NoReport, Subject: suite})
		case len(cases) == 0:
			out = append(out, Finding{Kind: NoTests, Subject: suite})
		}
	}
	return out
}
