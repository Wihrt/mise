package evidence

import "regexp"

// AcceptanceTouched is the kind of finding for an acceptance file a later code commit touches.
const AcceptanceTouched = "ACCEPTANCE TOUCHED"

// registry is the registry of the tests: acceptance commits list it, later commits keep editing it.
const registry = "TESTS.md"

var acceptanceSubject = regexp.MustCompile(`^test\([^()]+\): acceptance([ ,:].*)?$`)

// IsAcceptance says whether a commit subject is `test(<slug>): acceptance`, followed or not by a text.
func IsAcceptance(subject string) bool { return acceptanceSubject.MatchString(subject) }

// Acceptance returns, for each file of an acceptance commit, one finding per later non-acceptance commit that touches
// it. The commits are oldest first.
func Acceptance(commits []Commit) []Finding {
	var out []Finding
	for i, a := range commits {
		if !IsAcceptance(a.Subject) {
			continue
		}
		for _, file := range a.Files {
			if file == registry {
				continue
			}
			for _, c := range commits[i+1:] {
				if !IsAcceptance(c.Subject) && contains(c.Files, file) {
					out = append(out, Finding{Kind: AcceptanceTouched, Subject: file, Detail: short(c.SHA)})
				}
			}
		}
	}
	return out
}

func short(sha string) string { return sha[:7] }
