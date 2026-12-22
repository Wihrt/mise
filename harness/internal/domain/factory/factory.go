// Package factory holds the rules of the verdicts of the factory workflow.
package factory

import (
	"fmt"
	"path"
	"regexp"
	"strings"
)

var datePrefix = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-`)

// Branch is the name the run is published under: factory/<name>, the name being the file of the spec
// without its folder, its leading date and its -design.md ending.
func Branch(spec string) string {
	name := strings.TrimSuffix(path.Base(spec), ".md")
	name = datePrefix.ReplaceAllString(name, "")
	return "factory/" + strings.TrimSuffix(name, "-design")
}

// Review is why the review wrote something, or "" when it wrote nothing: the tree of HEAD is the one
// recorded before the review and git reports no modified or untracked file.
func Review(headTree, wantTree, status string) string {
	if headTree != wantTree {
		return "the tree of HEAD changed"
	}
	if status != "" {
		return "the working tree is not clean"
	}
	return ""
}

// Delivered is why the task is not delivered, or "" when it is: the working tree is clean and the last
// commit is not the acceptance commit of the task.
func Delivered(status, lastSubject, slug string) string {
	if status != "" {
		return "the working tree is not clean"
	}
	if lastSubject == "test("+slug+"): acceptance" {
		return "the last commit is the acceptance commit"
	}
	return ""
}

// MaxRejections is the number of refusals of the review after which a task goes to the arbitration.
const MaxRejections = 3

// Commit is a commit of the run: its sha, the sha of its first parent and its subject.
type Commit struct{ Sha, Parent, Subject string }

// TaskBase is the sha of the parent of the first acceptance commit of the task, and false when there is none.
// The commits come oldest first.
func TaskBase(commits []Commit, slug string) (string, bool) {
	for _, c := range commits {
		if c.Subject == "test("+slug+"): acceptance" {
			return c.Parent, true
		}
	}
	return "", false
}

// Slice is one merge request of the stack: the branch of a task, the branch below it, its last commit and
// the subject of the commit that delivers it.
type Slice struct{ Branch, Base, Sha, Title string }

// Stack cuts the commits of a run, oldest first, into one slice per task of the plan. A slice ends just before
// the first acceptance commit of the next task, the last one at the last commit; the first slice also carries
// what comes before its tests (the plan). Its branch is <branch>-<slug>, not <branch>/<slug>: git cannot hold
// both <branch> and a branch under it.
func Stack(slugs []string, commits []Commit, branch, target string) ([]Slice, error) {
	starts := make([]int, 0, len(slugs)+1)
	from := 0
	for _, slug := range slugs {
		i := indexFrom(commits, from, func(c Commit) bool { return c.Subject == "test("+slug+"): acceptance" })
		if i < 0 {
			return nil, fmt.Errorf("task %s has no acceptance commit after the task before it", slug)
		}
		starts = append(starts, i)
		from = i + 1
	}
	starts = append(starts, len(commits))

	slices := make([]Slice, 0, len(slugs))
	base := target
	for i, slug := range slugs {
		end := starts[i+1]
		d := indexFrom(commits[:end], starts[i], func(c Commit) bool {
			return strings.Contains(c.Subject, "("+slug+"): ") && !strings.HasPrefix(c.Subject, "test("+slug+"): acceptance")
		})
		if d < 0 {
			return nil, fmt.Errorf("task %s has no commit that delivers it", slug)
		}
		s := Slice{Branch: branch + "-" + slug, Base: base, Sha: commits[end-1].Sha, Title: commits[d].Subject}
		slices = append(slices, s)
		base = s.Branch
	}
	return slices, nil
}

func indexFrom(commits []Commit, from int, match func(Commit) bool) int {
	for i := from; i < len(commits); i++ {
		if match(commits[i]) {
			return i
		}
	}
	return -1
}

// Approved is true when the last non-empty line of the review's answer ends with REVUE OK: the answer ends
// with its verdict.
func Approved(answer string) bool {
	lines := strings.Split(strings.TrimRight(answer, " \t\r\n"), "\n")
	return strings.HasSuffix(strings.TrimSpace(lines[len(lines)-1]), "REVUE OK")
}

// Rejections is the number of refusals recorded for the task: the record reads "<slug> <n>", and the
// refusals of another task count for nothing.
func Rejections(record, slug string) int {
	var recorded string
	var n int
	if _, err := fmt.Sscanf(record, "%s %d", &recorded, &n); err != nil || recorded != slug {
		return 0
	}
	return n
}

// Record is the line that keeps the number of refusals of the task.
func Record(slug string, n int) string { return fmt.Sprintf("%s %d\n", slug, n) }

// Instruction is the text a gate keeps for the agents: what follows "<letter>:" without its leading and
// trailing blanks, and false when the text does not start with the letter or says nothing after it.
func Instruction(letter, text string) (string, bool) {
	rest, ok := strings.CutPrefix(text, letter+":")
	rest = strings.TrimSpace(rest)
	if !ok || rest == "" {
		return "", false
	}
	return rest, true
}
