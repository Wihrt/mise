package evidence

import "testing"

func TestFindingLineJoinsTheFieldsThatAreNotEmpty(t *testing.T) {
	cases := map[string]Finding{
		"NOT RUN test:a":         {Kind: NotRun, Subject: "test:a"},
		"SKIPPED test:a T1":      {Kind: "SKIPPED", Subject: "test:a", Detail: "T1"},
		"NO CRITERION":           {Kind: "NO CRITERION"},
		"RULE CHANGED ci ci.yml": {Kind: RuleChanged, Subject: "ci", Detail: "ci.yml"},
	}
	for want, f := range cases {
		if got := f.Line(); got != want {
			t.Errorf("Line() = %q, want %q", got, want)
		}
	}
}

func TestOnlyInformationIsNotBlocking(t *testing.T) {
	for _, kind := range []string{NotRun, NoReport, NoTests, NotRed, CharacterizationRefused, NoAcceptanceFor} {
		if !(Finding{Kind: kind}).Blocking() {
			t.Errorf("%s does not block", kind)
		}
	}
	for _, kind := range []string{RuleChanged, Red, Characterization} {
		if (Finding{Kind: kind}).Blocking() {
			t.Errorf("%s blocks", kind)
		}
	}
}
