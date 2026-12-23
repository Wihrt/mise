package gate

import (
	"strings"

	"github.com/Wihrt/mise/harness/internal/domain"
	"github.com/Wihrt/mise/harness/internal/domain/mutation"
)

// MutationOptions are the arguments of one mutation gate run.
type MutationOptions struct {
	Repo   string
	Report string // gremlins JSON report
	Base   string // git revision the changed lines are taken from; empty: none
}

// Mutation judges a gremlins report and returns the exit code: 0 PASS, 1 FAIL,
// 2 usage or environment error.
func (g *Gate) Mutation(o MutationOptions) int {
	r := &run{g: g}
	findings, rep, err := r.judgeMutation(o)
	if err != nil {
		r.out("ERROR: " + err.Error())
		r.out("FAIL")
		return 2
	}
	for _, f := range append(mutation.Shown(rep), findings...) {
		r.out(f)
	}
	r.outf("MUTANTS killed=%d lived=%d not_covered=%d timed_out=%d errored=%d not_viable=%d skipped=%d",
		rep.Killed, rep.Lived, rep.NotCovered, rep.TimedOut, rep.Errored, rep.NotViable, rep.Skipped)
	if len(findings) == 0 {
		r.out("PASS")
		return 0
	}
	r.out("FAIL")
	return 1
}

func (r *run) judgeMutation(o MutationOptions) ([]string, mutation.Report, error) {
	data, err := r.g.files.Read(o.Report)
	if err != nil {
		return nil, mutation.Report{}, failf("cannot read the report %s: %v", o.Report, err)
	}
	rep, err := mutation.ParseReport([]byte(data))
	if err != nil {
		return nil, rep, failure{err.Error()}
	}
	var changed map[string]map[int]bool
	if o.Base != "" {
		diff, err := r.changedSince(r.g.files.Resolve(o.Repo), o.Base)
		if err != nil {
			return nil, rep, err
		}
		changed = mutation.ChangedLines(diff)
	}
	findings, _ := mutation.Judge(rep, changed, o.Base != "")
	return findings, rep, nil
}

// changedSince is the diff of the Go files since the common ancestor of base and HEAD, as every gate judges a range:
// what base gained since the branch left it is not the branch's. The disk is compared: gremlins mutates it.
func (r *run) changedSince(dir, base string) (string, error) {
	code, ancestor := r.g.git.Run(dir, "merge-base", base, "HEAD")
	if code != 0 {
		return "", failf("git merge-base %s HEAD failed with exit %d", base, code)
	}
	code, diff := r.g.git.Run(dir, domain.GitDiff("--find-renames", "--relative", "--inter-hunk-context=0", "-U0", "--diff-filter=AMR",
		strings.TrimSpace(ancestor), "--", "*.go")...)
	if code != 0 {
		return "", failf("git diff %s failed with exit %d", base, code)
	}
	return diff, nil
}
