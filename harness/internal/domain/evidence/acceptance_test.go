package evidence

import (
	"reflect"
	"testing"
)

func TestIsAcceptanceKnowsTheAcceptanceSubjects(t *testing.T) {
	for subject, want := range map[string]bool{
		"test(x): acceptance":                       true,
		"test(preuve): acceptance, PRF-002 en plus": true,
		"test(x): acceptance PRF-002":               true,
		"test(x): acceptances":                      false,
		"test(x): other":                            false,
		"feat(x): acceptance":                       false,
		"test: acceptance":                          false,
		"a test(x): acceptance":                     false,
	} {
		if got := IsAcceptance(subject); got != want {
			t.Errorf("%q: got %v", subject, got)
		}
	}
}

func TestAcceptanceJudgesTheLaterCommits(t *testing.T) {
	acc := Commit{SHA: "aaaaaaaaaaaa", Subject: "test(x): acceptance", Files: []string{"a_test.go"}}
	cases := []struct {
		name    string
		commits []Commit
		want    []Finding
	}{
		{"feat leaves it alone", []Commit{acc, {SHA: "bbbbbbbbbbbb", Subject: "feat(x): y", Files: []string{"code.go"}}}, nil},
		{"feat modifies or deletes it", []Commit{acc, {SHA: "bbbbbbbbbbbb", Subject: "feat(x): y", Files: []string{"a_test.go"}}},
			[]Finding{{Kind: "ACCEPTANCE TOUCHED", Subject: "a_test.go", Detail: "bbbbbbb"}}},
		{"second acceptance commit", []Commit{acc, {SHA: "bbbbbbbbbbbb", Subject: "test(x): acceptance", Files: []string{"a_test.go"}}}, nil},
		{"the registry is outside the rule", []Commit{{SHA: "aaaaaaaaaaaa", Subject: "test(x): acceptance", Files: []string{"TESTS.md", "a_test.go"}}, {SHA: "bbbbbbbbbbbb", Subject: "docs(x): y", Files: []string{"TESTS.md"}}}, nil},
		{"earlier commit", []Commit{{SHA: "bbbbbbbbbbbb", Subject: "feat(x): y", Files: []string{"a_test.go"}}, acc}, nil},
	}
	for _, c := range cases {
		if got := Acceptance(c.commits); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
