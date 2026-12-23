package evidence

import (
	"reflect"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain/testreport"
)

func setOf(cases ...testreport.Case) testreport.Set {
	return testreport.Set{ByTask: map[string][]testreport.Case{"test:a": cases}}
}

func passed(name string) testreport.Case {
	return testreport.Case{Name: name, Status: testreport.Passed}
}

func TestParseCriteriaReadsEveryCriteresLine(t *testing.T) {
	got := ParseCriteria("test(x): a\n\nCriteres: ABC-001 ABC-002, ABC-003\nnote\nCriteres: ABC-004")
	want := []string{"ABC-001", "ABC-002", "ABC-003", "ABC-004"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := ParseCriteria("feat(x): y\n\nsee Criteres: ABC-001"); len(got) != 0 {
		t.Errorf("a line that does not start with Criteres: declares nothing, got %v", got)
	}
}

func TestParseCharacterizationReadsEveryCaracterisationLine(t *testing.T) {
	got := ParseCharacterization("test(x): acceptance\n\nCriteres: ABC-001 ABC-002\nCaracterisation: ABC-001, ABC-002\nCaracterisation: ABC-003")
	want := []string{"ABC-001", "ABC-002", "ABC-003"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestSpecIDsReadsHeadingsOfTheCriteriaSectionOnly(t *testing.T) {
	md := "### ZZZ-001 — before\n## Critères d'acceptation\n### ABC-001 — x\ntext\n### not a heading\n## Autre\n### ABC-009 — out\n## Acceptance criteria\n### DEF-002 — y\n"
	got := SpecIDs(md)
	want := []string{"ABC-001", "DEF-002"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestNormalizeKeepsLowerCaseLettersAndDigits(t *testing.T) {
	if got := Normalize("[ABC-001] x_Y é"); got != "abc001xyé" {
		t.Errorf("got %q", got)
	}
}

func TestCriteriaFindsTheIdentifierInEveryNamingStyle(t *testing.T) {
	commits := []Commit{{Subject: "test(x): a", Criteria: []string{"ABC-001"}}}
	for _, name := range []string{"TestABC001_x", "ABC-001 x", "[ABC-001] x"} {
		if got := Criteria(commits, []string{"ABC-001"}, setOf(passed(name))); len(got) != 0 {
			t.Errorf("%q: %v", name, got)
		}
	}
}

func TestCriteriaCountsTestsOfAnyOwner(t *testing.T) {
	commits := []Commit{{Criteria: []string{"ABC-001"}}}
	set := testreport.Set{Other: []testreport.Case{passed("ABC-001")}}
	if got := Criteria(commits, []string{"ABC-001"}, set); len(got) != 0 {
		t.Errorf("got %v", got)
	}
}

func TestCriteriaIgnoresAFailedOrSkippedTest(t *testing.T) {
	commits := []Commit{{Criteria: []string{"ABC-001"}}}
	for _, status := range []string{testreport.Failed, testreport.Skipped} {
		for _, set := range []testreport.Set{
			setOf(testreport.Case{Name: "ABC-001", Status: status}),
			{Other: []testreport.Case{{Name: "ABC-001", Status: status}}},
		} {
			got := Criteria(commits, []string{"ABC-001"}, set)
			if want := []Finding{{Kind: NoTestFor, Subject: "ABC-001"}}; !reflect.DeepEqual(got, want) {
				t.Errorf("%s: got %v", status, got)
			}
		}
	}
}

func TestCriteriaRefusesAnIdentifierNoSpecKnows(t *testing.T) {
	commits := []Commit{{Criteria: []string{"ABC-999"}}}
	got := Criteria(commits, []string{"ABC-001"}, setOf(passed("ABC-999")))
	if want := []Finding{{Kind: UnknownCriterion, Subject: "ABC-999"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestCriteriaJudgesAnIdentifierDeclaredTwiceOnce(t *testing.T) {
	commits := []Commit{{Criteria: []string{"ABC-001"}}, {Criteria: []string{"ABC-001"}}}
	got := Criteria(commits, []string{"ABC-001"}, setOf(passed("T1")))
	if len(got) != 1 {
		t.Errorf("got %v", got)
	}
}

func TestCriteriaOfAnEmptyRangeOrAFixAloneIsEmpty(t *testing.T) {
	for _, commits := range [][]Commit{nil, {{Subject: "fix(x): y"}, {Subject: "chore(tooling): z"}}} {
		if got := Criteria(commits, nil, setOf()); len(got) != 0 {
			t.Errorf("%v: %v", commits, got)
		}
	}
}

func TestCriteriaRefusesAFeatWithoutDeclaredCriterion(t *testing.T) {
	commits := []Commit{{Subject: "docs(x): s"}, {Subject: "feat(x): y"}, {Subject: "feat(x): z"}}
	got := Criteria(commits, nil, setOf())
	if want := []Finding{{Kind: NoCriterion, Subject: "feat(x): y"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestCriteriaAcceptsAFeatWhenAnotherCommitDeclaresACriterion(t *testing.T) {
	commits := []Commit{{Subject: "test(x): a", Criteria: []string{"ABC-001"}}, {Subject: "feat(x): y"}}
	if got := Criteria(commits, []string{"ABC-001"}, setOf(passed("ABC-001"))); len(got) != 0 {
		t.Errorf("got %v", got)
	}
}
