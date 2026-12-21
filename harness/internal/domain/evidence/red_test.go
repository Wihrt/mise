package evidence

import (
	"reflect"
	"testing"
)

const (
	shaA = "aaaaaaaaaaaa"
	shaB = "bbbbbbbbbbbb"
	shaC = "cccccccccccc"
)

func acc(sha string, ids, characterized []string) Commit {
	return Commit{SHA: sha, Subject: "test(x): acceptance", Criteria: ids, Characterization: characterized}
}

func feat(sha string, ids ...string) Commit {
	return Commit{SHA: sha, Subject: "feat(x): y", Criteria: ids}
}

func TestRedProof(t *testing.T) {
	green := map[string][]string{shaA: {"TestABC001_x"}}
	tests := []struct {
		name    string
		commits []Commit
		passed  map[string][]string
		want    []Finding
	}{
		{"red", []Commit{acc(shaA, []string{"ABC-001"}, nil), feat(shaB, "ABC-001")}, nil,
			[]Finding{{Kind: Red, Subject: "ABC-001", Detail: "aaaaaaa"}}},
		{"a test of another criterion is red", []Commit{acc(shaA, []string{"ABC-001"}, nil)}, map[string][]string{shaA: {"TestABC002_x"}},
			[]Finding{{Kind: Red, Subject: "ABC-001", Detail: "aaaaaaa"}}},
		{"not red", []Commit{acc(shaA, []string{"ABC-001"}, nil), feat(shaB, "ABC-001")}, green,
			[]Finding{{Kind: NotRed, Subject: "ABC-001", Detail: "aaaaaaa"}}},
		{"characterization", []Commit{acc(shaA, []string{"ABC-001"}, []string{"ABC-001"})}, green,
			[]Finding{{Kind: Characterization, Subject: "ABC-001", Detail: "aaaaaaa"}}},
		{"characterization beside a feature", []Commit{acc(shaA, []string{"ABC-001"}, []string{"ABC-001"}), feat(shaB, "ABC-001")}, green,
			[]Finding{{Kind: CharacterizationRefused, Subject: "ABC-001"}, {Kind: NotRed, Subject: "ABC-001", Detail: "aaaaaaa"}}},
		{"characterization of an undeclared id", []Commit{acc(shaA, []string{"ABC-001"}, []string{"ABC-002"})}, nil,
			[]Finding{{Kind: Red, Subject: "ABC-001", Detail: "aaaaaaa"}}},
		{"no acceptance", []Commit{feat(shaA, "ABC-001")}, nil,
			[]Finding{{Kind: NoAcceptanceFor, Subject: "ABC-001"}}},
		{"declared outside an acceptance commit without a feature", []Commit{{SHA: shaA, Subject: "fix(x): y", Criteria: []string{"ABC-001"}}}, nil, nil},
		{"two acceptance commits", []Commit{acc(shaA, []string{"ABC-001"}, nil), acc(shaB, []string{"ABC-001", "ABC-002"}, nil), feat(shaC, "ABC-001")},
			map[string][]string{shaA: nil, shaB: {"TestABC001_x", "TestABC002_x"}},
			[]Finding{{Kind: Red, Subject: "ABC-001", Detail: "aaaaaaa"}, {Kind: NotRed, Subject: "ABC-002", Detail: "bbbbbbb"}}},
	}
	for _, tt := range tests {
		if got := RedProof(tt.commits, tt.passed); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}
