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
		if got := Criteria(commits, []string{"ABC-001"}, setOf(passed(name)), nil, false); len(got) != 0 {
			t.Errorf("%q: %v", name, got)
		}
	}
}

func TestCriteriaCountsTestsOfAnyOwner(t *testing.T) {
	commits := []Commit{{Criteria: []string{"ABC-001"}}}
	set := testreport.Set{Other: []testreport.Case{passed("ABC-001")}}
	if got := Criteria(commits, []string{"ABC-001"}, set, nil, false); len(got) != 0 {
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
			got := Criteria(commits, []string{"ABC-001"}, set, nil, false)
			if want := []Finding{{Kind: NoTestFor, Subject: "ABC-001"}}; !reflect.DeepEqual(got, want) {
				t.Errorf("%s: got %v", status, got)
			}
		}
	}
}

func TestCriteriaRefusesAnIdentifierNoSpecKnows(t *testing.T) {
	commits := []Commit{{Criteria: []string{"ABC-999"}}}
	got := Criteria(commits, []string{"ABC-001"}, setOf(passed("ABC-999")), nil, false)
	if want := []Finding{{Kind: UnknownCriterion, Subject: "ABC-999"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestCriteriaJudgesAnIdentifierDeclaredTwiceOnce(t *testing.T) {
	commits := []Commit{{Criteria: []string{"ABC-001"}}, {Criteria: []string{"ABC-001"}}}
	got := Criteria(commits, []string{"ABC-001"}, setOf(passed("T1")), nil, false)
	if len(got) != 1 {
		t.Errorf("got %v", got)
	}
}

func TestCriteriaOfAnEmptyRangeOrAFixAloneIsEmpty(t *testing.T) {
	for _, commits := range [][]Commit{nil, {{Subject: "fix(x): y"}, {Subject: "chore(tooling): z"}}} {
		if got := Criteria(commits, nil, setOf(), nil, false); len(got) != 0 {
			t.Errorf("%v: %v", commits, got)
		}
	}
}

func TestCriteriaRefusesAFeatWithoutDeclaredCriterion(t *testing.T) {
	commits := []Commit{{Subject: "docs(x): s"}, {Subject: "feat(x): y"}, {Subject: "feat(x): z"}}
	got := Criteria(commits, nil, setOf(), nil, false)
	if want := []Finding{{Kind: NoCriterion, Subject: "feat(x): y"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestCriteriaAcceptsAFeatWhenAnotherCommitDeclaresACriterion(t *testing.T) {
	commits := []Commit{{Subject: "test(x): a", Criteria: []string{"ABC-001"}}, {Subject: "feat(x): y"}}
	if got := Criteria(commits, []string{"ABC-001"}, setOf(passed("ABC-001")), nil, false); len(got) != 0 {
		t.Errorf("got %v", got)
	}
}

func TestProductionLines(t *testing.T) {
	for name, c := range map[string]struct {
		path  string
		lines []string
		want  int
	}{
		"go code":               {"a/x.go", []string{"func f() {", "\treturn // why", "}"}, 3},
		"go comment and blank":  {"a/x.go", []string{"// a", "\t// b", "", "  \r"}, 0},
		"a hash is go code":     {"a/x.go", []string{"#x"}, 1},
		"python code":           {"a/x.py", []string{"x = 1", "# note", "\t# note"}, 1},
		"stub":                  {"a/x.pyi", []string{"x: int", "// code"}, 2},
		"python lone CR":        {"a/x.py", []string{"# note\rimport os"}, 1},
		"go test":               {"a/x_test.go", []string{"x"}, 0},
		"python test directory": {"tests/unit/x.py", []string{"x"}, 0},
		"markdown":              {"docs/x.md", []string{"# Title", "text"}, 0},
	} {
		if got := ProductionLines(c.path, c.lines); got != c.want {
			t.Errorf("%s: got %d, want %d", name, got, c.want)
		}
	}
}

func TestCriteriaFromDiff(t *testing.T) {
	fix := []Commit{{Subject: "fix(x): y"}}
	got := Criteria(fix, nil, setOf(), []string{"a/x.go", "b/y.py"}, false)
	want := []Finding{{Kind: NoCriterion, Subject: "a/x.go"}, {Kind: NoCriterion, Subject: "b/y.py"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("a fix with production code: %v", got)
	}
	if got := Criteria(fix, nil, setOf(), []string{"a/x.go"}, true); len(got) != 0 {
		t.Errorf("waived: %v", got)
	}
	if got := Criteria([]Commit{{Subject: "feat(x): y"}}, nil, setOf(), nil, true); len(got) != 0 {
		t.Errorf("a waived feat: %v", got)
	}
	declared := []Commit{{Criteria: []string{"ABC-001"}}}
	if got := Criteria(declared, []string{"ABC-001"}, setOf(passed("ABC-001")), []string{"a/x.go"}, false); len(got) != 0 {
		t.Errorf("declared: %v", got)
	}
	if got := Criteria(fix, nil, setOf(), nil, false); len(got) != 0 {
		t.Errorf("only removals: %v", got)
	}
}
