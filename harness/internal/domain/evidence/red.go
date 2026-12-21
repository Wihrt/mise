package evidence

import "strings"

// RedProof judges, at the commit that declares it, each criterion of the range. passedAt gives, by SHA of an acceptance
// commit, the names of the tests that passed there. A criterion is red when no passed test carries its identifier. A
// criterion is judged once, at the first commit that declares it. A `Caracterisation:` line spares the criterion the
// proof, in a range without a feat commit; beside a feat commit it has no effect and is refused. A criterion declared
// by a commit that is not an acceptance commit, in a range with a feat commit, has no acceptance test.
func RedProof(commits []Commit, passedAt map[string][]string) []Finding {
	feat := false
	for _, c := range commits {
		feat = feat || strings.HasPrefix(c.Subject, "feat")
	}
	var out []Finding
	seen := map[string]bool{}
	for _, c := range commits {
		for _, id := range c.Criteria {
			if seen[id] {
				continue
			}
			seen[id] = true
			switch {
			case !IsAcceptance(c.Subject):
				if feat {
					out = append(out, Finding{Kind: NoAcceptanceFor, Subject: id})
				}
			case contains(c.Characterization, id) && !feat:
				out = append(out, Finding{Kind: Characterization, Subject: id, Detail: short(c.SHA)})
			default:
				if contains(c.Characterization, id) {
					out = append(out, Finding{Kind: CharacterizationRefused, Subject: id})
				}
				kind := Red
				if anyContains(normalized(passedAt[c.SHA]), Normalize(id)) {
					kind = NotRed
				}
				out = append(out, Finding{Kind: kind, Subject: id, Detail: short(c.SHA)})
			}
		}
	}
	return out
}

func normalized(names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = Normalize(n)
	}
	return out
}
